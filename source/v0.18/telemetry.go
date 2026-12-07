package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
)

// Read-only values used by the two distance checks. Units are deliberately raw.
type distanceProbe struct {
	index, count, typ, flag, blocked   int32
	position, point, scale, conversion float32
	finishGap                          float32
	finishOK, rawOK                    bool
	branch                             string
	err                                string
}

func f32(m memory, a uintptr) (float32, error) {
	b, e := m.read(a, 4)
	if e != nil {
		return 0, e
	}
	v := math.Float32frombits(binary.LittleEndian.Uint32(b))
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) || math.Abs(float64(v)) > 1e12 {
		return 0, fmt.Errorf("invalid float")
	}
	return v, nil
}
func branchFor(ix, count, typ, flag int32) string {
	if ix < 0 || count <= 0 || ix >= count {
		return "unknown"
	}
	if ix == count-1 && (typ == 1 || typ == 2 || typ == 3 || typ == 5) && flag == 0 {
		return "alternate"
	}
	return "normal"
}
func pointRecord(m memory, vec uintptr, ix, count int32, stride uintptr) (uintptr, error) {
	if count <= 0 || count > 512 || ix < 0 || ix >= count {
		return 0, fmt.Errorf("invalid point index/count")
	}
	a, e := readPtr(m, vec+8)
	if e != nil {
		return 0, e
	}
	end, e := readPtr(m, vec+16)
	if e != nil {
		return 0, e
	}
	if end < a || end-a != uintptr(count)*stride {
		return 0, fmt.Errorf("point vector mismatch")
	}
	return a + uintptr(ix)*stride, nil
}
func (p *profile) telemetryRVAs() (uintptr, uintptr, uintptr, uintptr, uintptr, uintptr) {
	if p.name == "Patch 8" {
		return 0x5a09d0, 0x681d30, 0xc0d110, 0xc0d3b0, 0x5ce390, 0xc665d8
	}
	return 0x523dc0, 0x600010, 0xb7aa88, 0xb7aff8, 0x551440, 0xbd4ec0
}
func (p *profile) verifyTelemetry(m memory, base uintptr) error {
	c, s, _, vt, get, conv := p.telemetryRVAs()
	for _, v := range []struct {
		r   uintptr
		sig string
	}{{c, "4883ec3849b9398ee3388ee3388e85d278274c8b4108488b4110492bc048c1f803490fafc13bd07d104863c2488d0cc0498d04c84883c438c3"}, {s, "4883ec3849b93feea0d97c5a1ef585d278294c8b4108488b4110492bc048c1f803490fafc13bd07d124863c24869c0f80d00004903c04883c438c3"}, {get, "f30f104158c3"}} {
		want := decode(v.sig)
		b, e := m.read(base+v.r, len(want))
		if e != nil || string(b) != string(want) {
			return fmt.Errorf("distance signature %X mismatch", v.r)
		}
	}
	ptr, e := readPtr(m, base+vt+8)
	if e != nil || ptr != base+get {
		return fmt.Errorf("server position getter mismatch")
	}
	x, e := f32(m, base+conv)
	if e != nil || x != 10 {
		return fmt.Errorf("server conversion mismatch")
	}
	return nil
}
func clientDistance(m memory, obj uintptr) (d distanceProbe) {
	d.err = "client: указатель трассы"
	d.conversion = 1
	d.blocked = -1
	tr, e := readPtr(m, obj+0x210)
	if e != nil {
		return
	}
	d.err = "client: индекс точки"
	d.index, e = readInt(m, obj+0x218)
	if e != nil {
		return
	}
	d.err = "client: число точек"
	d.count, e = readInt(m, tr+0x1a8)
	if e != nil {
		return
	}
	d.err = "client: тип этапа"
	d.typ, e = readInt(m, tr+0x3a0)
	if e != nil {
		return
	}
	d.err = "client: флаг этапа"
	f, e := m.read(tr+0x2cc, 1)
	if e != nil {
		return
	}
	d.flag = int32(f[0])
	d.branch = branchFor(d.index, d.count, d.typ, d.flag)
	d.err = "client: запись точки"
	r, e := pointRecord(m, tr+0x1a8, d.index, d.count, 0x48)
	if e != nil {
		d.err = fmt.Sprintf("client: точка %d/%d: %v", d.index, d.count, e)
		return
	}
	d.err = "client: позиция"
	d.position, e = f32(m, obj+0x18)
	if e != nil {
		return
	}
	d.err = "client: координата точки"
	d.point, e = f32(m, r+4)
	if e != nil {
		return
	}
	d.err = "client: масштаб точки"
	d.scale, e = f32(m, r)
	if e != nil {
		return
	}
	d.rawOK = true
	if last, e := pointRecord(m, tr+0x1a8, d.count-1, d.count, 0x48); e == nil {
		if v, e := f32(m, last+4); e == nil {
			d.finishGap = v - d.position
			d.finishOK = true
		}
	}
	if d.scale <= 0 {
		d.err = fmt.Sprintf("client: масштаб %.4f, точка %d/%d", d.scale, d.index, d.count)
		return
	}
	d.err = ""
	return
}
func (p *profile) serverDistance(m memory, base, obj uintptr) (d distanceProbe) {
	d.err = "server distance unavailable"
	_, _, _, vt, _, conv := p.telemetryRVAs()
	v, e := readPtr(m, obj+0x270)
	if e != nil || v != base+vt {
		return
	}
	tr, e := readPtr(m, obj+0x488)
	if e != nil {
		return
	}
	d.index, e = readInt(m, obj+0x480)
	if e != nil {
		return
	}
	d.count, e = readInt(m, tr+0x748)
	if e != nil {
		return
	}
	d.typ, e = readInt(m, tr+0x2f0)
	if e != nil {
		return
	}
	f, e := m.read(tr+0x328, 1)
	if e != nil {
		return
	}
	d.flag = int32(f[0])
	d.branch = branchFor(d.index, d.count, d.typ, d.flag)
	r, e := pointRecord(m, tr+0x748, d.index, d.count, 0xdf8)
	if e != nil {
		return
	}
	d.position, e = f32(m, obj+0x2c8)
	if e != nil {
		return
	}
	d.point, e = f32(m, r+0xda8)
	if e != nil {
		return
	}
	d.scale, e = f32(m, r+0xda4)
	if e != nil {
		return
	}
	d.blocked, e = readInt(m, r+0xdb0)
	if e != nil {
		return
	}
	d.conversion, e = f32(m, base+conv)
	if e != nil || d.conversion != 10 {
		return
	}
	d.rawOK = true
	if last, e := pointRecord(m, tr+0x748, d.count-1, d.count, 0xdf8); e == nil {
		if v, e := f32(m, last+0xda8); e == nil {
			d.finishGap = (v - d.position) * d.conversion
			d.finishOK = true
		}
	}
	if d.scale <= 0 {
		d.err = fmt.Sprintf("server: масштаб %.4f, флаг точки %d", d.scale, d.blocked)
		return
	}
	d.err = ""
	return
}
func (d distanceProbe) csv(n, a int) []string {
	r := make([]string, len(probeColumns))
	r[12] = d.err
	if d.err != "" && !d.rawOK {
		return r
	}
	if d.branch == "alternate" {
		n = a
	}
	f := func(v float32) string { return strconv.FormatFloat(float64(v), 'g', 8, 32) }
	i := func(v int32) string { return strconv.Itoa(int(v)) }
	gap := (d.point - d.position) * d.conversion
	limit := d.scale * float32(n)
	r[0] = i(d.index)
	r[1] = i(d.count)
	r[2] = i(d.typ)
	r[3] = i(d.flag)
	r[4] = d.branch
	r[5] = f(d.position)
	r[6] = f(d.point)
	r[7] = f(d.scale)
	r[8] = f(gap)
	r[9] = i(d.blocked)
	if n > 0 && d.err == "" {
		r[10] = f(limit)
		r[11] = strconv.FormatBool(gap <= limit && (d.blocked == 0 || d.blocked == -1 && d.conversion == 1))
	}
	if d.finishOK {
		r[13] = f(d.finishGap)
	}
	return r
}

var probeColumns = []string{"point_index", "point_count", "stage_type", "stage_flag", "branch", "position_raw", "point_raw", "scale_raw", "gap_comparison_raw", "point_block_raw", "threshold_raw", "distance_gate_predicted", "probe_error", "last_point_gap_raw"}

// Match server objects using active roster, exact type and database ID. Never write here.
func (p *profile) addTelemetry(m memory, base, client, mgr uintptr, rows []raceSample) {
	for i := range rows {
		rows[i].ClientProbe = distanceProbe{err: "client not resolved"}
		rows[i].ServerProbe = distanceProbe{err: "server not resolved"}
	}
	if e := p.verifyTelemetry(m, base); e != nil {
		for i := range rows {
			rows[i].ClientProbe.err = e.Error()
			rows[i].ServerProbe.err = e.Error()
		}
		return
	}
	arr, e := readPtr(m, client+0x38)
	if e != nil {
		return
	}
	end, e := readPtr(m, client+0x40)
	if e != nil || end <= arr || (end-arr)%8 != 0 || (end-arr)/8 > 200 {
		return
	}
	cnt, e := readInt(m, mgr+0x5168)
	if e != nil || cnt <= 0 || cnt > 200 {
		return
	}
	active, e := m.read(mgr+0x5170, int(cnt)*8)
	if e != nil {
		return
	}
	allowed := map[uintptr]bool{}
	for i := 0; i < int(cnt); i++ {
		allowed[uintptr(binary.LittleEndian.Uint64(active[i*8:]))] = true
	}
	_, _, svt, _, _, _ := p.telemetryRVAs()
	for i := range rows {
		s := &rows[i]
		if s.Error != "" || s.Index < 0 || uintptr(s.Index) >= (end-arr)/8 {
			continue
		}
		obj, e := readPtr(m, arr+uintptr(s.Index)*8)
		if e == nil {
			v, e1 := readPtr(m, obj)
			id, e2 := readInt(m, obj+0x28c)
			ix, e3 := readInt(m, obj+0x290)
			if e1 == nil && e2 == nil && e3 == nil && v == base+p.clientRVA() && id == s.ID && ix == s.Index {
				s.ClientProbe = clientDistance(m, obj)
			}
		}
		sv := mgr + 0xce90 + uintptr(s.Index)*0xbb8
		if !allowed[sv] {
			s.ServerProbe.err = "server slot not in active roster"
			continue
		}
		v, e1 := readPtr(m, sv)
		id, e2 := readInt(m, sv+0x3e8)
		kind, e3 := readInt(m, sv+0x450)
		if e1 != nil || e2 != nil || e3 != nil || v != base+svt || id != s.ID || kind != 0 {
			s.ServerProbe.err = fmt.Sprintf("server identity mismatch (id=%d kind=%d)", id, kind)
			continue
		}
		s.ServerProbe = p.serverDistance(m, base, sv)
	}
}

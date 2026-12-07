package main

import (
	"encoding/binary"
	"fmt"
)

type raceSample struct {
	orderSample
	ClientProbe, ServerProbe                     distanceProbe
	PointIndex, PointCount, StageType, StageFlag int32
	Branch                                       string
	Error                                        string
}

func readPtr(m memory, a uintptr) (uintptr, error) {
	b, e := m.read(a, 8)
	if e != nil {
		return 0, e
	}
	v := uintptr(binary.LittleEndian.Uint64(b))
	if v < 0x10000 || v >= 0x800000000000 {
		return 0, fmt.Errorf("Некорректный указатель")
	}
	return v, nil
}
func readInt(m memory, a uintptr) (int32, error) {
	b, e := m.read(a, 4)
	if e != nil {
		return 0, e
	}
	return int32(binary.LittleEndian.Uint32(b)), nil
}
func (p *profile) validateGetters(m memory, base uintptr) error {
	vt := base + p.clientRVA()
	for _, v := range []struct {
		slot, delta uintptr
		sig         string
	}{{0x10, 0, "8b81f8000000c3"}, {0x18, 0x30, "8b81fc000000c3"}, {0x20, 0x50, "8b8100010000c3"}, {0x30, 0x80, "0fb68118010000c3"}, {0x178, 0x40, "8991fc000000c3"}} {
		a, e := readPtr(m, vt+v.slot)
		if e != nil || a != base+p.orderGetterRVA()+v.delta {
			return fmt.Errorf("Vtable приказа не совпадает")
		}
		want := decode(v.sig)
		b, e := m.read(a, len(want))
		if e != nil || string(b) != string(want) {
			return fmt.Errorf("Сигнатура приказа не совпадает")
		}
	}
	return nil
}
func readBranch(m memory, obj uintptr, s *raceSample) {
	s.Branch = "unknown"
	s.PointIndex = -1
	s.PointCount = -1
	s.StageType = -1
	s.StageFlag = -1
	tr, e := readPtr(m, obj+0x210)
	if e != nil {
		return
	}
	ix, e := readInt(m, obj+0x218)
	if e != nil {
		return
	}
	count, e := readInt(m, tr+0x1a8)
	if e != nil {
		return
	}
	typ, e := readInt(m, tr+0x3a0)
	if e != nil {
		return
	}
	flag, e := m.read(tr+0x2cc, 1)
	if e != nil {
		return
	}
	s.PointIndex = ix
	s.PointCount = count
	s.StageType = typ
	s.StageFlag = int32(flag[0])
	if count <= 0 || ix < 0 || ix >= count {
		return
	}
	s.Branch = "normal"
	if ix >= count-1 && (typ == 1 || typ == 2 || typ == 3 || typ == 5) && flag[0] == 0 {
		s.Branch = "alternate"
	}
}
func (p *profile) readRoster(m memory, base, client uintptr) ([]raceSample, error) {
	if e := p.validateGetters(m, base); e != nil {
		return nil, e
	}
	arr, e := readPtr(m, client+0x38)
	if e != nil {
		return nil, e
	}
	end, e := readPtr(m, client+0x40)
	if e != nil {
		return nil, e
	}
	if end <= arr || (end-arr)%8 != 0 || (end-arr)/8 > 200 {
		return nil, fmt.Errorf("Некорректный список гонщиков")
	}
	raw, e := m.read(arr, int(end-arr))
	if e != nil {
		return nil, e
	}
	out := make([]raceSample, 0, len(raw)/8)
	for i := 0; i < len(raw)/8; i++ {
		obj := uintptr(binary.LittleEndian.Uint64(raw[i*8:]))
		s := raceSample{orderSample: orderSample{Index: int32(i)}, PointIndex: -1, PointCount: -1, StageType: -1, StageFlag: -1, Branch: "unknown"}
		if obj < 0x10000 || obj >= 0x800000000000 {
			s.Error = "Некорректный указатель гонщика"
			out = append(out, s)
			continue
		}
		vt, e := readPtr(m, obj)
		if e != nil || vt != base+p.clientRVA() {
			s.Error = "Тип гонщика не совпадает"
			out = append(out, s)
			continue
		}
		id, e := readInt(m, obj+0x28c)
		ix, e2 := readInt(m, obj+0x290)
		if e != nil || e2 != nil || id <= 0 || ix != int32(i) {
			s.Error = "ID/индекс гонщика не совпадает"
			out = append(out, s)
			continue
		}
		s.ID = id
		b, e := m.read(obj+0xf8, 0x21)
		if e != nil {
			s.Error = e.Error()
			out = append(out, s)
			continue
		}
		s.Current = int32(binary.LittleEndian.Uint32(b))
		s.Future = int32(binary.LittleEndian.Uint32(b[4:]))
		s.TargetRaw = int32(binary.LittleEndian.Uint32(b[8:]))
		s.Flag118 = int32(b[0x20])
		if s.Current < -1 || s.Current > 255 || s.Future < -1 || s.Future > 255 {
			s.Error = "Приказ вне диапазона"
			out = append(out, s)
			continue
		}
		readBranch(m, obj, &s)
		out = append(out, s)
	}
	a2, e := readPtr(m, client+0x38)
	b2, e2 := readPtr(m, client+0x40)
	if e != nil || e2 != nil || a2 != arr || b2 != end {
		return nil, fmt.Errorf("Список гонщиков изменился")
	}
	return out, nil
}
func (p *profile) readRaceSamples(m memory, base, client uintptr, solo bool) ([]raceSample, error) {
	if !solo {
		return p.readRoster(m, base, client)
	}
	s, e := p.readOrder(m, base, client)
	if e != nil {
		return nil, e
	}
	r := raceSample{orderSample: s, Branch: "unknown", PointIndex: -1, PointCount: -1, StageType: -1, StageFlag: -1}
	if obj, e := readPtr(m, client+0x170); e == nil {
		readBranch(m, obj, &r)
	}
	return []raceSample{r}, nil
}

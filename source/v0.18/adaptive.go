package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"sort"
)

// Independent UI and simulation coefficients. Only existing immutable float
// literals are referenced; neither shared constants nor conditional jumps change.
type coefficients struct{ UI, UIAlt, Sim, SimAlt byte }

func stockCoefficients() coefficients { return coefficients{6, 2, 6, 2} }
func (s simProfile) literal(n byte) (uintptr, bool) {
	if n >= 2 && n <= 8 {
		return s.altLiterals()[n-2], true
	}
	if n >= 6 && n <= 24 {
		return s.literals[n-6], true
	}
	// Verified aligned float literals from .rdata of both supported images.
	old := map[byte]uintptr{25: 0xb19e50, 26: 0xbd4f88, 27: 0xbd4f8c, 28: 0xbd4f9c, 30: 0xb17a30, 31: 0xbd4fb0, 32: 0xb19e2c, 33: 0xbd4fc0, 34: 0xbd4fc4, 35: 0xb19e58, 36: 0xbd4fcc, 38: 0xb19e20, 40: 0xb19e4c, 41: 0xbd4fdc, 42: 0xbd4fe0, 45: 0xb19e14, 46: 0xbd4fec, 48: 0xbd4ff0, 50: 0xb1a2d8, 51: 0xbd4ff8, 54: 0xbd5008, 55: 0xb19e08, 56: 0xbd5010, 57: 0xbd5014, 58: 0xbd5020, 59: 0xbd5024, 60: 0xb193e4, 62: 0xbd502c, 63: 0xbd5030, 64: 0xbd5034}
	newer := map[byte]uintptr{25: 0xbab430, 26: 0xc666a0, 27: 0xc666a4, 28: 0xc666b4, 30: 0xba9014, 31: 0xc666bc, 32: 0xbab40c, 33: 0xc666d0, 34: 0xc666d4, 35: 0xbab438, 36: 0xc666dc, 38: 0xbab400, 40: 0xbab42c, 41: 0xc666ec, 42: 0xc666f0, 45: 0xbab3f4, 46: 0xc666fc, 48: 0xc66700, 50: 0xbab8b8, 51: 0xc66708, 54: 0xc66718, 55: 0xbab3e8, 56: 0xc66720, 57: 0xc66724, 58: 0xc66730, 59: 0xc66734, 60: 0xbaa9c4, 62: 0xc6673c, 63: 0xc66740, 64: 0xc66744}
	if s.wrapper == 0x5eda30 {
		v, ok := newer[n]
		if !ok {
			v, ok = extendedNew[n]
		}
		return v, ok
	}
	v, ok := old[n]
	if !ok {
		v, ok = extendedOld[n]
	}
	return v, ok
}

// Preserve the original literal locations for 6..24 normal and 2..8 alt.
func (s simProfile) adaptiveDisp(n byte, alt bool) ([]byte, error) {
	var r uintptr
	var ok bool
	off := simOffset
	if alt {
		off = altSimOffset
	}
	if !alt && n >= 6 && n <= 24 {
		r = s.literals[n-6]
		ok = true
	} else if alt && n >= 2 && n <= 8 {
		r = s.altLiterals()[n-2]
		ok = true
	} else {
		r, ok = s.literal(n)
	}
	if !ok {
		return nil, fmt.Errorf("Нет проверенной константы %d", n)
	}
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(int64(r)-int64(s.wrapper+uintptr(off)+4)))
	return b, nil
}
func (s simProfile) adaptiveExpected(n, a byte) ([]byte, error) {
	x, e := s.adaptiveDisp(n, false)
	if e != nil {
		return nil, e
	}
	y, e := s.adaptiveDisp(a, true)
	if e != nil {
		return nil, e
	}
	b := append([]byte(nil), s.code...)
	copy(b[simOffset:], x)
	copy(b[altSimOffset:], y)
	return b, nil
}
func (s simProfile) verifyAdaptive(m memory, base uintptr, n, a byte) error {
	want, e := s.adaptiveExpected(n, a)
	if e != nil {
		return e
	}
	for _, v := range []struct {
		r uintptr
		b []byte
	}{{s.wrapper, want}, {s.helper, s.helperCode}, {s.caller, s.callerCode}} {
		b, e := m.read(base+v.r, len(v.b))
		if e != nil {
			return e
		}
		if !bytes.Equal(b, v.b) {
			return fmt.Errorf("Сигнатура симуляции %X не совпадает", v.r)
		}
	}
	for _, v := range []struct {
		n   byte
		alt bool
	}{{n, false}, {a, true}} {
		b, e := s.adaptiveDisp(v.n, v.alt)
		if e != nil {
			return e
		}
		off := simOffset
		if v.alt {
			off = altSimOffset
		}
		r := uintptr(int64(s.wrapper+uintptr(off)+4) + int64(int32(binary.LittleEndian.Uint32(b))))
		f, e := f32(m, base+r)
		if e != nil || f != float32(v.n) {
			return fmt.Errorf("Константа %d не подтверждена", v.n)
		}
	}
	return nil
}
func (p *profile) verifyCoefficients(m memory, base uintptr, c coefficients) error {
	if e := p.verifyMixed(m, base, c.UI, c.UIAlt); e != nil {
		return e
	}
	return p.simulation().verifyAdaptive(m, base, c.Sim, c.SimAlt)
}
func (p *profile) verifyDestination(m memory, base uintptr, c coefficients) error {
	s := p.simulation()
	// Check destination constants before any writes.
	for _, v := range []struct {
		n   byte
		alt bool
	}{{c.Sim, false}, {c.SimAlt, true}} {
		b, e := s.adaptiveDisp(v.n, v.alt)
		if e != nil {
			return e
		}
		off := simOffset
		if v.alt {
			off = altSimOffset
		}
		r := uintptr(int64(s.wrapper+uintptr(off)+4) + int64(int32(binary.LittleEndian.Uint32(b))))
		f, e := f32(m, base+r)
		if e != nil || f != float32(v.n) {
			return fmt.Errorf("Константа %d не подтверждена", v.n)
		}
	}
	return nil
}
func (p *profile) applyCoefficients(m pairMemory, base uintptr, c coefficients) error {
	if c.UI < stock || c.UIAlt < 2 {
		return fmt.Errorf("Недопустимый коэффициент UI")
	}
	if e := p.verifyPair(m, base, stock); e != nil {
		return e
	}
	s := p.simulation()
	if e := p.verifyDestination(m, base, c); e != nil {
		return e
	}
	for _, v := range []struct {
		off      int
		from, to byte
		alt      bool
	}{{simOffset, 6, c.Sim, false}, {altSimOffset, 2, c.SimAlt, true}} {
		a, _ := s.adaptiveDisp(v.from, v.alt)
		b, _ := s.adaptiveDisp(v.to, v.alt)
		if e := writeDisp(m, base+s.wrapper+uintptr(v.off), a, b); e != nil {
			return e
		}
	}
	if c.UI != 6 {
		if e := m.writeCode(base+p.guardRVA+patchOffset, c.UI); e != nil {
			return e
		}
	}
	if c.UIAlt != 2 {
		if e := m.writeCode(base+p.guardRVA+altUIOffset, c.UIAlt); e != nil {
			return e
		}
	}
	return p.verifyCoefficients(m, base, c)
}
func (p *profile) restoreCoefficients(m pairMemory, base uintptr, c coefficients) error {
	b, e := m.read(base+p.guardRVA, len(p.guard))
	if e != nil {
		return e
	}
	n, a := b[patchOffset], b[altUIOffset]
	if (n != 6 && n != c.UI) || (a != 2 && a != c.UIAlt) {
		return fmt.Errorf("Неизвестное состояние UI")
	}
	if e = p.verifyMixed(m, base, n, a); e != nil {
		return e
	}
	s := p.simulation()
	raw, e := m.read(base+s.wrapper, len(s.code))
	if e != nil {
		return e
	}
	var sn, sa byte
	ok := false
	for _, x := range []byte{6, c.Sim} {
		for _, y := range []byte{2, c.SimAlt} {
			want, er := s.adaptiveExpected(x, y)
			if er == nil && bytes.Equal(raw, want) {
				sn, sa, ok = x, y, true
			}
		}
	}
	if !ok {
		return fmt.Errorf("Неизвестное состояние симуляции")
	}
	if e = s.verifyAdaptive(m, base, sn, sa); e != nil {
		return e
	}
	if n != 6 {
		if e = m.writeCode(base+p.guardRVA+patchOffset, 6); e != nil {
			return e
		}
	}
	if a != 2 {
		if e = m.writeCode(base+p.guardRVA+altUIOffset, 2); e != nil {
			return e
		}
	}
	for _, v := range []struct {
		off      int
		from, to byte
		alt      bool
	}{{simOffset, sn, 6, false}, {altSimOffset, sa, 2, true}} {
		a, _ := s.adaptiveDisp(v.from, v.alt)
		b, _ := s.adaptiveDisp(v.to, v.alt)
		if e = writeDisp(m, base+s.wrapper+uintptr(v.off), a, b); e != nil {
			return e
		}
	}
	return p.verifyPair(m, base, stock)
}
func (s simProfile) observedAdaptive(m memory, base uintptr, c coefficients) (byte, byte, error) {
	for _, v := range []coefficients{c, stockCoefficients()} {
		if s.verifyAdaptive(m, base, v.Sim, v.SimAlt) == nil {
			return v.Sim, v.SimAlt, nil
		}
	}
	return 0, 0, fmt.Errorf("Неизвестное состояние симуляции")
}

// Compare physical point scales only when both probes refer to the same point
// and branch. Reject inconsistent samples rather than silently guess.
func branchRatio(rows []raceSample, branch string) (float64, int, error) {
	ratios := []float64{}
	for _, r := range rows {
		c, s := r.ClientProbe, r.ServerProbe
		if r.Error != "" || c.err != "" || s.err != "" || c.branch != branch || s.branch != branch || c.index != s.index || c.count != s.count || c.count <= 0 || c.scale <= 0 || s.scale <= 0 || c.conversion != 1 || s.conversion != 10 || math.Abs(float64(c.point-s.point)) > 1 {
			continue
		}
		v := float64(c.scale) * float64(s.conversion) / float64(s.scale)
		if v < 0.25 || v > 4 || math.IsNaN(v) || math.IsInf(v, 0) {
			continue
		}
		ratios = append(ratios, v)
	}
	if len(ratios) == 0 {
		return 0, 0, nil
	}
	sort.Float64s(ratios)
	mid := ratios[len(ratios)/2]
	if ratios[len(ratios)-1]-ratios[0] > 0.05*mid {
		return 0, len(ratios), fmt.Errorf("Разные масштабы точек: повторите калибровку в одной группе")
	}
	return mid, len(ratios), nil
}
func (s simProfile) chooseLiteral(want float64, min byte, alt bool) (byte, error) {
	if want > extendedMax || want < 1 || math.IsNaN(want) || math.IsInf(want, 0) {
		return 0, fmt.Errorf("Расчёт вне диапазона констант")
	}
	for i := int(min); i <= extendedMax; i++ {
		n := byte(i)
		if float64(n)+1e-6 >= want {
			if _, e := s.adaptiveDisp(n, alt); e == nil {
				return n, nil
			}
		}
	}
	return 0, fmt.Errorf("Нет подходящей константы")
}
func (p *profile) calibrate(n byte, rows []raceSample) (coefficients, string, error) {
	c := coefficients{n, alternate(n), n, alternate(n)}
	s := p.simulation()
	var notes []string
	for _, b := range []string{"normal", "alternate"} {
		ratio, k, e := branchRatio(rows, b)
		if e != nil {
			return c, "", e
		}
		if k == 0 {
			continue
		}
		u := c.UI
		if b == "alternate" {
			u = c.UIAlt
		}
		v, e := s.chooseLiteral(float64(u)*ratio, 2, b == "alternate")
		if e != nil {
			return c, "", e
		}
		if b == "normal" {
			c.Sim = v
		} else {
			c.SimAlt = v
		}
		notes = append(notes, fmt.Sprintf("%s ×%.3f (%d)", b, ratio, k))
	}
	if len(notes) == 0 {
		return c, "", fmt.Errorf("Нет сопоставимых данных дистанции; повторите в гонке")
	}
	return c, fmt.Sprint(notes), nil
}

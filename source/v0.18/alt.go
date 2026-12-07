package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

const altUIOffset = 7
const altSimOffset = 0x58

// Keep the ratio close to the original alternate/normal (2/6), rounded
// to an integer because the client passes an integer coefficient.
func alternate(n byte) byte { return (n + 1) / 3 }
func (s simProfile) altLiterals() [7]uintptr {
	if s.wrapper == 0x5eda30 {
		return [7]uintptr{0xc6639c, 0xbaa900, 0xbaa8f4, 0xbaa8f0, s.literals[0], s.literals[1], s.literals[2]}
	}
	return [7]uintptr{0xbd4c94, 0xb19320, 0xb19314, 0xb19310, s.literals[0], s.literals[1], s.literals[2]}
}
func (s simProfile) altDisplacement(a byte) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(int64(s.altLiterals()[a-2])-int64(s.wrapper+altSimOffset+4)))
	return b
}
func (s simProfile) expectedMixed(n, a byte) []byte {
	b := append([]byte(nil), s.code...)
	copy(b[simOffset:], s.displacement(n))
	copy(b[altSimOffset:], s.altDisplacement(a))
	return b
}
func (p *profile) guardMatchesMixed(b []byte, n, a byte) bool {
	if len(b) != len(p.guard) || n < 6 || a < 2 {
		return false
	}
	c := append([]byte(nil), p.guard...)
	c[patchOffset] = n
	c[altUIOffset] = a
	return bytes.Equal(b, c)
}
func (s simProfile) verifyAltLiterals(m memory, base uintptr) error {
	for i, r := range s.altLiterals() {
		b, e := m.read(base+r, 4)
		if e != nil {
			return e
		}
		if binary.LittleEndian.Uint32(b) != math.Float32bits(float32(i+2)) {
			return fmt.Errorf("Константа альтернативной ветки %X не совпадает", r)
		}
	}
	return nil
}

// Exact full signatures remain mandatory. Mixed states are only accepted
// during rollback of a known attempted transaction.
func (p *profile) restoreMixed(m pairMemory, base uintptr, attempt byte) error {
	if !allowedValue(attempt) {
		return fmt.Errorf("Неизвестное состояние патча")
	}
	b, e := m.read(base+p.guardRVA, len(p.guard))
	if e != nil {
		return e
	}
	n, a := b[patchOffset], b[altUIOffset]
	if (n != stock && n != attempt) || (a != 2 && a != alternate(attempt)) || !p.guardMatchesMixed(b, n, a) {
		return fmt.Errorf("Клиентский код изменён извне")
	}
	if e = p.verifyMixed(m, base, n, a); e != nil {
		return e
	}
	s := p.simulation()
	raw, e := m.read(base+s.wrapper, len(s.code))
	if e != nil {
		return e
	}
	sn, sa, ok := stock, byte(2), false
	for _, x := range []byte{stock, attempt} {
		for _, y := range []byte{2, alternate(attempt)} {
			if bytes.Equal(raw, s.expectedMixed(x, y)) {
				sn, sa, ok = x, y, true
			}
		}
	}
	if !ok {
		return fmt.Errorf("Симуляция изменена извне")
	}
	if e = s.verifyMixed(m, base, sn, sa); e != nil {
		return e
	}
	if n != stock {
		if e = m.writeCode(base+p.guardRVA+patchOffset, stock); e != nil {
			return e
		}
	}
	if a != 2 {
		if e = m.writeCode(base+p.guardRVA+altUIOffset, 2); e != nil {
			return e
		}
	}
	if sn != stock {
		if e = writeDisp(m, base+s.wrapper+simOffset, s.displacement(sn), s.displacement(stock)); e != nil {
			return e
		}
	}
	if sa != 2 {
		if e = writeDisp(m, base+s.wrapper+altSimOffset, s.altDisplacement(sa), s.altDisplacement(2)); e != nil {
			return e
		}
	}
	return p.verifyPair(m, base, stock)
}

// Full-range wrapper changes span more than the old 24-byte limit.
// Keep a bounded, shared policy for the real Windows writer and test doubles.
const maxCodeWriteSize = 128

func validateCodeWriteSize(n int) error {
	if n < 1 || n > maxCodeWriteSize {
		return fmt.Errorf("Недопустимый размер записи: %d (допустимо 1–%d)", n, maxCodeWriteSize)
	}
	return nil
}

func writeDisp(m pairMemory, addr uintptr, a, b []byte) error {
	if len(a) != len(b) {
		return fmt.Errorf("Размеры исходного и нового кода не совпадают")
	}
	lo, hi := 0, len(a)
	for lo < hi && a[lo] == b[lo] {
		lo++
	}
	for hi > lo && a[hi-1] == b[hi-1] {
		hi--
	}
	if lo == hi {
		return nil
	}
	if e := validateCodeWriteSize(hi - lo); e != nil {
		return e
	}
	return m.writeCodeBytes(addr+uintptr(lo), b[lo:hi])
}

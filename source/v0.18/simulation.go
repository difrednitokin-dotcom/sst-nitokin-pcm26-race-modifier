package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// The simulation's two-branch distance check mirrors the client check.
// Redirect only the normal branch's RIP-relative float load to an existing
// immutable float literal. No shared constants or unconditional jumps changed.
type simProfile struct {
	wrapper, helper, caller      uintptr
	code, helperCode, callerCode []byte
	literals                     [19]uintptr // integer values 6 through 24
}

const simOffset = 0x71 // displacement after F3 0F 10 0D, wrapper+0x6d
func (p *profile) simulation() simProfile {
	if p.name == "Patch 8" {
		return simProfile{0x5eda30, 0x5ed9f6, 0x5da769,
			decode("40534883ec20488bd9e8727afeff84c0740833c04883c4205bc3488b93880400008b8248070000ffc83983800400007c3c8b8af002000083e901740f83e901740a83e901740583f902752280ba28030000007519f30f100d10896700488bcbe8dcfeffff0fb6c04883c4205bc3f30f100da38a6700488bcbe8c3feffff0fb6c04883c4205bc3"),
			decode("f30f59c70f2ff00f287424300f96c048"), decode("e8c232010085c07515488b06488bceff50584c8d3d7e58a2ffe922"), [19]uintptr{0xc66548, 0xc6656c, 0xc665a0, 0xc665b8, 0xc665d8, 0xc665e0, 0xc665fc, 0xc66604, 0xc66628, 0xc66640, 0xc66644, 0xc66650, 0xc66654, 0xc66668, 0xc66674, 0xc66684, 0xc66688, 0xc66690, 0xc66694}}
	}
	return simProfile{0x570870, 0x570838, 0x55d43c,
		decode("40534883ec20488bd9e89279feff84c0740833c04883c4205bc3488b93880400008b8248070000ffc83983800400007c3c8b8af002000083e901740f83e901740a83e901740583f902752280ba28030000007519f30f100dc8436600488bcbe8ccfeffff0fb6c04883c4205bc3f30f100d4b456600488bcbe8b3feffff0fb6c04883c4205bc3"),
		decode("f30f59c70f2ff00f287424300f96c048"), decode("e82f34010085c0750e488b06488bceff5058e902feffff48897e38"), [19]uintptr{0xbd4e30, 0xbd4e54, 0xbd4e88, 0xbd4ea0, 0xbd4ec0, 0xbd4ec8, 0xbd4ee4, 0xbd4eec, 0xbd4f10, 0xbd4f28, 0xbd4f2c, 0xbd4f38, 0xbd4f3c, 0xbd4f50, 0xbd4f5c, 0xbd4f6c, 0xbd4f70, 0xbd4f78, 0xbd4f7c}}
}
func (s simProfile) displacement(n byte) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(int64(s.literals[n-stock])-int64(s.wrapper+simOffset+4)))
	return b
}
func (s simProfile) expected(n byte) []byte {
	return s.expectedMixed(n, alternate(n))
}
func (s simProfile) verify(m memory, base uintptr, n byte) error {
	return s.verifyMixed(m, base, n, alternate(n))
}
func (s simProfile) verifyMixed(m memory, base uintptr, n, a byte) error {
	if !allowedValue(n) || a < 2 || a > 8 {
		return fmt.Errorf("Недопустимый множитель симуляции")
	}
	for _, v := range []struct {
		r uintptr
		b []byte
	}{{s.wrapper, s.expectedMixed(n, a)}, {s.helper, s.helperCode}, {s.caller, s.callerCode}} {
		b, e := m.read(base+v.r, len(v.b))
		if e != nil {
			return e
		}
		if !bytes.Equal(b, v.b) {
			return fmt.Errorf("Сигнатура симуляции %X не совпадает", v.r)
		}
	}
	for i, r := range s.literals {
		b, e := m.read(base+r, 4)
		if e != nil {
			return e
		}
		if binary.LittleEndian.Uint32(b) != math.Float32bits(float32(int(stock)+i)) {
			return fmt.Errorf("Константа симуляции %X не совпадает", r)
		}
	}
	return s.verifyAltLiterals(m, base)
}
func (s simProfile) observed(m memory, base uintptr) (byte, error) {
	b, e := m.read(base+s.wrapper, len(s.code))
	if e != nil {
		return 0, e
	}
	for n := stock; n <= maxValue; n++ {
		if bytes.Equal(b, s.expected(n)) {
			return n, nil
		}
	}
	return 0, fmt.Errorf("Неизвестное состояние симуляции")
}

type pairMemory interface {
	memory
	writeCodeBytes(uintptr, []byte) error
}

func (p *profile) verifyPair(m memory, base uintptr, n byte) error {
	if e := p.verify(m, base, n); e != nil {
		return e
	}
	return p.simulation().verify(m, base, n)
}
func (s simProfile) change(m pairMemory, base uintptr, from, to byte) error {
	if !allowedValue(to) {
		return fmt.Errorf("Недопустимое значение")
	}
	if e := s.verify(m, base, from); e != nil {
		return e
	}
	if from == to {
		return nil
	}
	if e := writeDisp(m, base+s.wrapper+altSimOffset, s.altDisplacement(alternate(from)), s.altDisplacement(alternate(to))); e != nil {
		return e
	}
	if e := writeDisp(m, base+s.wrapper+simOffset, s.displacement(from), s.displacement(to)); e != nil {
		return e
	}
	return s.verify(m, base, to)
}
func (p *profile) changePair(m pairMemory, base uintptr, n byte) error {
	if !allowedValue(n) || n == stock {
		return fmt.Errorf("Недопустимое значение")
	}
	if e := p.verifyPair(m, base, stock); e != nil {
		return e
	}
	if e := p.simulation().change(m, base, stock, n); e != nil {
		return e
	}
	if e := p.change(m, base, stock, n); e != nil {
		return e
	}
	return p.verifyPair(m, base, n)
}

// Handles a partial application (one of the two writes completed). Never
// overwrite unexpected bytes; require restart if code cannot be identified.
func (p *profile) restorePair(m pairMemory, base uintptr, attempt byte) error {
	return p.restoreMixed(m, base, attempt)
}

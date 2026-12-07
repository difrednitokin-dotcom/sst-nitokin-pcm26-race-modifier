package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"testing"
)

func (m mock) writeCodeBytes(a uintptr, b []byte) error {
	if e := validateCodeWriteSize(len(b)); e != nil {
		return e
	}
	m.put(a, b)
	return nil
}
func loadPair(p *profile, base uintptr) mock {
	m := mock{}
	m.put(base+p.guardRVA, p.guard)
	m.put(base+p.helperRVA, p.helper)
	m.put(base+p.registrationRVA, p.registration)
	s := p.simulation()
	m.put(base+s.wrapper, s.code)
	m.put(base+s.helper, s.helperCode)
	m.put(base+s.caller, s.callerCode)
	for i, r := range s.literals {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, math.Float32bits(float32(int(stock)+i)))
		m.put(base+r, b)
	}
	for i, r := range s.altLiterals() {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, math.Float32bits(float32(i+2)))
		m.put(base+r, b)
	}
	return m
}
func TestPair(t *testing.T) {
	for _, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			base := uintptr(0x180000000)
			m := loadPair(p, base)
			s := p.simulation()
			if !bytes.Equal(s.code[simOffset:simOffset+4], s.displacement(stock)) {
				t.Fatal("wrong displacement offset")
			}
			for n := stock + 1; n <= maxValue; n++ {
				if e := p.changePair(m, base, n); e != nil {
					t.Fatal(e)
				}
				if e := p.verifyPair(m, base, n); e != nil {
					t.Fatal(e)
				}
				if e := p.restorePair(m, base, n); e != nil {
					t.Fatal(e)
				}
			}
			if e := s.change(m, base, 6, 12); e != nil {
				t.Fatal(e)
			}
			if e := p.restorePair(m, base, 12); e != nil {
				t.Fatal(e)
			}
			m[base+s.caller] = 0
			if e := p.changePair(m, base, 12); e == nil || m[base+p.guardRVA+patchOffset] != stock {
				t.Fatal("invalid signature accepted")
			}
		})
	}
}

type diskPE struct{ f *pe.File }

func (m diskPE) read(a uintptr, n int) ([]byte, error) {
	r := a - 0x180000000
	for _, s := range m.f.Sections {
		start := uintptr(s.VirtualAddress)
		if r >= start && r+uintptr(n) <= start+uintptr(s.Size) {
			b, e := s.Data()
			if e != nil {
				return nil, e
			}
			return b[r-start : r-start+uintptr(n)], nil
		}
	}
	return nil, fmt.Errorf("unmapped RVA %X", r)
}
func (m diskPE) writeCode(a uintptr, b byte) error { return fmt.Errorf("read-only") }
func TestActualDLL(t *testing.T) {
	for i, p := range profiles {
		path := os.Getenv([]string{"PCM_OLD_DLL", "PCM_NEW_DLL"}[i])
		if path == "" {
			continue
		}
		f, e := pe.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.verifyPair(diskPE{f}, 0x180000000, 6); e != nil {
			t.Fatal(p.name, e)
		}
		f.Close()
	}
}

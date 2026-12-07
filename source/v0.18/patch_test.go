package main

import (
	"bytes"
	"fmt"
	"testing"
)

type mock map[uintptr]byte

func (m mock) read(a uintptr, n int) ([]byte, error) {
	b := make([]byte, n)
	for i := range b {
		v, ok := m[a+uintptr(i)]
		if !ok {
			return nil, fmt.Errorf("unmapped")
		}
		b[i] = v
	}
	return b, nil
}
func (m mock) writeCode(a uintptr, v byte) error { m[a] = v; return nil }
func (m mock) put(a uintptr, b []byte) {
	for i, v := range b {
		m[a+uintptr(i)] = v
	}
}
func TestPatch(t *testing.T) {
	for _, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			m := mock{}
			base := uintptr(0x180000000)
			m.put(base+p.guardRVA, p.guard)
			m.put(base+p.helperRVA, p.helper)
			m.put(base+p.registrationRVA, p.registration)
			for n := stock + 1; n <= maxValue; n++ {
				if e := p.change(m, base, 6, n); e != nil {
					t.Fatal(e)
				}
				if e := p.change(m, base, n, 6); e != nil {
					t.Fatal(e)
				}
			}
			b, _ := m.read(base+p.guardRVA, len(p.guard))
			if !bytes.Equal(b, p.guard) {
				t.Fatal("restore")
			}
			if e := p.change(m, base, 6, 99); e == nil {
				t.Fatal("invalid")
			}
			m[base+p.guardRVA] = 0
			if e := p.change(m, base, 6, 10); e == nil || m[base+p.guardRVA+patchOffset] != 6 {
				t.Fatal("guard")
			}
		})
	}
}
func TestHash(t *testing.T) {
	for _, p := range profiles {
		for _, h := range p.hashes {
			if profileForHash(h) != p {
				t.Fatal(h)
			}
		}
	}
	if profileForHash("unknown") != nil {
		t.Fatal("unknown")
	}
}
func TestProcessCandidate(t *testing.T) {
	for _, n := range []string{"PCM.exe", "PCM-Win64-Shipping.exe", "pcm26.exe"} {
		if !isGameCandidate(n) {
			t.Fatal(n)
		}
	}
	for _, n := range []string{"steam.exe", "PCM.dll", "xPCM.exe"} {
		if isGameCandidate(n) {
			t.Fatal(n)
		}
	}
}

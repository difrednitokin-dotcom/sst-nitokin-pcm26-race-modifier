package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestAlternateAndMixedRollback(t *testing.T) {
	for _, p := range profiles {
		base := uintptr(0x180000000)
		s := p.simulation()
		if alternate(6) != 2 || alternate(24) != 8 {
			t.Fatal("ratio")
		}
		if !bytes.Equal(s.code[altSimOffset:altSimOffset+4], s.altDisplacement(2)) {
			t.Fatal("alternate stock displacement")
		}
		for mask := 0; mask < 16; mask++ {
			m := loadPair(p, base)
			if mask&1 != 0 {
				m[base+p.guardRVA+patchOffset] = 24
			}
			if mask&2 != 0 {
				m[base+p.guardRVA+altUIOffset] = 8
			}
			if mask&4 != 0 {
				m.put(base+s.wrapper+simOffset, s.displacement(24))
			}
			if mask&8 != 0 {
				m.put(base+s.wrapper+altSimOffset, s.altDisplacement(8))
			}
			if e := p.restorePair(m, base, 24); e != nil {
				t.Fatalf("%s mask %d: %v", p.name, mask, e)
			}
		}
		m := loadPair(p, base)
		m[base+p.guardRVA+altUIOffset] = 9
		if e := p.restorePair(m, base, 24); e == nil {
			t.Fatal("unknown alt accepted")
		}
	}
}
func TestRosterAndBranch(t *testing.T) {
	for _, p := range profiles {
		m := mock{}
		base := uintptr(0x180000000)
		client, arr, track := uintptr(0x30000000), uintptr(0x30001000), uintptr(0x30002000)
		vt := base + p.clientRVA()
		q := func(a, v uintptr) { b := make([]byte, 8); binary.LittleEndian.PutUint64(b, uint64(v)); m.put(a, b) }
		d := func(a uintptr, v int32) {
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, uint32(v))
			m.put(a, b)
		}
		q(client+0x38, arr)
		q(client+0x40, arr+16)
		for _, v := range []struct {
			slot, delta uintptr
			sig         string
		}{{0x10, 0, "8b81f8000000c3"}, {0x18, 0x30, "8b81fc000000c3"}, {0x20, 0x50, "8b8100010000c3"}, {0x30, 0x80, "0fb68118010000c3"}, {0x178, 0x40, "8991fc000000c3"}} {
			a := base + p.orderGetterRVA() + v.delta
			q(vt+v.slot, a)
			m.put(a, decode(v.sig))
		}
		d(track+0x1a8, 3)
		d(track+0x3a0, 2)
		m[track+0x2cc] = 0
		for i := 0; i < 2; i++ {
			obj := uintptr(0x30003000 + i*0x1000)
			q(arr+uintptr(i)*8, obj)
			q(obj, vt)
			q(obj+0x210, track)
			d(obj+0x218, int32(i+1))
			d(obj+0x28c, int32(100+i))
			d(obj+0x290, int32(i))
			m.put(obj+0xf8, make([]byte, 0x21))
			d(obj+0xf8, 10)
			d(obj+0x100, 1)
		}
		r, e := p.readRoster(m, base, client)
		if e != nil || len(r) != 2 || r[0].Branch != "normal" || r[1].Branch != "alternate" || r[1].ID != 101 || r[1].Error != "" {
			t.Fatalf("%+v %v", r, e)
		}
		m[track+0x2cc] = 1
		r, e = p.readRoster(m, base, client)
		if e != nil || r[1].Branch != "normal" {
			t.Fatal("flag branch")
		}
		q(arr+8, 0)
		r, e = p.readRoster(m, base, client)
		if e != nil || r[1].Error == "" {
			t.Fatal("invalid pointer accepted")
		}
	}
}

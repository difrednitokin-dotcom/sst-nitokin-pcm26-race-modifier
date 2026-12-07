package main

import (
	"encoding/binary"
	"testing"
)

func TestOrderTrace(t *testing.T) {
	for _, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			m := mock{}
			base := uintptr(0x180000000)
			client := uintptr(0x30000000)
			player := uintptr(0x30001000)
			arr := uintptr(0x30002000)
			vt := base + p.clientRVA()
			q := func(a, v uintptr) { b := make([]byte, 8); binary.LittleEndian.PutUint64(b, uint64(v)); m.put(a, b) }
			d := func(a uintptr, v int32) {
				b := make([]byte, 4)
				binary.LittleEndian.PutUint32(b, uint32(v))
				m.put(a, b)
			}
			q(client+0x170, player)
			q(client+0x38, arr)
			q(client+0x40, arr+8)
			q(arr, player)
			q(player, vt)
			d(player+0x290, 0)
			d(player+0x28c, 1234)
			for _, v := range []struct {
				slot, delta uintptr
				sig         string
			}{{0x10, 0, "8b81f8000000c3"}, {0x18, 0x30, "8b81fc000000c3"}, {0x20, 0x50, "8b8100010000c3"}, {0x30, 0x80, "0fb68118010000c3"}, {0x178, 0x40, "8991fc000000c3"}} {
				a := base + p.orderGetterRVA() + v.delta
				q(vt+v.slot, a)
				m.put(a, decode(v.sig))
			}
			m.put(player+0xf8, make([]byte, 0x21))
			d(player+0xf8, 6)
			d(player+0xfc, 7)
			d(player+0x100, 23)
			m[player+0x118] = 1
			s, e := p.readOrder(m, base, client)
			if e != nil || s != (orderSample{1234, 0, 6, 7, 23, 1}) {
				t.Fatalf("sample: %+v %v", s, e)
			}
			d(player+0xfc, 12)
			s, e = p.readOrder(m, base, client)
			if e != nil || s.Future != 12 {
				t.Fatalf("future: %+v %v", s, e)
			}
			m[base+p.orderGetterRVA()] = 0
			if _, e = p.readOrder(m, base, client); e == nil {
				t.Fatal("bad signature accepted")
			}
			m[base+p.orderGetterRVA()] = 0x8b
			q(arr, player+8)
			if _, e = p.readOrder(m, base, client); e == nil {
				t.Fatal("bad player accepted")
			}
		})
	}
}

package main

import (
	"debug/pe"
	"encoding/binary"
	"math"
	"os"
	"testing"
)

func TestTelemetryDLL(t *testing.T) {
	for i, p := range profiles {
		path := os.Getenv([]string{"PCM_OLD_DLL", "PCM_NEW_DLL"}[i])
		if path == "" {
			continue
		}
		f, e := pe.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		if e = p.verifyTelemetry(diskPE{f}, 0x180000000); e != nil {
			t.Error(p.name, e)
		}
		f.Close()
	}
}
func TestDistanceProbe(t *testing.T) {
	m := mock{}
	q := func(a, v uintptr) { b := make([]byte, 8); binary.LittleEndian.PutUint64(b, uint64(v)); m.put(a, b) }
	d := func(a uintptr, v int32) {
		b := make([]byte, 4)
		binary.LittleEndian.PutUint32(b, uint32(v))
		m.put(a, b)
	}
	f := func(a uintptr, v float32) { d(a, int32(math.Float32bits(v))) }
	obj, tr, arr := uintptr(0x30000000), uintptr(0x30001000), uintptr(0x30002000)
	q(obj+0x210, tr)
	d(obj+0x218, 1)
	d(tr+0x1a8, 2)
	d(tr+0x3a0, 2)
	m[tr+0x2cc] = 0
	q(tr+0x1b0, arr)
	q(tr+0x1b8, arr+0x90)
	f(obj+0x18, 30)
	f(arr+0x48, 4)
	f(arr+0x4c, 60)
	r := clientDistance(m, obj)
	c := r.csv(24, 8)
	if r.err != "" || c[4] != "alternate" || c[8] != "30" || c[10] != "32" || c[11] != "true" {
		t.Fatal(r, c)
	}
	f(arr+0x48, 0)
	zero := clientDistance(m, obj)
	if zero.err == "" || zero.csv(24, 8)[7] != "0" || zero.csv(24, 8)[0] != "1" {
		t.Fatal("zero scale diagnostic lost", zero)
	}
	q(tr+0x1b8, arr+8)
	if clientDistance(m, obj).err == "" {
		t.Fatal("invalid vector accepted")
	}
}
func TestServerProbe(t *testing.T) {
	for _, p := range profiles {
		m := mock{}
		q := func(a, v uintptr) { b := make([]byte, 8); binary.LittleEndian.PutUint64(b, uint64(v)); m.put(a, b) }
		d := func(a uintptr, v int32) {
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, uint32(v))
			m.put(a, b)
		}
		f := func(a uintptr, v float32) { d(a, int32(math.Float32bits(v))) }
		base, obj, tr, arr := uintptr(0x180000000), uintptr(0x30000000), uintptr(0x30001000), uintptr(0x30002000)
		_, _, _, vt, _, conv := p.telemetryRVAs()
		q(obj+0x270, base+vt)
		q(obj+0x488, tr)
		d(obj+0x480, 0)
		d(tr+0x748, 1)
		d(tr+0x2f0, 0)
		m[tr+0x328] = 0
		q(tr+0x750, arr)
		q(tr+0x758, arr+0xdf8)
		f(obj+0x2c8, 30)
		f(arr+0xda8, 60)
		f(arr+0xda4, 12)
		f(base+conv, 10)
		d(arr+0xdb0, 0)
		r := p.serverDistance(m, base, obj)
		c := r.csv(24, 8)
		if r.err != "" || c[8] != "300" || c[10] != "288" || c[11] != "false" || c[13] != "300" {
			t.Fatal(r, c)
		}
		f(arr+0xda4, 15)
		r = p.serverDistance(m, base, obj)
		if r.csv(24, 8)[11] != "true" {
			t.Fatal("should pass")
		}
		d(arr+0xdb0, 1)
		r = p.serverDistance(m, base, obj)
		if r.csv(24, 8)[11] != "false" {
			t.Fatal("blocked point should fail")
		}
		f(arr+0xda4, 0)
		r = p.serverDistance(m, base, obj)
		if r.err == "" || r.csv(24, 8)[9] != "1" || r.csv(24, 8)[7] != "0" {
			t.Fatal("missing blocked point diagnostic", r)
		}
	}
}

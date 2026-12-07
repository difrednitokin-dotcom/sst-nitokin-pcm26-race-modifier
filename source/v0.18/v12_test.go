package main

import (
	"debug/pe"
	"encoding/binary"
	"math"
	"os"
	"testing"
)

func examplePoint(index, count int32, branch string, scale, point float32) raceSample {
	return raceSample{ClientProbe: distanceProbe{branch: branch, index: index, count: count, point: point, scale: 150, conversion: 1}, ServerProbe: distanceProbe{branch: branch, index: index, count: count, point: point, scale: scale, conversion: 10}}
}
func TestV12Planning(t *testing.T) {
	for _, p := range profiles {
		mid := examplePoint(0, 2, "normal", 746.00891, 14985.314)
		last := examplePoint(1, 2, "alternate", 826.95575, 20100)
		cfg := distanceSettings{Finish: 60, Intermediate: 24}
		c, _, e := p.planDistance(cfg, []raceSample{mid, last})
		if e != nil || c.UI != 24 || c.Sim != 50 || c.UIAlt != 20 || c.SimAlt != 38 {
			t.Fatalf("%s %+v %v", p.name, c, e)
		}
		c, _, e = p.planDistance(distanceSettings{60, 60, false}, []raceSample{mid})
		if e != nil || c.UI != 60 || c.Sim < 121 {
			t.Fatalf("x10: %+v %v", c, e)
		}
		conflict := last
		conflict.ClientProbe.branch = "normal"
		conflict.ServerProbe.branch = "normal"
		if _, _, e = p.planDistance(cfg, []raceSample{mid, conflict}); e == nil {
			t.Fatal("mixed shared branch allowed")
		}
		c, _, e = p.planDistance(distanceSettings{6, 6, true}, []raceSample{mid})
		if e != nil || c.UI < 100 || c.Sim < 201 {
			t.Fatalf("full: %+v %v", c, e)
		}
		tooLong := mid
		tooLong.ClientProbe.point = 50000
		tooLong.ServerProbe.point = 50000
		if _, _, e = p.planDistance(distanceSettings{6, 6, true}, []raceSample{tooLong}); e == nil {
			t.Fatal("unbounded mode accepted")
		}
		if lo, hi := previewRange([]raceSample{mid}, false); lo != 9 || hi != 9 {
			t.Fatal(lo, hi)
		}
		if lo, hi := previewRange([]raceSample{mid}, true); lo != 0 || hi != 0 {
			t.Fatal(lo, hi)
		}
		if _, e = p.simulation().chooseLiteral(255, 2, false); e != nil {
			t.Fatal(e)
		}
		if _, e = p.simulation().chooseLiteral(256, 2, false); e == nil {
			t.Fatal("out of range")
		}
	}
}
func TestV12ExtendedDLL(t *testing.T) {
	for i, p := range profiles {
		path := os.Getenv([]string{"PCM_OLD_DLL", "PCM_NEW_DLL"}[i])
		if path == "" {
			t.Skip("original DLLs not provided")
		}
		f, e := pe.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		base := uintptr(0x180000000)
		disk := diskPE{f}
		s := p.simulation()
		for n := 65; n <= 255; n++ {
			for _, alt := range []bool{false, true} {
				d, e := s.adaptiveDisp(byte(n), alt)
				if e != nil {
					continue
				}
				off := simOffset
				if alt {
					off = altSimOffset
				}
				a := base + uintptr(int64(s.wrapper+uintptr(off)+4)+int64(int32(binary.LittleEndian.Uint32(d))))
				v, e := f32(disk, a)
				if e != nil || v != float32(n) {
					t.Fatalf("%s %d %t: %v %v", p.name, n, alt, v, e)
				}
			}
		}
		f.Close()
		// Check write and rollback of independent extended values and full range.
		for _, c := range []coefficients{{60, 20, 125, 38}, {100, 2, 205, 2}, {6, 20, 6, 38}, {255, 2, 255, 2}} {
			m := loadPair(p, base)
			for _, x := range []struct {
				n   byte
				alt bool
			}{{c.Sim, false}, {c.SimAlt, true}} {
				d, e := s.adaptiveDisp(x.n, x.alt)
				if e != nil {
					t.Fatal(e)
				}
				off := simOffset
				if x.alt {
					off = altSimOffset
				}
				a := base + uintptr(int64(s.wrapper+uintptr(off)+4)+int64(int32(binary.LittleEndian.Uint32(d))))
				b := make([]byte, 4)
				binary.LittleEndian.PutUint32(b, math.Float32bits(float32(x.n)))
				m.put(a, b)
			}
			if e = p.applyCoefficients(m, base, c); e != nil {
				t.Fatal(c, e)
			}
			if e = p.verifyCoefficients(m, base, c); e != nil {
				t.Fatal(c, e)
			}
			if e = p.restoreCoefficients(m, base, c); e != nil {
				t.Fatal(c, e)
			}
		}
	}
}

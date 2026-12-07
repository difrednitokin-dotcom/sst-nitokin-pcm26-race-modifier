package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"math"
	"os"
	"testing"
)

func TestAdaptiveActualDLL(t *testing.T) {
	for i, p := range profiles {
		path := os.Getenv([]string{"PCM_OLD_DLL", "PCM_NEW_DLL"}[i])
		if path == "" {
			continue
		}
		f, e := pe.Open(path)
		if e != nil {
			t.Fatal(e)
		}
		s := p.simulation()
		for n := byte(2); n <= 64; n++ {
			for _, a := range []bool{false, true} {
				d, e := s.adaptiveDisp(n, a)
				if e != nil {
					continue
				}
				off := simOffset
				if a {
					off = altSimOffset
				}
				r := uintptr(int64(s.wrapper+uintptr(off)+4) + int64(int32(binary.LittleEndian.Uint32(d))))
				v, e := f32(diskPE{f}, 0x180000000+r)
				if e != nil || v != float32(n) {
					t.Fatalf("%s %d %t: %v %v", p.name, n, a, v, e)
				}
			}
		}
		f.Close()
	}
}
func TestAdaptiveCalibrationAndRollback(t *testing.T) {
	for _, p := range profiles {
		base := uintptr(0x180000000)
		s := p.simulation()
		row := raceSample{ClientProbe: distanceProbe{branch: "normal", index: 0, count: 2, point: 14985.314, scale: 150, conversion: 1}, ServerProbe: distanceProbe{branch: "normal", index: 0, count: 2, point: 14985.314, scale: 826.95575, conversion: 10}}
		c, _, e := p.calibrate(24, []raceSample{row})
		if e != nil || c != (coefficients{24, 8, 45, 8}) {
			t.Fatal(c, e)
		}
		if _, _, e = p.calibrate(24, nil); e == nil {
			t.Fatal("accepted empty calibration")
		}
		bad := row
		bad.ServerProbe.scale = 500
		if _, _, e = p.calibrate(24, []raceSample{row, bad}); e == nil {
			t.Fatal("accepted divergent scale")
		}
		for mask := 0; mask < 16; mask++ {
			m := loadPair(p, base)
			r, _ := s.literal(45)
			b := make([]byte, 4)
			binary.LittleEndian.PutUint32(b, math.Float32bits(45))
			m.put(base+r, b)
			if mask&1 != 0 {
				m[base+p.guardRVA+patchOffset] = c.UI
			}
			if mask&2 != 0 {
				m[base+p.guardRVA+altUIOffset] = c.UIAlt
			}
			if mask&4 != 0 {
				d, _ := s.adaptiveDisp(c.Sim, false)
				m.put(base+s.wrapper+simOffset, d)
			}
			if mask&8 != 0 {
				d, _ := s.adaptiveDisp(c.SimAlt, true)
				m.put(base+s.wrapper+altSimOffset, d)
			}
			if e := p.restoreCoefficients(m, base, c); e != nil {
				t.Fatalf("mask %d %v", mask, e)
			}
			if e := p.applyCoefficients(m, base, c); e != nil {
				t.Fatal(e)
			}
			n, a, e := s.observedAdaptive(m, base, c)
			if n != 45 || a != 8 || e != nil {
				t.Fatal(n, a, e)
			}
			if e = p.restoreCoefficients(m, base, c); e != nil {
				t.Fatal(e)
			}
			raw, _ := m.read(base+s.wrapper, len(s.code))
			if !bytes.Equal(raw, s.code) {
				t.Fatal("not restored")
			}
		}
	}
}

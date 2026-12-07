package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
)

func TestFullRangeWrappers(t *testing.T) {
	base := uintptr(0x180000000)
	for i, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			patches := p.fullPatches()
			if path := os.Getenv([]string{"PCM_OLD_DLL", "PCM_NEW_DLL"}[i]); path != "" {
				f, e := pe.Open(path)
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
				if e = p.checkFull(diskPE{f}, base, true, false); e != nil {
					t.Fatal(e)
				}
			}
			m := loadPair(p, base)
			_, getter, _, _, _, _ := p.telemetryRVAs()
			m.put(base+getter, fullPointGetterSignature())
			for _, v := range patches {
				m.put(base+v.rva, v.original)
			}
			if e := p.changeFull(m, base, true); e != nil {
				t.Fatal(e)
			}
			if e := p.checkFull(m, base, false, true); e != nil {
				t.Fatal(e)
			}
			if e := p.changeFull(m, base, false); e != nil {
				t.Fatal(e)
			}
			if e := p.verifyPair(m, base, stock); e != nil {
				t.Fatal(e)
			}
			for _, v := range patches {
				m.put(base+v.rva, v.changed)
				if e := p.changeFull(m, base, false); e != nil {
					t.Fatal("partial rollback", e)
				}
			}
			for _, v := range patches {
				b, _ := m.read(base+v.rva, len(v.original))
				if !bytes.Equal(b, v.original) {
					t.Fatal("rollback")
				}
			}
			m[base+patches[0].rva] = 0
			if e := p.changeFull(m, base, true); e == nil {
				t.Fatal("unknown accepted")
			}
		})
	}
}

func TestFullPointControlFlow(t *testing.T) {
	for _, p := range profiles {
		s := p.simulation()
		b := p.fullPatches()[1].changed[9:]
		for _, edge := range []struct{ op, end int }{{10, 12}, {22, 24}, {32, 34}} {
			if edge.end+int(int8(b[edge.op+1])) != 54 {
				t.Fatal("wrong false branch", p.name, edge)
			}
		}
		if b[34] != 0xe8 {
			t.Fatal("missing point getter call")
		}
		getter := int64(s.wrapper) + 9 + 39 + int64(int32(binary.LittleEndian.Uint32(b[35:39])))
		_, want, _, _, _, _ := p.telemetryRVAs()
		if getter != int64(want) {
			t.Fatal("wrong getter target")
		}
		if !bytes.Equal(b[54:62], decode("33c04883c4205bc3")) {
			t.Fatal("false epilogue")
		}
	}
}

// Use the same bounded write policy as Windows, in both directions.
type sizeRecordingMemory struct {
	mock
	writes []int
	limit  int
}

func (m *sizeRecordingMemory) writeCodeBytes(a uintptr, b []byte) error {
	m.writes = append(m.writes, len(b))
	if len(b) > m.limit {
		return fmt.Errorf("legacy limit: %d", len(b))
	}
	return m.mock.writeCodeBytes(a, b)
}
func TestFullRangeWriteSizeRegression(t *testing.T) {
	for _, p := range profiles {
		t.Run(p.name, func(t *testing.T) {
			base := uintptr(0x180000000)
			m := &sizeRecordingMemory{mock: loadPair(p, base), limit: 24}
			_, getter, _, _, _, _ := p.telemetryRVAs()
			m.put(base+getter, fullPointGetterSignature())
			for _, v := range p.fullPatches() {
				m.put(base+v.rva, v.original)
			}
			if e := p.changeFull(m, base, true); e == nil {
				t.Fatal("old limit unexpectedly accepted")
			}
			t.Logf("legacy limit failed at write lengths %v", m.writes)
			m.limit = maxCodeWriteSize
			if e := p.changeFull(m, base, false); e != nil {
				t.Fatal("recover partial legacy write", e)
			}
			m.writes = nil
			if e := p.changeFull(m, base, true); e != nil {
				t.Fatal(e)
			}
			if e := p.changeFull(m, base, false); e != nil {
				t.Fatal(e)
			}
			t.Logf("apply and restore write lengths %v", m.writes)
			if e := p.verifyPair(m, base, stock); e != nil {
				t.Fatal(e)
			}
		})
	}
	for _, n := range []int{0, 129, -1} {
		if validateCodeWriteSize(n) == nil {
			t.Fatal("invalid size accepted", n)
		}
	}
	if validateCodeWriteSize(128) != nil {
		t.Fatal("valid bound rejected")
	}
}

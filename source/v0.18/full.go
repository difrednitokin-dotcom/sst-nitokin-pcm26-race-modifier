package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// The full-range variant operates only on the follow-specific wrappers, not
// their shared distance helpers. Full range also ignores the point-type flag
// that originally rejects follow orders before the distance check. A valid
// track, point index and actual point record are still required.
type fullPatch struct {
	rva               uintptr
	original, changed []byte
}

func (p *profile) fullPatches() []fullPatch {
	s := p.simulation()
	ui := append(decode("498b90100200008b82a8010000ffc8413980180200007c248b8aa00300002bce740d2bce74092bce740583f902750d"), p.guard...)
	uc := append([]byte(nil), ui...)
	// EAX = point count, R8 = client rider, EBX = false, ESI = true.
	// Branches target the existing result-return block at guard+31.
	copy(uc[13:], decode("85c07e3d418b881802000039c173328bdeeb2e9090"))
	sc := append([]byte(nil), s.code...)
	// Preserve the original prologue. Resolve the point record with the game's
	// verified vector getter, ignoring only its point-type/blocked flag.
	// Null track, out-of-range index and missing record all return false.
	_, getter, _, _, _, _ := p.telemetryRVAs()
	code := decode("488b8b880400004885c974004881c1480700008339007e008b93800400003b117300e8000000004885c00f95c00fb6c04883c4205bc333c04883c4205bc3")
	// Conditional branches target the false epilogue. Relative CALL is
	// computed from the exact profile-specific instruction address.
	const start = 9
	const callAt = 34
	const falseAt = 54
	code[11] = byte(falseAt - 12)
	code[23] = byte(falseAt - 24)
	code[33] = byte(falseAt - 34)
	binary.LittleEndian.PutUint32(code[callAt+1:], uint32(int64(getter)-int64(s.wrapper+start+callAt+5)))
	copy(sc[start:], code)
	return []fullPatch{{p.guardRVA - 0x2f, ui, uc}, {s.wrapper, s.code, sc}}
}
func fullPointGetterSignature() []byte {
	return decode("4883ec3849b93feea0d97c5a1ef585d278294c8b4108488b4110492bc048c1f803490fafc13bd07d124863c24869c0f80d00004903c04883c438c3")
}
func (p *profile) checkFull(m memory, base uintptr, allowStock, allowFull bool) error {
	if e := p.verifyMixed(m, base, 6, 2); e != nil {
		return e
	}
	s := p.simulation()
	_, getter, _, _, _, _ := p.telemetryRVAs()
	for _, v := range []struct {
		r uintptr
		b []byte
	}{{s.helper, s.helperCode}, {s.caller, s.callerCode}, {getter, fullPointGetterSignature()}} {
		got, e := m.read(base+v.r, len(v.b))
		if e != nil || !bytes.Equal(got, v.b) {
			return fmt.Errorf("Сигнатура полной дистанции %X не совпадает", v.r)
		}
	}
	for _, v := range p.fullPatches() {
		got, e := m.read(base+v.rva, len(v.original))
		if e != nil {
			return e
		}
		if !(allowStock && bytes.Equal(got, v.original)) && !(allowFull && bytes.Equal(got, v.changed)) {
			return fmt.Errorf("Неизвестный код полной дистанции %X", v.rva)
		}
	}
	return nil
}
func (p *profile) changeFull(m pairMemory, base uintptr, on bool) error {
	if on {
		if e := p.verifyPair(m, base, stock); e != nil {
			return e
		}
	}
	if e := p.checkFull(m, base, true, !on); e != nil {
		return e
	}
	for _, v := range p.fullPatches() {
		old, new := v.original, v.changed
		if !on {
			old, new = new, old
		}
		got, e := m.read(base+v.rva, len(old))
		if e != nil {
			return e
		}
		if bytes.Equal(got, new) {
			continue
		}
		if !bytes.Equal(got, old) {
			return fmt.Errorf("Код изменился перед записью")
		}
		if e = writeDisp(m, base+v.rva, old, new); e != nil {
			return e
		}
	}
	return p.checkFull(m, base, !on, on)
}

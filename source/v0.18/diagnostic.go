package main

import (
	"encoding/binary"
	"fmt"
)

type orderSample struct{ ID, Index, Current, Future, TargetRaw, Flag118 int32 }

// The two supported client vtables and their simple field getters were checked
// in the corresponding on-disk DLL. No function is invoked in the game process.
func (p *profile) clientRVA() uintptr {
	if p.name == "Patch 8" {
		return 0xc04bf0
	}
	return 0xb73660
}
func (p *profile) orderGetterRVA() uintptr {
	if p.name == "Patch 8" {
		return 0x569110
	}
	return 0x4ee660
}
func (p *profile) readOrder(m memory, base, client uintptr) (orderSample, error) {
	var s orderSample
	ptr := func(a uintptr) (uintptr, error) {
		b, e := m.read(a, 8)
		if e != nil {
			return 0, e
		}
		v := uintptr(binary.LittleEndian.Uint64(b))
		if v < 0x10000 || v >= 0x800000000000 {
			return 0, fmt.Errorf("Некорректный указатель")
		}
		return v, nil
	}
	i32 := func(a uintptr) (int32, error) {
		b, e := m.read(a, 4)
		if e != nil {
			return 0, e
		}
		return int32(binary.LittleEndian.Uint32(b)), nil
	}
	player, e := ptr(client + 0x170)
	if e != nil {
		return s, e
	}
	vt, e := ptr(player)
	if e != nil || vt != base+p.clientRVA() {
		return s, fmt.Errorf("Неизвестный тип клиентского гонщика")
	}
	arr, e := ptr(client + 0x38)
	if e != nil {
		return s, e
	}
	end, e := ptr(client + 0x40)
	if e != nil {
		return s, e
	}
	if end <= arr || (end-arr)%8 != 0 || (end-arr)/8 > 200 {
		return s, fmt.Errorf("Некорректный список гонщиков")
	}
	s.Index, e = i32(player + 0x290)
	if e != nil || s.Index < 0 || uintptr(s.Index) >= (end-arr)/8 {
		return s, fmt.Errorf("Некорректный индекс игрока")
	}
	obj, e := ptr(arr + uintptr(s.Index)*8)
	if e != nil || obj != player {
		return s, fmt.Errorf("Игрок не совпал со списком гонщиков")
	}
	s.ID, e = i32(player + 0x28c)
	if e != nil || s.ID <= 0 {
		return s, fmt.Errorf("Некорректный ID")
	}
	// Verify actual live vtable targets and their exact getter bytes.
	for _, v := range []struct {
		slot, rva uintptr
		sig       string
	}{
		{0x10, p.orderGetterRVA(), "8b81f8000000c3"}, {0x18, p.orderGetterRVA() + 0x30, "8b81fc000000c3"}, {0x20, p.orderGetterRVA() + 0x50, "8b8100010000c3"}, {0x30, p.orderGetterRVA() + 0x80, "0fb68118010000c3"}, {0x178, p.orderGetterRVA() + 0x40, "8991fc000000c3"},
	} {
		a, e := ptr(vt + v.slot)
		if e != nil || a != base+v.rva {
			return s, fmt.Errorf("Vtable приказа не совпадает")
		}
		want := decode(v.sig)
		b, e := m.read(a, len(want))
		if e != nil || string(b) != string(want) {
			return s, fmt.Errorf("Сигнатура приказа не совпадает")
		}
	}
	b, e := m.read(player+0xf8, 0x21)
	if e != nil {
		return s, e
	}
	s.Current = int32(binary.LittleEndian.Uint32(b))
	s.Future = int32(binary.LittleEndian.Uint32(b[4:]))
	s.TargetRaw = int32(binary.LittleEndian.Uint32(b[8:]))
	s.Flag118 = int32(b[0x20])
	// Raw internal enum values; no assumed semantic mapping.
	if s.Current < -1 || s.Current > 255 || s.Future < -1 || s.Future > 255 {
		return s, fmt.Errorf("Поля приказа вне ожидаемого диапазона")
	}
	if again, e := ptr(client + 0x170); e != nil || again != player {
		return s, fmt.Errorf("Игрок изменился")
	}
	return s, nil
}

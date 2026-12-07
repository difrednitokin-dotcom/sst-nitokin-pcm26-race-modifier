package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
)

const patchOffset = 14
const stock = byte(6)

type profile struct {
	name                                        string
	hashes                                      [2]string
	guardRVA, helperRVA, registrationRVA        uintptr
	guard, helper, registration                 []byte
	rootRVA, cyclistVT, teamVT, quickVT, roadVT uintptr
}

func decode(s string) []byte {
	b, e := hex.DecodeString(s)
	if e != nil {
		panic(e)
	}
	return b
}

var profiles = []*profile{
	{"Patch 6/7", [2]string{"f6d0de8ef2d13e731143e020571dd191107b485c7f58a62f7e77ffc9813f09d0", "9319160884dd5874359156645b2637555e5f16026280403904c9c82c7e7da637"}, 0x11bba0, 0x4f0758, 0x10370d,
		decode("389acc020000ba020000007405ba06000000498bc8e8264b3d0085c00f45de"), decode("33c0660f6ec60f5bc0f30f59c10f2ff80f287c24200f96c0"), decode("4c8d0dbc830100488bd74c8d05c242a300e83d1a5700"), 0xd5c788, 0xb55d18, 0xb551c8, 0xb55ed0, 0xb7a288},
	{"Patch 8", [2]string{"da0188c3eaeb6d7321b80de380fd2bf518ee185dbf0eef1840eb1efbe0a5370f", "46514683b13e1b416e0581428b3fae536b5acfde256e10ed4464a9d29ab4037c"}, 0x118e60, 0x56b0ea, 0x1009bd,
		decode("389acc020000ba020000007405ba06000000498bc8e80622450085c00f45de"), decode("33c0660f6ec60f5bc0f30f59c10f2ff00f287424200f96c048"), decode("4c8d0dcc830100488bd74c8d051286ac00e84db45f00"), 0xdf3700, 0xbe74b8, 0xbe6a40, 0xbe7670, 0xc0ba20},
}

func profileForHash(s string) *profile {
	for _, p := range profiles {
		for _, h := range p.hashes {
			if h == s {
				return p
			}
		}
	}
	return nil
}

const maxValue = byte(24)

func allowedValue(n byte) bool { return n >= stock && n <= maxValue }
func (p *profile) guardMatches(b []byte, expected byte) bool {
	return p.guardMatchesMixed(b, expected, alternate(expected))
}

type memory interface {
	read(uintptr, int) ([]byte, error)
	writeCode(uintptr, byte) error
}

func (p *profile) verify(m memory, base uintptr, expected byte) error {
	return p.verifyMixed(m, base, expected, alternate(expected))
}
func (p *profile) verifyMixed(m memory, base uintptr, expected, a byte) error {
	b, e := m.read(base+p.guardRVA, len(p.guard))
	if e != nil {
		return e
	}
	if !p.guardMatchesMixed(b, expected, a) {
		return fmt.Errorf("Байты проверки не совпадают. Запись запрещена")
	}
	for _, v := range []struct {
		r uintptr
		b []byte
	}{{p.helperRVA, p.helper}, {p.registrationRVA, p.registration}} {
		b, e = m.read(base+v.r, len(v.b))
		if e != nil {
			return e
		}
		if !bytes.Equal(b, v.b) {
			return fmt.Errorf("Сигнатура %X не совпадает", v.r)
		}
	}
	return nil
}
func (p *profile) change(m memory, base uintptr, from, to byte) error {
	if !allowedValue(to) {
		return fmt.Errorf("Недопустимый множитель")
	}
	if e := p.verify(m, base, from); e != nil {
		return e
	}
	if from == to {
		return nil
	}
	if alternate(from) != alternate(to) {
		if e := m.writeCode(base+p.guardRVA+altUIOffset, alternate(to)); e != nil {
			return e
		}
	}
	if e := m.writeCode(base+p.guardRVA+patchOffset, to); e != nil {
		return e
	}
	return p.verify(m, base, to)
}
func isGameCandidate(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, "pcm") && strings.HasSuffix(name, ".exe")
}

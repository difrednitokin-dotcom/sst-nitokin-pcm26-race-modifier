package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

func TestLoaderPayload(t *testing.T) {
	p := make([]byte, 2048)
	copy(p, "MZ")
	h := sha256.Sum256(p)
	f := make([]byte, 56)
	copy(f, h[:])
	binary.LittleEndian.PutUint64(f[32:], uint64(len(p)))
	copy(f[40:], loaderMagic)
	b := append(append([]byte("EXE"), p...), f...)
	got, e := readLoader(bytes.NewReader(b), int64(len(b)))
	if e != nil || !bytes.Equal(got, p) {
		t.Fatal(e)
	}
	b[10] ^= 1
	if _, e = readLoader(bytes.NewReader(b), int64(len(b))); e == nil {
		t.Fatal("corrupt payload accepted")
	}
	if _, e = readLoader(bytes.NewReader([]byte("MZ")), 2); e == nil {
		t.Fatal("missing payload accepted")
	}
}

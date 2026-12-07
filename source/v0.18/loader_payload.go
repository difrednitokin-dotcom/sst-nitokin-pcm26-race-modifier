package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"io"
)

const loaderMagic = "PCM26WV2LOADER01"
const loaderFooterSize = 56

// The Microsoft DLL is appended by the packaging script. The hash detects
// accidental corruption; publisher authenticity is checked when packaging.
func readLoader(r io.ReaderAt, size int64) ([]byte, error) {
	if size < loaderFooterSize {
		return nil, errors.New("missing loader")
	}
	footer := make([]byte, loaderFooterSize)
	if _, e := r.ReadAt(footer, size-loaderFooterSize); e != nil {
		return nil, e
	}
	if string(footer[40:]) != loaderMagic {
		return nil, errors.New("missing loader footer")
	}
	n := binary.LittleEndian.Uint64(footer[32:40])
	if n < 1024 || n > 8<<20 || n > uint64(size-loaderFooterSize) {
		return nil, errors.New("invalid loader size")
	}
	b := make([]byte, int(n))
	if _, e := r.ReadAt(b, size-loaderFooterSize-int64(n)); e != nil {
		return nil, e
	}
	h := sha256.Sum256(b)
	if !bytes.Equal(h[:], footer[:32]) || string(b[:2]) != "MZ" {
		return nil, errors.New("invalid loader checksum or PE")
	}
	return b, nil
}

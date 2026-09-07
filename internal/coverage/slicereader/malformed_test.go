// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package slicereader

import (
	"bytes"
	"encoding/binary"
	"io"
	"strings"
	"testing"
)

// TestBinaryReadOnTruncatedInput is a regression test for a hang, not a
// panic. Read previously returned (0, nil) at end of input, so the
// io.ReadFull loop inside binary.Read spun forever on a truncated
// buffer. A malformed coverage file could wedge a reader process with
// no error and no way to recover.
func TestBinaryReadOnTruncatedInput(t *testing.T) {
	r := NewReader([]byte{1, 2}, false)
	var v uint64
	err := binary.Read(r, binary.LittleEndian, &v)
	if err == nil {
		t.Fatal("binary.Read accepted a truncated buffer")
	}
	if err != io.ErrUnexpectedEOF {
		t.Fatalf("got %v, want %v", err, io.ErrUnexpectedEOF)
	}
}

func TestReadAtEndReturnsEOF(t *testing.T) {
	r := NewReader([]byte{1}, false)
	b := make([]byte, 1)
	if n, err := r.Read(b); n != 1 || err != nil {
		t.Fatalf("first read: n=%d err=%v", n, err)
	}
	if n, err := r.Read(b); n != 0 || err != io.EOF {
		t.Fatalf("read at end: n=%d err=%v, want 0, EOF", n, err)
	}
}

// TestOutOfRangeReadsReportErrors checks that every accessor which
// previously indexed the backing slice directly now reports an error
// instead of panicking.
func TestOutOfRangeReadsReportErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		read func(*Reader)
	}{
		{"uint8", func(r *Reader) { r.ReadUint8() }},
		{"uint32", func(r *Reader) { r.ReadUint32() }},
		{"uint64", func(r *Reader) { r.ReadUint64() }},
		{"uleb128", func(r *Reader) { r.ReadULEB128() }},
		{"string", func(r *Reader) { r.ReadString(64) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewReader(nil, false)
			tc.read(r)
			if r.Err() == nil {
				t.Fatal("read past end of empty buffer reported no error")
			}
		})
	}
}

// TestTruncatedULEB128 covers the specific byte sequence that panicked
// via the meta-data string table: a continuation bit with no successor.
func TestTruncatedULEB128(t *testing.T) {
	r := NewReader([]byte{0x80}, false)
	if v := r.ReadULEB128(); v != 0 {
		t.Fatalf("got %d, want 0 on failure", v)
	}
	if r.Err() == nil {
		t.Fatal("truncated uleb128 reported no error")
	}
}

// TestUnterminatedULEB128 ensures a run of continuation bytes cannot
// shift indefinitely; the encoding of a uint64 is at most 10 bytes.
func TestUnterminatedULEB128(t *testing.T) {
	b := make([]byte, 64)
	for i := range b {
		b[i] = 0x80
	}
	r := NewReader(b, false)
	r.ReadULEB128()
	if r.Err() == nil {
		t.Fatal("unterminated uleb128 reported no error")
	}
	if !strings.Contains(r.Err().Error(), "uleb128") {
		t.Fatalf("unexpected error %v", r.Err())
	}
}

// TestErrorIsSticky documents the contract callers rely on: once a read
// fails, later reads neither advance nor mask the original failure.
func TestErrorIsSticky(t *testing.T) {
	r := NewReader([]byte{1, 2, 3, 4}, false)
	r.ReadString(1 << 20)
	first := r.Err()
	if first == nil {
		t.Fatal("oversized read reported no error")
	}
	off := r.Offset()
	if v := r.ReadUint8(); v != 0 {
		t.Fatalf("read after failure returned %d, want 0", v)
	}
	if r.Offset() != off {
		t.Fatalf("read after failure advanced offset from %d to %d", off, r.Offset())
	}
	if r.Err() != first {
		t.Fatalf("error changed from %v to %v", first, r.Err())
	}
}

func TestNegativeStringLength(t *testing.T) {
	r := NewReader([]byte{1, 2, 3, 4}, false)
	if s := r.ReadString(-1); s != "" {
		t.Fatalf("got %q, want empty", s)
	}
	if r.Err() == nil {
		t.Fatal("negative length reported no error")
	}
}

// TestULEB128Overflow covers values that consume the full ten bytes but
// do not fit in a uint64. The tenth byte supplies bits 63 and up, so
// anything above 1 there overflows; masking it away instead would let a
// hostile length decode as a small, plausible number.
func TestULEB128Overflow(t *testing.T) {
	nine := bytes.Repeat([]byte{0x80}, 9)
	for _, tc := range []struct {
		name string
		last byte
		want bool
	}{
		{"fits", 0x01, true},
		{"overflows by one", 0x02, false},
		{"overflows", 0x7f, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := NewReader(append(append([]byte{}, nine...), tc.last), false)
			got := r.ReadULEB128()
			if tc.want {
				if err := r.Err(); err != nil {
					t.Fatalf("ReadULEB128 = %d, %v; want no error", got, err)
				}
				return
			}
			if r.Err() == nil {
				t.Fatalf("ReadULEB128 = %d with no error; want overflow error", got)
			}
		})
	}
}

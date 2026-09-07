// Copyright 2021 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package stringtab

import (
	"bytes"
	"testing"

	"github.com/tmc/covutil/internal/coverage/slicereader"
	"github.com/tmc/covutil/internal/coverage/uleb128"
)

func encode(vals ...uint) []byte {
	var b []byte
	for _, v := range vals {
		b = uleb128.AppendUleb128(b, v)
	}
	return b
}

func read(t *testing.T, b []byte) (*Reader, error) {
	t.Helper()
	r := NewReader(slicereader.NewReader(b, false))
	return r, r.Read()
}

func TestReadValidTable(t *testing.T) {
	var buf bytes.Buffer
	var w Writer
	w.InitWriter()
	w.Lookup("alpha")
	w.Lookup("beta")
	if err := w.Write(&buf); err != nil {
		t.Fatal(err)
	}
	r, err := read(t, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if r.Entries() != 2 || r.Get(0) != "alpha" || r.Get(1) != "beta" {
		t.Fatalf("entries=%d [%q %q]", r.Entries(), r.Get(0), r.Get(1))
	}
}

// TestMalformedTables is the regression corpus for the panic reported
// against covutil.LoadMetaFile. Each input must produce an error.
func TestMalformedTables(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"truncated count", []byte{0x80}},
		{"count with no entries", encode(1)},
		{"truncated entry length", append(encode(1), 0x80)},
		{"length exceeds remaining", append(encode(1), encode(64)...)},
		{"second entry truncated", append(append(encode(2), encode(1)...), 'a')},
		{"huge entry count", encode(1 << 40)},
		{"huge string length", append(encode(1), encode(1<<40)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := read(t, tc.data); err == nil {
				t.Fatal("malformed string table accepted")
			}
		})
	}
}

// TestHugeEntryCountDoesNotAllocate guards the allocation bound: the
// declared entry count must be rejected against the bytes available
// rather than used as a make() capacity.
func TestHugeEntryCountDoesNotAllocate(t *testing.T) {
	_, err := read(t, encode(1<<40))
	if err == nil {
		t.Fatal("accepted a table declaring 2^40 entries")
	}
}

func TestGetOutOfRangeIsEmpty(t *testing.T) {
	var buf bytes.Buffer
	var w Writer
	w.InitWriter()
	w.Lookup("only")
	if err := w.Write(&buf); err != nil {
		t.Fatal(err)
	}
	r, err := read(t, buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Get(99); got != "" {
		t.Fatalf("Get(99) = %q, want empty", got)
	}
}

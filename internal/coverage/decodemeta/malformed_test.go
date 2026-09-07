package decodemeta

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"

	"github.com/tmc/covutil/internal/coverage"
)

// Package meta-data payloads come from files on disk, so the decoder
// must reject malformed input rather than panic or allocate from
// attacker-controlled lengths.

// payload assembles a package meta-data blob: header, a func offsets
// table of numFuncs zero entries, then the given string table bytes
// and trailing function bodies.
func payload(hdr coverage.MetaSymbolHeader, offsets []uint32, rest []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, hdr)
	for _, off := range offsets {
		binary.Write(&buf, binary.LittleEndian, off)
	}
	buf.Write(rest)
	b := buf.Bytes()
	if hdr.Length == 0 {
		binary.LittleEndian.PutUint32(b, uint32(len(b)))
	}
	return b
}

// uleb encodes vals as a concatenation of uleb128 numbers.
func uleb(vals ...uint64) []byte {
	var b []byte
	for _, v := range vals {
		for {
			c := byte(v & 0x7f)
			v >>= 7
			if v != 0 {
				c |= 0x80
			}
			b = append(b, c)
			if v == 0 {
				break
			}
		}
	}
	return b
}

// strtab encodes a string table: entry count then length-prefixed strings.
func strtab(strs ...string) []byte {
	b := uleb(uint64(len(strs)))
	for _, s := range strs {
		b = append(b, uleb(uint64(len(s)))...)
		b = append(b, s...)
	}
	return b
}

func TestNewDecoderRejectsMalformed(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"truncated header", make([]byte, coverage.CovMetaHeaderSize-1)},
		{"no string table", payload(coverage.MetaSymbolHeader{}, nil, nil)},
		{"truncated varint", payload(coverage.MetaSymbolHeader{}, nil, []byte{0x80})},
		{"huge entry count", payload(coverage.MetaSymbolHeader{}, nil, uleb(1<<40))},
		{"entry overruns", payload(coverage.MetaSymbolHeader{}, nil, uleb(1, 1<<20))},
		{"offset table overruns", payload(coverage.MetaSymbolHeader{NumFuncs: 1 << 20}, nil, strtab("p"))},
		// Header string indices must be validated against the table.
		{"pkgpath index out of range", payload(coverage.MetaSymbolHeader{PkgPath: 9}, nil, strtab("p"))},
		{"pkgname index out of range", payload(coverage.MetaSymbolHeader{PkgName: 9}, nil, strtab("p"))},
		{"modpath index out of range", payload(coverage.MetaSymbolHeader{ModulePath: 9}, nil, strtab("p"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, err := NewCoverageMetaDataDecoder(tc.data, true)
			if err == nil {
				t.Fatalf("malformed payload accepted: pkg %q", d.PackagePath())
			}
		})
	}
}

// TestReadFuncRejectsMalformed drives the function-body path, which is
// reached only after a well-formed header and string table.
func TestReadFuncRejectsMalformed(t *testing.T) {
	const off = coverage.CovMetaHeaderSize + 4
	table := strtab("pkg", "fn", "file.go")
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"truncated preamble", uleb(1)},
		{"func name index out of range", uleb(1, 99, 2)},
		{"file index out of range", uleb(1, 1, 99)},
		// A unit count far larger than the remaining bytes must not
		// drive a make() of that size.
		{"huge unit count", uleb(1<<40, 1, 2)},
		{"units truncated", append(uleb(4, 1, 2), bytes.Repeat([]byte{1}, 8)...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hdr := coverage.MetaSymbolHeader{NumFuncs: 1, PkgPath: 0, PkgName: 0, ModulePath: 0}
			rest := append(append([]byte{}, table...), tc.body...)
			data := payload(hdr, []uint32{uint32(off + len(table))}, rest)
			d, err := NewCoverageMetaDataDecoder(data, true)
			if err != nil {
				t.Fatalf("payload rejected before ReadFunc: %v", err)
			}
			var fd coverage.FuncDesc
			if err := d.ReadFunc(0, &fd); err == nil {
				t.Fatalf("malformed function accepted: %+v", fd)
			}
		})
	}
}

// TestReadFuncAcceptsWellFormed is the positive control for the two
// tests above: it proves the payload builder produces blobs the
// decoder accepts, so their failures are caused by the corruption
// under test and not by a malformed harness.
func TestReadFuncAcceptsWellFormed(t *testing.T) {
	const off = coverage.CovMetaHeaderSize + 4
	table := strtab("pkg", "fn", "file.go")
	body := append(uleb(1, 1, 2), uleb(3, 4, 5, 6, 1, 0)...) // one unit, then the literal flag
	data := payload(coverage.MetaSymbolHeader{NumFuncs: 1, NumFiles: 1}, []uint32{uint32(off + len(table))}, append(append([]byte{}, table...), body...))
	d, err := NewCoverageMetaDataDecoder(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.PackagePath(); got != "pkg" {
		t.Fatalf("PackagePath = %q, want \"pkg\"", got)
	}
	var fd coverage.FuncDesc
	if err := d.ReadFunc(0, &fd); err != nil {
		t.Fatal(err)
	}
	if fd.Funcname != "fn" || fd.Srcfile != "file.go" || len(fd.Units) != 1 {
		t.Fatalf("ReadFunc = %+v", fd)
	}
}

// TestDeclaredLengthBoundsReader covers hdr.Length. A length shorter
// than the payload must bound every later read: trailing bytes belong to
// no package and must not satisfy a bounds check.
func TestDeclaredLengthBoundsReader(t *testing.T) {
	table := strtab("pkg", "fn", "file.go")
	data := payload(coverage.MetaSymbolHeader{}, nil, table)
	full := len(data)
	for _, tc := range []struct {
		name   string
		length uint32
	}{
		{"zero", 0},
		{"header only", coverage.CovMetaHeaderSize},
		{"truncates table", uint32(full - 2)},
		{"beyond payload", uint32(full + 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			corrupt := append([]byte{}, data...)
			binary.LittleEndian.PutUint32(corrupt, tc.length)
			if d, err := NewCoverageMetaDataDecoder(corrupt, true); err == nil {
				t.Fatalf("declared length %d accepted for a %d-byte payload: pkg %q", tc.length, full, d.PackagePath())
			}
		})
	}
}

// TestReadFuncUnitFieldRange covers the five CoverableUnit fields, which
// are uint32 in the struct but uleb128 on the wire. Narrowing without a
// check would turn an encoded 1<<32 into a valid-looking 0.
func TestReadFuncUnitFieldRange(t *testing.T) {
	const off = coverage.CovMetaHeaderSize + 4
	table := strtab("pkg", "fn", "file.go")
	readFunc := func(t *testing.T, body []byte) error {
		t.Helper()
		rest := append(append([]byte{}, table...), body...)
		data := payload(coverage.MetaSymbolHeader{NumFuncs: 1, NumFiles: 1}, []uint32{uint32(off + len(table))}, rest)
		d, err := NewCoverageMetaDataDecoder(data, true)
		if err != nil {
			t.Fatalf("payload rejected before ReadFunc: %v", err)
		}
		var fd coverage.FuncDesc
		return d.ReadFunc(0, &fd)
	}

	unit := func(field int, v uint64) []byte {
		vals := []uint64{3, 4, 5, 6, 1}
		vals[field] = v
		return append(uleb(1, 1, 2), append(uleb(vals...), uleb(0)...)...)
	}
	for i, name := range []string{"StLine", "StCol", "EnLine", "EnCol", "NxStmts"} {
		t.Run(name+" overflows", func(t *testing.T) {
			if err := readFunc(t, unit(i, 1<<32)); err == nil {
				t.Fatal("out-of-range unit field accepted")
			}
		})
		t.Run(name+" at MaxUint32", func(t *testing.T) {
			// The check is range validation, not a size restriction:
			// the largest representable value must still decode.
			if err := readFunc(t, unit(i, math.MaxUint32)); err != nil {
				t.Fatalf("MaxUint32 rejected: %v", err)
			}
		})
	}

	t.Run("malformed literal flag", func(t *testing.T) {
		body := append(uleb(1, 1, 2), uleb(3, 4, 5, 6, 1, 2)...)
		if err := readFunc(t, body); err == nil {
			t.Fatal("literal flag 2 accepted")
		}
	})
	t.Run("huge unit count", func(t *testing.T) {
		if err := readFunc(t, uleb(1<<33, 1, 2)); err == nil {
			t.Fatal("unit count larger than uint32 accepted")
		}
	})
}

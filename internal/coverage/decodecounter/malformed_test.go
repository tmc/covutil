package decodecounter

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"github.com/tmc/covutil/internal/coverage"
)

// Counter data files are written by other processes into shared
// directories, so the reader must reject corrupt segment headers rather
// than panic or allocate from an attacker-controlled length.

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

func strtab(strs ...string) []byte {
	b := uleb(uint64(len(strs)))
	for _, s := range strs {
		b = append(b, uleb(uint64(len(s)))...)
		b = append(b, s...)
	}
	return b
}

// counterFile assembles a counter data file with one segment whose
// preamble is described by shdr and whose string table and args
// sections are given verbatim.
func counterFile(shdr coverage.CounterSegmentHeader, stab, args, tail []byte) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, coverage.CounterFileHeader{
		Magic:   coverage.CovCounterMagic,
		Version: coverage.CounterFileVersion,
		CFlavor: coverage.CtrRaw,
	})
	writeSegment(&buf, shdr, stab, args, tail)
	binary.Write(&buf, binary.LittleEndian, coverage.CounterFileFooter{
		Magic:       coverage.CovCounterMagic,
		NumSegments: 1,
	})
	return buf.Bytes()
}

// writeSegment appends a segment preamble, its padding and its counter
// payloads to buf.
func writeSegment(buf *bytes.Buffer, shdr coverage.CounterSegmentHeader, stab, args, payloads []byte) {
	binary.Write(buf, binary.LittleEndian, shdr)
	buf.Write(stab)
	buf.Write(args)
	for buf.Len()%4 != 0 {
		buf.WriteByte(0)
	}
	buf.Write(payloads)
}

// funcPayload encodes one CtrRaw function payload: counter count,
// package index, function index, then the counters themselves.
func funcPayload(pkgIdx, funcIdx uint32, counters ...uint32) []byte {
	var buf bytes.Buffer
	for _, v := range append([]uint32{uint32(len(counters)), pkgIdx, funcIdx}, counters...) {
		binary.Write(&buf, binary.LittleEndian, v)
	}
	return buf.Bytes()
}

// segmentFile assembles a counter data file holding one segment per
// entry in payloads. Each segment is followed by a footer, which is what
// BeginNextSegment seeks past when it advances.
func segmentFile(payloads ...[]byte) []byte {
	stab := strtab("argc", "0")
	args := append(uleb(1), uleb(0, 1)...)
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, coverage.CounterFileHeader{
		Magic:   coverage.CovCounterMagic,
		Version: coverage.CounterFileVersion,
		CFlavor: coverage.CtrRaw,
	})
	for _, p := range payloads {
		writeSegment(&buf, coverage.CounterSegmentHeader{
			FcnEntries: 1,
			StrTabLen:  uint32(len(stab)),
			ArgsLen:    uint32(len(args)),
		}, stab, args, p)
		binary.Write(&buf, binary.LittleEndian, coverage.CounterFileFooter{
			Magic:       coverage.CovCounterMagic,
			NumSegments: uint32(len(payloads)),
		})
	}
	return buf.Bytes()
}

// TestSegmentIteration pins the iteration contract: the constructor
// leaves the reader on segment 0, and BeginNextSegment advances to the
// segments after it. Counting segment 0 in the constructor is what stops
// a single-segment file from reporting EOF on the first advance.
func TestSegmentIteration(t *testing.T) {
	for _, nsegs := range []int{1, 2, 3} {
		t.Run(fmt.Sprintf("%d segments", nsegs), func(t *testing.T) {
			var payloads [][]byte
			for i := 0; i < nsegs; i++ {
				payloads = append(payloads, funcPayload(0, uint32(i), uint32(i)+1))
			}
			cdr, err := NewCounterDataReader("segments.covcounters", bytes.NewReader(segmentFile(payloads...)))
			if err != nil {
				t.Fatal(err)
			}
			if got := cdr.NumSegments(); int(got) != nsegs {
				t.Fatalf("NumSegments = %d, want %d", got, nsegs)
			}
			var got []uint32
			for seg := 0; ; seg++ {
				if seg > 0 {
					ok, err := cdr.BeginNextSegment()
					if err != nil {
						t.Fatalf("segment %d: %v", seg, err)
					}
					if !ok {
						break
					}
				}
				for {
					var p FuncPayload
					ok, err := cdr.NextFunc(&p)
					if err != nil {
						t.Fatalf("segment %d: %v", seg, err)
					}
					if !ok {
						break
					}
					got = append(got, p.Counters...)
				}
			}
			if len(got) != nsegs {
				t.Fatalf("read counters %v from %d segments", got, nsegs)
			}
			for i, v := range got {
				if v != uint32(i)+1 {
					t.Fatalf("counters = %v, want 1..%d", got, nsegs)
				}
			}
		})
	}
}

func TestNewCounterDataReaderRejectsMalformed(t *testing.T) {
	goodArgs := append(uleb(2), append(uleb(0, 1), uleb(1, 1)...)...)
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"header only", counterFile(coverage.CounterSegmentHeader{}, nil, nil, nil)[:8]},
		// A string table length far beyond the file must not drive a
		// make() of that size.
		{"huge strtab len", counterFile(coverage.CounterSegmentHeader{StrTabLen: 1 << 30}, nil, nil, nil)},
		{"huge args len", counterFile(coverage.CounterSegmentHeader{ArgsLen: 1 << 30}, strtab("a"), nil, nil)},
		{"strtab truncated varint", counterFile(coverage.CounterSegmentHeader{StrTabLen: 1}, []byte{0x80}, nil, nil)},
		{"strtab entry overruns", counterFile(coverage.CounterSegmentHeader{StrTabLen: 2}, []byte{0x01, 0x40}, nil, nil)},
		{"args count overruns", counterFile(coverage.CounterSegmentHeader{StrTabLen: uint32(len(strtab("a"))), ArgsLen: 1}, strtab("a"), []byte{0x40}, nil)},
		{"args index out of range", counterFile(coverage.CounterSegmentHeader{StrTabLen: uint32(len(strtab("a"))), ArgsLen: uint32(len(goodArgs))}, strtab("a"), goodArgs, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cdr, err := NewCounterDataReader("malformed.covcounters", bytes.NewReader(tc.data))
			if err == nil {
				t.Fatalf("malformed counter data accepted: args %v", cdr.OsArgs())
			}
		})
	}
}

// TestNewCounterDataReaderAcceptsWellFormed is the positive control for
// the harness above.
func TestNewCounterDataReaderAcceptsWellFormed(t *testing.T) {
	stab := strtab("argc", "0", "/bin/true", "darwin", "arm64")
	// args: one entry, "argc" -> "0".
	args := append(uleb(1), uleb(0, 1)...)
	data := counterFile(coverage.CounterSegmentHeader{
		StrTabLen: uint32(len(stab)),
		ArgsLen:   uint32(len(args)),
	}, stab, args, nil)
	if _, err := NewCounterDataReader("good.covcounters", bytes.NewReader(data)); err != nil {
		t.Fatal(err)
	}
}

// TestRejectsUnknownFlavor pins that an unknown counter flavor is
// rejected by the constructor. NextFunc panics on one, so it must never
// see it.
func TestRejectsUnknownFlavor(t *testing.T) {
	data := segmentFile(funcPayload(0, 0, 1))
	// Patch the flavor byte in the file header.
	var hdr coverage.CounterFileHeader
	binary.Read(bytes.NewReader(data), binary.LittleEndian, &hdr)
	hdr.CFlavor = 99
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, hdr)
	buf.Write(data[binary.Size(hdr):])
	if _, err := NewCounterDataReader("flavor.covcounters", bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatal("unknown counter flavor accepted")
	}
}

// TestHugeFunctionCountDoesNotAllocate covers a segment header whose
// FcnEntries exceeds what the rest of the file could possibly hold.
// NumFunctionsInSegment is public and callers size slices from it.
func TestHugeFunctionCountDoesNotAllocate(t *testing.T) {
	stab := strtab("argc", "0")
	args := append(uleb(1), uleb(0, 1)...)
	for _, n := range []uint64{1 << 40, 1 << 20, 1 << 62} {
		data := counterFile(coverage.CounterSegmentHeader{
			FcnEntries: n,
			StrTabLen:  uint32(len(stab)),
			ArgsLen:    uint32(len(args)),
		}, stab, args, nil)
		if cdr, err := NewCounterDataReader("huge.covcounters", bytes.NewReader(data)); err == nil {
			t.Fatalf("FcnEntries %d accepted in a %d-byte file (NumFunctionsInSegment=%d)", n, len(data), cdr.NumFunctionsInSegment())
		}
	}
}

// TestHugeSegmentCountDoesNotAllocate covers a footer whose NumSegments
// exceeds what the file could hold. Callers preallocate one entry per
// segment from the public NumSegments accessor.
func TestHugeSegmentCountDoesNotAllocate(t *testing.T) {
	data := segmentFile(funcPayload(0, 0, 1))
	var ftr coverage.CounterFileFooter
	ftrSize := binary.Size(ftr)
	for _, n := range []uint32{1 << 30, 1 << 20, 1<<32 - 1} {
		corrupt := append([]byte{}, data...)
		ftr = coverage.CounterFileFooter{Magic: coverage.CovCounterMagic, NumSegments: n}
		var buf bytes.Buffer
		binary.Write(&buf, binary.LittleEndian, ftr)
		copy(corrupt[len(corrupt)-ftrSize:], buf.Bytes())
		if cdr, err := NewCounterDataReader("segments.covcounters", bytes.NewReader(corrupt)); err == nil {
			t.Fatalf("NumSegments %d accepted in a %d-byte file (NumSegments=%d)", n, len(corrupt), cdr.NumSegments())
		}
	}
}

// TestArgsAccessorPreservesCustomArgs pins that Args exposes every
// annotation the writer recorded, not just the ones with dedicated
// accessors, and that the returned map is a copy.
func TestArgsAccessorPreservesCustomArgs(t *testing.T) {
	stab := strtab("argc", "0", "GOOS", "darwin", "custom", "value")
	args := append(uleb(3), append(append(uleb(0, 1), uleb(2, 3)...), uleb(4, 5)...)...)
	data := counterFile(coverage.CounterSegmentHeader{
		StrTabLen: uint32(len(stab)),
		ArgsLen:   uint32(len(args)),
	}, stab, args, nil)
	cdr, err := NewCounterDataReader("args.covcounters", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	got := cdr.Args()
	for k, want := range map[string]string{"argc": "0", "GOOS": "darwin", "custom": "value"} {
		if got[k] != want {
			t.Errorf("Args()[%q] = %q, want %q", k, got[k], want)
		}
	}
	got["custom"] = "mutated"
	if cdr.Args()["custom"] != "value" {
		t.Error("Args returned the reader's own map")
	}
}

// TestMetaHashAccessor pins that the pairing hash survives the header.
func TestMetaHashAccessor(t *testing.T) {
	data := segmentFile(funcPayload(0, 0, 1))
	want := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	var hdr coverage.CounterFileHeader
	binary.Read(bytes.NewReader(data), binary.LittleEndian, &hdr)
	hdr.MetaHash = want
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, hdr)
	buf.Write(data[binary.Size(hdr):])
	cdr, err := NewCounterDataReader("hash.covcounters", bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if got := cdr.MetaHash(); got != want {
		t.Fatalf("MetaHash = %x, want %x", got, want)
	}
}

package covutil

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/covutil/internal/coverage/decodemeta"
	"github.com/tmc/covutil/internal/coverage/encodecounter"
	"github.com/tmc/covutil/internal/coverage/encodemeta"
	"github.com/tmc/covutil/internal/coverage/slicewriter"

	icoverage "github.com/tmc/covutil/internal/coverage"
)

// Coverage data is routinely read from shared build, CI and artifact
// directories, so the loaders treat their input as untrusted. These
// tests assert that malformed input produces an error rather than a
// panic, a hang, or an unbounded allocation.

// metaHeaderSize is the on-disk size of the meta-file header.
var metaHeaderSize = func() uint64 {
	var hdr icoverage.MetaFileHeader
	return uint64(binary.Size(hdr))
}()

// metaFile builds a meta-data file whose header is self-consistent, so
// that decoding proceeds past the header checks and into the payload
// described by strtab.
func metaFile(t testing.TB, entries uint64, strtab []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	hdr := icoverage.MetaFileHeader{
		Magic:        icoverage.CovMetaMagic,
		Version:      icoverage.MetaFileVersion,
		TotalLength:  metaHeaderSize + 16*entries + uint64(len(strtab)),
		Entries:      entries,
		StrTabOffset: uint32(metaHeaderSize + 16*entries),
		StrTabLength: uint32(len(strtab)),
	}
	if err := binary.Write(&buf, binary.LittleEndian, hdr); err != nil {
		t.Fatal(err)
	}
	// Package offsets then package lengths, both zero and both in range.
	for i := uint64(0); i < 2*entries; i++ {
		if err := binary.Write(&buf, binary.LittleEndian, uint64(0)); err != nil {
			t.Fatal(err)
		}
	}
	buf.Write(strtab)
	return buf.Bytes()
}

// TestLoadMetaFileMalformed is the regression corpus for the reported
// string-table panic and its neighbours. Every case must return an
// error; none may panic or hang.
func TestLoadMetaFileMalformed(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"magic only", []byte{0, 'c', 'v', 'm'}},
		{"truncated header", make([]byte, 12)},
		{"bad magic", metaFile(t, 0, nil)[:4]},
		// The original panic: a string table whose entry count is
		// followed by a uleb128 with the continuation bit set and no
		// successor byte.
		{"truncated strtab varint", metaFile(t, 1, []byte{0x80})},
		{"strtab count without entries", metaFile(t, 1, []byte{0x01})},
		{"strtab length overruns", metaFile(t, 1, []byte{0x01, 0x40})},
		{"strtab declares huge count", metaFile(t, 1, []byte{0xff, 0xff, 0xff, 0xff, 0x0f})},
		{"empty strtab", metaFile(t, 1, nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mf, err := LoadMetaFile(bytes.NewReader(tc.data), "malformed.covmeta")
			if err == nil {
				t.Fatalf("malformed meta-data accepted: %+v", mf)
			}
		})
	}
}

func TestLoadCounterFileMalformed(t *testing.T) {
	var hdr icoverage.CounterFileHeader
	hdrSize := binary.Size(hdr)
	valid := new(bytes.Buffer)
	hdr.Magic = icoverage.CovCounterMagic
	hdr.Version = icoverage.CounterFileVersion
	if err := binary.Write(valid, binary.LittleEndian, hdr); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"truncated header", make([]byte, hdrSize/2)},
		{"header without footer", valid.Bytes()},
		{"bad magic", make([]byte, hdrSize+64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cf, err := LoadCounterFile(bytes.NewReader(tc.data), "malformed.covcounters")
			if err == nil {
				t.Fatalf("malformed counter data accepted: %+v", cf)
			}
		})
	}
}

// TestLoadCoverageSetSurvivesCorruptPod checks the directory-scanning
// entry point, which is what tools actually call on a shared GOCOVERDIR.
func TestLoadCoverageSetSurvivesCorruptPod(t *testing.T) {
	dir := t.TempDir()
	name := "covmeta.00112233445566778899aabbccddeeff"
	if err := os.WriteFile(filepath.Join(dir, name), metaFile(t, 1, []byte{0x80}), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "covcounters.00112233445566778899aabbccddeeff.1.1"), []byte("junk"), 0644); err != nil {
		t.Fatal(err)
	}
	// A corrupt pod must be reported. Returning an empty set with a nil
	// error would present missing coverage as zero coverage.
	if _, err := LoadCoverageSet(os.DirFS(dir)); err == nil {
		t.Fatal("corrupt pod loaded without error")
	}
}

// validPod constructs a populated seed with the binary-format writers.
// Invalid-header seeds alone never reach the payload parsers.
func validPod(t testing.TB) (meta, counters []byte) {
	t.Helper()
	builder, err := encodemeta.NewCoverageMetaDataBuilder("example.com/seed", "seed", "example.com")
	if err != nil {
		t.Fatal(err)
	}
	builder.AddFunc(icoverage.FuncDesc{Funcname: "F", Srcfile: "seed.go", Units: []icoverage.CoverableUnit{
		{StLine: 1, StCol: 1, EnLine: 2, EnCol: 2, NxStmts: 1},
		{StLine: 3, StCol: 1, EnLine: 4, EnCol: 2, NxStmts: 1},
	}})
	var blob slicewriter.WriteSeeker
	hash, err := builder.Emit(&blob)
	if err != nil {
		t.Fatal(err)
	}
	var mb, cb bytes.Buffer
	if err := encodemeta.NewCoverageMetaFileWriter("seed", &mb).Write(hash, [][]byte{blob.BytesWritten()}, icoverage.CtrModeAtomic, icoverage.CtrGranularityPerBlock); err != nil {
		t.Fatal(err)
	}
	if err := encodecounter.NewCoverageDataWriter(&cb, icoverage.CtrULeb128).Write(hash, map[string]string{"custom": "seed", "argc": "1", "argv0": "probe"}, seedCounterVisitor{}); err != nil {
		t.Fatal(err)
	}
	return mb.Bytes(), cb.Bytes()
}

type seedCounterVisitor struct{}

func (seedCounterVisitor) VisitFuncs(visit encodecounter.CounterVisitorFn) error {
	return visit(0, 0, []uint32{1, 0})
}

// TestValidPodStillLoads is the positive control for the corpora above:
// the hardened decoders must still accept data the writer produces.
func TestValidPodStillLoads(t *testing.T) {
	meta, counters := validPod(t)
	if _, err := LoadMetaFile(bytes.NewReader(meta), "valid.covmeta"); err != nil {
		t.Fatalf("valid meta-data rejected: %v", err)
	}
	if _, err := LoadCounterFile(bytes.NewReader(counters), "valid.covcounters"); err != nil {
		t.Fatalf("valid counter data rejected: %v", err)
	}
}

// TestHugeFunctionCountDoesNotAllocate covers the uint32 wraparound in
// the func offsets table: NumFuncs of 1<<30 makes 4*NumFuncs wrap to
// zero, which would aim the string table at the header and then let a
// caller allocate a billion FuncDescs.
func TestHugeFunctionCountDoesNotAllocate(t *testing.T) {
	for _, numFuncs := range []uint32{1 << 30, 1<<32 - 1, 1 << 20} {
		hdr := icoverage.MetaSymbolHeader{NumFuncs: numFuncs}
		var buf bytes.Buffer
		binary.Write(&buf, binary.LittleEndian, hdr)
		buf.Write([]byte{0x01, 0x01, 'p'}) // a small but valid string table
		b := buf.Bytes()
		binary.LittleEndian.PutUint32(b, uint32(len(b)))
		if _, err := decodemeta.NewCoverageMetaDataDecoder(b, true); err == nil {
			t.Fatalf("NumFuncs %d accepted in a %d-byte payload", numFuncs, len(b))
		}
	}
}

func FuzzLoadMetaFile(f *testing.F) {
	meta, _ := validPod(f)
	f.Add(meta)
	f.Add(metaFile(f, 1, []byte{0x80}))
	f.Add(metaFile(f, 0, nil))
	f.Add([]byte{0, 'c', 'v', 'm'})
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		mf, err := LoadMetaFile(bytes.NewReader(data), "fuzz.covmeta")
		if err != nil {
			return
		}
		if mf == nil {
			t.Fatal("nil meta-file with nil error")
		}
	})
}

func FuzzLoadCounterFile(f *testing.F) {
	_, counters := validPod(f)
	f.Add(counters)
	f.Add([]byte{})
	f.Add([]byte{0, 'c', 'v', 'c'})
	f.Fuzz(func(t *testing.T, data []byte) {
		cf, err := LoadCounterFile(bytes.NewReader(data), "fuzz.covcounters")
		if err == nil && cf == nil {
			t.Fatal("nil counter-file with nil error")
		}
	})
}

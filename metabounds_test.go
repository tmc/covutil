package covutil

import (
	"bytes"
	"encoding/binary"
	icoverage "github.com/tmc/covutil/internal/coverage"
	"testing"
)

func TestMetaHeaderBounds(t *testing.T) {
	for _, entries := range []uint64{1, 1 << 63} {
		var b bytes.Buffer
		hdr := icoverage.MetaFileHeader{Magic: icoverage.CovMetaMagic, Version: 1, TotalLength: 56, Entries: entries}
		if err := binary.Write(&b, binary.LittleEndian, hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadMetaFile(bytes.NewReader(b.Bytes()), "bad"); err == nil {
			t.Fatal("invalid header accepted")
		}
	}
}

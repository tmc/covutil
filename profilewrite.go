package covutil

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"time"

	icoverage "github.com/tmc/covutil/internal/coverage"
	"github.com/tmc/covutil/internal/coverage/encodecounter"
	"github.com/tmc/covutil/internal/coverage/encodemeta"
	"github.com/tmc/covutil/internal/coverage/slicewriter"
)

// WriteProfileToDirectory writes a profile as Go binary metadata and counters.
// The metadata hash is computed from the profile's contents. The input profile
// is not modified. Each call writes a new counter snapshot; repeated snapshots
// of the same execution should not be merged by adding their counters.
func WriteProfileToDirectory(dirPath string, p *Profile) error {
	if p == nil {
		return fmt.Errorf("cannot write nil profile")
	}
	if err := p.Meta.ValidateCounters(p.Counters); err != nil {
		return err
	}
	var blobs [][]byte
	hash := fnv.New128a()
	for _, pkg := range p.Meta.Packages {
		builder, err := encodemeta.NewCoverageMetaDataBuilder(pkg.Path, pkg.Name, pkg.ModulePath)
		if err != nil {
			return err
		}
		for _, fn := range pkg.Functions {
			desc := icoverage.FuncDesc{Funcname: fn.FuncName, Srcfile: fn.SrcFile, Lit: fn.IsLiteral}
			for _, u := range fn.Units {
				desc.Units = append(desc.Units, icoverage.CoverableUnit{StLine: u.StartLine, StCol: u.StartCol, EnLine: u.EndLine, EnCol: u.EndCol, NxStmts: u.NumStmt})
			}
			builder.AddFunc(desc)
		}
		var blob slicewriter.WriteSeeker
		sum, err := builder.Emit(&blob)
		if err != nil {
			return err
		}
		hash.Write(sum[:])
		blobs = append(blobs, blob.BytesWritten())
	}
	hash.Write([]byte(p.Meta.Mode.String()))
	hash.Write([]byte(p.Meta.Granularity.String()))
	var sum [16]byte
	copy(sum[:], hash.Sum(nil))
	metaName := fmt.Sprintf("covmeta.%x", sum)
	var meta, counters bytes.Buffer
	if err := encodemeta.NewCoverageMetaFileWriter(metaName, &meta).Write(sum, blobs, icoverage.CounterMode(p.Meta.Mode), icoverage.CounterGranularity(p.Meta.Granularity)); err != nil {
		return fmt.Errorf("encoding metadata: %w", err)
	}
	if err := encodecounter.NewCoverageDataWriter(&counters, icoverage.CtrULeb128).Write(sum, p.Args, profileCounterVisitor{p}); err != nil {
		return fmt.Errorf("encoding counters: %w", err)
	}
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return err
	}
	if err := writeCoverageFile(dirPath, metaName, meta.Bytes()); err != nil {
		return fmt.Errorf("writing metadata: %w", err)
	}
	name := fmt.Sprintf("covcounters.%x.%d.%d", sum, os.Getpid(), time.Now().UnixNano())
	return writeCoverageFile(dirPath, name, counters.Bytes())
}

// Publish complete files so concurrent readers never see a partial snapshot.
func writeCoverageFile(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".coverage-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}

type profileCounterVisitor struct{ p *Profile }

func (v profileCounterVisitor) VisitFuncs(visit encodecounter.CounterVisitorFn) error {
	for pi, pkg := range v.p.Meta.Packages {
		keys := pkg.FunctionKeys()
		for fi, key := range keys {
			counts, ok := v.p.Counters[key]
			if !ok {
				continue
			}
			if err := visit(uint32(pi), uint32(fi), counts); err != nil {
				return err
			}
		}
	}
	return nil
}

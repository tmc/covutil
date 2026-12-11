package covutil

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	icoverage "github.com/tmc/covutil/internal/coverage"
	"github.com/tmc/covutil/internal/coverage/encodecounter"
	"github.com/tmc/covutil/internal/coverage/encodemeta"
	"github.com/tmc/covutil/internal/coverage/slicewriter"
)

// makeSyntheticMeta builds a realistic MetaFile with numPkgs packages,
// funcsPerPkg functions per package, and unitsPerFunc coverable units per function.
func makeSyntheticMeta(mode CounterMode, numPkgs, funcsPerPkg, unitsPerFunc int) MetaFile {
	pkgs := make([]PackageMeta, numPkgs)
	for p := 0; p < numPkgs; p++ {
		pkgPath := fmt.Sprintf("example.com/app/pkg%02d", p)
		fns := make([]FuncDesc, funcsPerPkg)
		for f := 0; f < funcsPerPkg; f++ {
			name := fmt.Sprintf("Func%02d", f)
			isLit := false
			// Include duplicate closure names to exercise PkgFuncKey.Instance > 0.
			if f > 0 && f%10 == 0 {
				name = "Func00.func1"
				isLit = true
			}
			units := make([]CoverableUnit, unitsPerFunc)
			for u := 0; u < unitsPerFunc; u++ {
				line := uint32(10 + f*20 + u*2)
				units[u] = CoverableUnit{
					StartLine: line,
					StartCol:  1,
					EndLine:   line + 1,
					EndCol:    10,
					NumStmt:   uint32(1 + u%3),
				}
			}
			fns[f] = FuncDesc{
				PackagePath: pkgPath,
				FuncName:    name,
				SrcFile:     fmt.Sprintf("pkg%02d/file%02d.go", p, f%4),
				Units:       units,
				IsLiteral:   isLit,
			}
		}
		pkgs[p] = PackageMeta{
			Path:       pkgPath,
			Name:       fmt.Sprintf("pkg%02d", p),
			ModulePath: "example.com/app",
			Functions:  fns,
		}
	}
	return MetaFile{
		Mode:        mode,
		Granularity: GranularityBlock,
		Packages:    pkgs,
	}
}

// encodeMetaBytes encodes a MetaFile once into its binary covmeta representation
// and returns the 16-byte hash, filename, and raw bytes.
func encodeMetaBytes(t testing.TB, meta MetaFile) ([16]byte, string, []byte) {
	t.Helper()
	var blobs [][]byte
	var sum [16]byte

	// Reuse WriteProfileToDirectory's exact hash/encoding format by writing one
	// profile to a temp dir and reading back the encoded covmeta bytes.
	tmp := t.TempDir()
	p := &Profile{
		Meta:     meta,
		Counters: map[PkgFuncKey][]uint32{},
		Args:     map[string]string{"GOOS": "linux", "GOARCH": "amd64"},
	}
	if err := WriteProfileToDirectory(tmp, p); err != nil {
		t.Fatalf("WriteProfileToDirectory: %v", err)
	}
	entries, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "covmeta.") {
			data, err := os.ReadFile(filepath.Join(tmp, e.Name()))
			if err != nil {
				t.Fatalf("ReadFile meta: %v", err)
			}
			h, ok := parseHexHash(strings.TrimPrefix(e.Name(), "covmeta."))
			if !ok {
				t.Fatalf("unexpected meta filename %q", e.Name())
			}
			_ = blobs
			sum = h
			return sum, e.Name(), data
		}
	}
	t.Fatalf("no covmeta file written")
	return sum, "", nil
}

// encodeCounterBytes encodes counters for a subset of functions against metaHash.
func encodeCounterBytes(t testing.TB, metaHash [16]byte, meta MetaFile, seed int, args map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	visitor := batchSeedCounterVisitor{meta: meta, seed: seed}
	if err := encodecounter.NewCoverageDataWriter(&buf, icoverage.CtrULeb128).Write(metaHash, args, visitor); err != nil {
		t.Fatalf("encode counters: %v", err)
	}
	return buf.Bytes()
}

type batchSeedCounterVisitor struct {
	meta MetaFile
	seed int
}

func (v batchSeedCounterVisitor) VisitFuncs(visit encodecounter.CounterVisitorFn) error {
	for pi, pkg := range v.meta.Packages {
		for fi, fn := range pkg.Functions {
			// Exercise ~half the functions per seed with deterministic seed-dependent counts.
			if (pi+fi+v.seed)%2 != 0 {
				continue
			}
			counts := make([]uint32, len(fn.Units))
			for u := range counts {
				if v.meta.Mode == ModeSet {
					if (u+v.seed)%2 == 0 {
						counts[u] = 1
					}
				} else {
					counts[u] = uint32((v.seed+pi+fi+u)%7 + 1)
				}
			}
			if err := visit(uint32(pi), uint32(fi), counts); err != nil {
				return err
			}
		}
	}
	return nil
}

func writeSeedDir(t testing.TB, dir, metaName string, metaData []byte, metaHash [16]byte, meta MetaFile, seed int, numCounterFiles int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll %s: %v", dir, err)
	}
	if metaName != "" {
		if err := os.WriteFile(filepath.Join(dir, metaName), metaData, 0o644); err != nil {
			t.Fatalf("WriteFile meta: %v", err)
		}
	}
	for c := 0; c < numCounterFiles; c++ {
		args := map[string]string{
			"GOOS":   "linux",
			"GOARCH": "amd64",
			"seed":   fmt.Sprintf("%d-%d", seed, c),
		}
		cdata := encodeCounterBytes(t, metaHash, meta, seed*10+c, args)
		cname := fmt.Sprintf("covcounters.%x.%d.%d", metaHash, 1000+seed, 1700000000000000000+int64(seed*100+c))
		if err := os.WriteFile(filepath.Join(dir, cname), cdata, 0o644); err != nil {
			t.Fatalf("WriteFile counters: %v", err)
		}
	}
}

func TestBatchLoaderCorrectness(t *testing.T) {
	for _, mode := range []CounterMode{ModeCount, ModeSet} {
		t.Run(mode.String(), func(t *testing.T) {
			meta := makeSyntheticMeta(mode, 4, 12, 5)
			metaHash, metaName, metaData := encodeMetaBytes(t, meta)

			root := t.TempDir()
			const numSeeds = 8
			loader := NewBatchLoader()
			totalCounterFiles := 0

			for s := 0; s < numSeeds; s++ {
				seedDir := filepath.Join(root, fmt.Sprintf("seed-%03d", s))
				nCounters := 1
				if s%3 == 0 {
					// Exercise multi-counter-file merging within one pod directory.
					nCounters = 2
				}
				writeSeedDir(t, seedDir, metaName, metaData, metaHash, meta, s, nCounters)
				totalCounterFiles += nCounters

				got, err := loader.LoadPodDir(seedDir)
				if err != nil {
					t.Fatalf("seed %d: LoadPodDir: %v", s, err)
				}

				set, err := LoadCoverageSet(os.DirFS(seedDir))
				if err != nil {
					t.Fatalf("seed %d: LoadCoverageSet: %v", s, err)
				}
				if len(set.Pods) != 1 {
					t.Fatalf("seed %d: got %d pods, want 1", s, len(set.Pods))
				}
				want := set.Pods[0].Profile

				if !reflect.DeepEqual(got.Meta, want.Meta) {
					t.Fatalf("seed %d: Meta mismatch\ngot:  %+v\nwant: %+v", s, got.Meta, want.Meta)
				}
				if !reflect.DeepEqual(got.Counters, want.Counters) {
					t.Fatalf("seed %d: Counters mismatch (got %d funcs, want %d funcs)", s, len(got.Counters), len(want.Counters))
				}
				if !reflect.DeepEqual(got.Args, want.Args) {
					t.Fatalf("seed %d: Args mismatch\ngot:  %v\nwant: %v", s, got.Args, want.Args)
				}
			}

			stats := loader.Stats()
			if stats.MetaDecodes != 1 {
				t.Errorf("MetaDecodes = %d, want 1", stats.MetaDecodes)
			}
			if stats.MetaCacheHits != numSeeds-1 {
				t.Errorf("MetaCacheHits = %d, want %d", stats.MetaCacheHits, numSeeds-1)
			}
			if stats.CounterFiles != totalCounterFiles {
				t.Errorf("CounterFiles = %d, want %d", stats.CounterFiles, totalCounterFiles)
			}

			// Verify counter-only directory (no covmeta.* file) resolves via cached MetaHash.
			countersOnlyDir := filepath.Join(root, "counters-only")
			writeSeedDir(t, countersOnlyDir, "", nil, metaHash, meta, 99, 1)
			p, err := loader.LoadPodDir(countersOnlyDir)
			if err != nil {
				t.Fatalf("LoadPodDir counter-only: %v", err)
			}
			if p.Meta.FileHash != metaHash {
				t.Fatalf("counter-only FileHash = %x, want %x", p.Meta.FileHash, metaHash)
			}
			if len(p.Counters) == 0 {
				t.Fatalf("counter-only profile has empty counters")
			}
			stats = loader.Stats()
			if stats.MetaDecodes != 1 || stats.MetaCacheHits != numSeeds {
				t.Errorf("after counter-only: stats = %+v, want MetaDecodes=1 MetaCacheHits=%d", stats, numSeeds)
			}
		})
	}
}

func TestBatchLoaderMultipleBinaries(t *testing.T) {
	metaA := makeSyntheticMeta(ModeCount, 2, 4, 3)
	hashA, nameA, dataA := encodeMetaBytes(t, metaA)

	metaB := makeSyntheticMeta(ModeCount, 3, 5, 4)
	hashB, nameB, dataB := encodeMetaBytes(t, metaB)
	if hashA == hashB {
		t.Fatalf("expected distinct hashes")
	}

	root := t.TempDir()
	dirA1 := filepath.Join(root, "a1")
	dirA2 := filepath.Join(root, "a2")
	dirB1 := filepath.Join(root, "b1")
	dirB2 := filepath.Join(root, "b2")
	writeSeedDir(t, dirA1, nameA, dataA, hashA, metaA, 1, 1)
	writeSeedDir(t, dirA2, nameA, dataA, hashA, metaA, 2, 1)
	writeSeedDir(t, dirB1, nameB, dataB, hashB, metaB, 3, 1)
	writeSeedDir(t, dirB2, nameB, dataB, hashB, metaB, 4, 1)

	loader := NewBatchLoader()
	for _, d := range []string{dirA1, dirB1, dirA2, dirB2} {
		if _, err := loader.LoadPodDir(d); err != nil {
			t.Fatalf("LoadPodDir(%s): %v", d, err)
		}
	}

	stats := loader.Stats()
	if stats.MetaDecodes != 2 || stats.MetaCacheHits != 2 || stats.CounterFiles != 4 {
		t.Errorf("stats = %+v, want {MetaDecodes:2 MetaCacheHits:2 CounterFiles:4}", stats)
	}
}

func TestBatchLoaderFailClosed(t *testing.T) {
	metaA := makeSyntheticMeta(ModeCount, 2, 4, 3)
	hashA, nameA, dataA := encodeMetaBytes(t, metaA)

	metaB := makeSyntheticMeta(ModeCount, 3, 5, 4)
	hashB, nameB, dataB := encodeMetaBytes(t, metaB)

	t.Run("mismatched_counter_header_hash", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, nameA), dataA, 0o644); err != nil {
			t.Fatal(err)
		}
		// Write counter bytes for hashB under a filename claiming hashA.
		badCounters := encodeCounterBytes(t, hashB, metaB, 1, nil)
		cname := fmt.Sprintf("covcounters.%x.100.1700000000000000000", hashA)
		if err := os.WriteFile(filepath.Join(dir, cname), badCounters, 0o644); err != nil {
			t.Fatal(err)
		}
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on mismatched counter header MetaHash, got nil")
		}
	})

	t.Run("mismatched_counter_filename_hash", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, nameA), dataA, 0o644); err != nil {
			t.Fatal(err)
		}
		// Write counter bytes for hashA under a filename claiming hashB.
		counters := encodeCounterBytes(t, hashA, metaA, 1, nil)
		cname := fmt.Sprintf("covcounters.%x.100.1700000000000000000", hashB)
		if err := os.WriteFile(filepath.Join(dir, cname), counters, 0o644); err != nil {
			t.Fatal(err)
		}
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on mismatched counter filename hash, got nil")
		}
	})

	t.Run("corrupt_counter_file", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, nameA), dataA, 0o644); err != nil {
			t.Fatal(err)
		}
		cname := fmt.Sprintf("covcounters.%x.100.1700000000000000000", hashA)
		if err := os.WriteFile(filepath.Join(dir, cname), []byte("not a valid counter file"), 0o644); err != nil {
			t.Fatal(err)
		}
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on corrupt counter file, got nil")
		}
	})

	t.Run("mismatched_meta_filename_hash", func(t *testing.T) {
		dir := t.TempDir()
		// Write metaA bytes under metaB's filename.
		if err := os.WriteFile(filepath.Join(dir, nameB), dataA, 0o644); err != nil {
			t.Fatal(err)
		}
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on mismatched meta filename hash, got nil")
		}
	})

	t.Run("uncached_counter_only_dir", func(t *testing.T) {
		dir := t.TempDir()
		writeSeedDir(t, dir, "", nil, hashA, metaA, 1, 1)
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error when counter-only dir hash is not cached, got nil")
		}
	})

	t.Run("empty_dir", func(t *testing.T) {
		dir := t.TempDir()
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on empty dir, got nil")
		}
	})

	t.Run("multiple_meta_files", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, nameA), dataA, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, nameB), dataB, 0o644); err != nil {
			t.Fatal(err)
		}
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on multiple meta files, got nil")
		}
	})

	t.Run("nil_fs", func(t *testing.T) {
		loader := NewBatchLoader()
		if _, err := loader.LoadDir(nil, "."); err == nil {
			t.Fatal("expected error on nil fs.FS, got nil")
		}
	})

	t.Run("invalid_counter_length", func(t *testing.T) {
		// Build a meta with 1 package, 1 func, 2 units, then emit a counter file with 3 counters.
		var blobs [][]byte
		b, err := encodemeta.NewCoverageMetaDataBuilder("example.com/x", "x", "example.com/x")
		if err != nil {
			t.Fatal(err)
		}
		b.AddFunc(icoverage.FuncDesc{
			Funcname: "F",
			Srcfile:  "x.go",
			Units: []icoverage.CoverableUnit{
				{StLine: 1, StCol: 1, EnLine: 2, EnCol: 1, NxStmts: 1},
				{StLine: 3, StCol: 1, EnLine: 4, EnCol: 1, NxStmts: 1},
			},
		})
		var blob slicewriter.WriteSeeker
		sum, err := b.Emit(&blob)
		if err != nil {
			t.Fatal(err)
		}
		blobs = append(blobs, blob.BytesWritten())

		var metaBuf, ctrBuf bytes.Buffer
		mname := fmt.Sprintf("covmeta.%x", sum)
		if err := encodemeta.NewCoverageMetaFileWriter(mname, &metaBuf).Write(sum, blobs, icoverage.CtrModeCount, icoverage.CtrGranularityPerBlock); err != nil {
			t.Fatal(err)
		}
		if err := encodecounter.NewCoverageDataWriter(&ctrBuf, icoverage.CtrULeb128).Write(sum, nil, batchFuncVisitor(func(visit encodecounter.CounterVisitorFn) error {
			return visit(0, 0, []uint32{1, 2, 3}) // 3 counters instead of 2
		})); err != nil {
			t.Fatal(err)
		}

		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, mname), metaBuf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		cname := fmt.Sprintf("covcounters.%x.1.2", sum)
		if err := os.WriteFile(filepath.Join(dir, cname), ctrBuf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		loader := NewBatchLoader()
		if _, err := loader.LoadPodDir(dir); err == nil {
			t.Fatal("expected error on counter length mismatch, got nil")
		}
	})
}

type batchFuncVisitor func(visit encodecounter.CounterVisitorFn) error

func (f batchFuncVisitor) VisitFuncs(visit encodecounter.CounterVisitorFn) error {
	return f(visit)
}

func TestBatchLoaderConcurrent(t *testing.T) {
	meta := makeSyntheticMeta(ModeCount, 4, 10, 4)
	metaHash, metaName, metaData := encodeMetaBytes(t, meta)

	root := t.TempDir()
	const numSeeds = 32
	dirs := make([]string, numSeeds)
	for s := 0; s < numSeeds; s++ {
		dirs[s] = filepath.Join(root, fmt.Sprintf("seed-%03d", s))
		writeSeedDir(t, dirs[s], metaName, metaData, metaHash, meta, s, 1)
	}

	loader := NewBatchLoader()
	var wg sync.WaitGroup
	errs := make(chan error, numSeeds)
	for _, d := range dirs {
		wg.Add(1)
		go func(dir string) {
			defer wg.Done()
			if _, err := loader.LoadPodDir(dir); err != nil {
				errs <- err
			}
		}(d)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent LoadPodDir: %v", err)
	}

	stats := loader.Stats()
	if stats.MetaDecodes != 1 {
		t.Errorf("MetaDecodes = %d, want 1", stats.MetaDecodes)
	}
	if stats.MetaCacheHits != numSeeds-1 {
		t.Errorf("MetaCacheHits = %d, want %d", stats.MetaCacheHits, numSeeds-1)
	}
	if stats.CounterFiles != numSeeds {
		t.Errorf("CounterFiles = %d, want %d", stats.CounterFiles, numSeeds)
	}
}

func TestBatchLoaderScale(t *testing.T) {
	// Representative binary metadata: 20 packages * 25 funcs * 8 blocks = 500 funcs, 4000 blocks.
	meta := makeSyntheticMeta(ModeCount, 20, 25, 8)
	metaHash, metaName, metaData := encodeMetaBytes(t, meta)

	root := t.TempDir()
	const maxN = 1000
	dirs := make([]string, maxN)
	memFS := make(fstest.MapFS, maxN*2)
	subDirs := make([]string, maxN)

	for s := 0; s < maxN; s++ {
		sub := fmt.Sprintf("seed-%04d", s)
		subDirs[s] = sub
		dirs[s] = filepath.Join(root, sub)
		if err := os.MkdirAll(dirs[s], 0o755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(filepath.Join(dirs[s], metaName), metaData, 0o644); err != nil {
			t.Fatalf("WriteFile meta: %v", err)
		}
		args := map[string]string{
			"GOOS":   "linux",
			"GOARCH": "amd64",
			"seed":   fmt.Sprintf("%d", s),
		}
		cdata := encodeCounterBytes(t, metaHash, meta, s, args)
		cname := fmt.Sprintf("covcounters.%x.%d.%d", metaHash, 1000+s, 1700000000000000000+int64(s))
		if err := os.WriteFile(filepath.Join(dirs[s], cname), cdata, 0o644); err != nil {
			t.Fatalf("WriteFile counters: %v", err)
		}
		memFS[sub+"/"+metaName] = &fstest.MapFile{Data: metaData}
		memFS[sub+"/"+cname] = &fstest.MapFile{Data: cdata}
	}

	rootFS := os.DirFS(root)

	for _, n := range []int{100, 1000} {
		t.Run(fmt.Sprintf("N=%d", n), func(t *testing.T) {
			// 1. In-memory (fstest.MapFS): isolates parser/loader CPU & alloc overhead.
			memLoader := NewBatchLoader()
			startMemBatch := time.Now()
			for i := 0; i < n; i++ {
				if _, err := memLoader.LoadDir(memFS, subDirs[i]); err != nil {
					t.Fatalf("BatchLoader(memFS) seed %d: %v", i, err)
				}
			}
			memBatchDur := time.Since(startMemBatch)
			memStats := memLoader.Stats()
			if memStats.MetaDecodes != 1 || memStats.MetaCacheHits != n-1 || memStats.CounterFiles != n {
				t.Fatalf("unexpected memFS stats: %+v", memStats)
			}

			startMemBase := time.Now()
			for i := 0; i < n; i++ {
				sub, err := fs.Sub(memFS, subDirs[i])
				if err != nil {
					t.Fatalf("fs.Sub: %v", err)
				}
				if _, err := LoadCoverageSet(sub); err != nil {
					t.Fatalf("LoadCoverageSet(memFS) seed %d: %v", i, err)
				}
			}
			memBaseDur := time.Since(startMemBase)

			// 2. On-disk (os.DirFS) sequential.
			diskLoader := NewBatchLoader()
			startDiskBatch := time.Now()
			for i := 0; i < n; i++ {
				if _, err := diskLoader.LoadDir(rootFS, subDirs[i]); err != nil {
					t.Fatalf("BatchLoader(disk) seed %d: %v", i, err)
				}
			}
			diskBatchDur := time.Since(startDiskBatch)
			diskStats := diskLoader.Stats()
			if diskStats.MetaDecodes != 1 || diskStats.MetaCacheHits != n-1 || diskStats.CounterFiles != n {
				t.Fatalf("unexpected disk stats: %+v", diskStats)
			}

			// 3. On-disk (os.DirFS) parallel with GOMAXPROCS workers.
			parLoader := NewBatchLoader()
			startParBatch := time.Now()
			workers := runtime.GOMAXPROCS(0)
			var wg sync.WaitGroup
			errCh := make(chan error, workers)
			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func(start int) {
					defer wg.Done()
					for i := start; i < n; i += workers {
						if _, err := parLoader.LoadDir(rootFS, subDirs[i]); err != nil {
							errCh <- err
							return
						}
					}
				}(w)
			}
			wg.Wait()
			close(errCh)
			if err := <-errCh; err != nil {
				t.Fatalf("BatchLoader(disk-parallel): %v", err)
			}
			parBatchDur := time.Since(startParBatch)

			// 4. On-disk baseline: LoadCoverageSet sequential.
			startDiskBase := time.Now()
			for i := 0; i < n; i++ {
				if _, err := LoadCoverageSet(os.DirFS(dirs[i])); err != nil {
					t.Fatalf("LoadCoverageSet(disk) seed %d: %v", i, err)
				}
			}
			diskBaseDur := time.Since(startDiskBase)

			t.Logf("N=%d [memFS]: BatchLoader=%.2f ms, LoadCoverageSet=%.2f ms, speedup=%.2fx (MetaDecodes=%d, MetaCacheHits=%d)",
				n,
				float64(memBatchDur.Microseconds())/1000.0,
				float64(memBaseDur.Microseconds())/1000.0,
				float64(memBaseDur)/float64(memBatchDur),
				memStats.MetaDecodes, memStats.MetaCacheHits)
			t.Logf("N=%d [disk ]: BatchLoader(seq)=%.2f ms, BatchLoader(par-%d)=%.2f ms, LoadCoverageSet(seq)=%.2f ms, speedup(seq)=%.2fx, speedup(par)=%.2fx",
				n,
				float64(diskBatchDur.Microseconds())/1000.0,
				workers,
				float64(parBatchDur.Microseconds())/1000.0,
				float64(diskBaseDur.Microseconds())/1000.0,
				float64(diskBaseDur)/float64(diskBatchDur),
				float64(diskBaseDur)/float64(parBatchDur))
		})
	}
}

func BenchmarkBatchLoader(b *testing.B) {
	meta := makeSyntheticMeta(ModeCount, 20, 25, 8)
	metaHash, metaName, metaData := encodeMetaBytes(b, meta)

	const numDirs = 100
	memFS := make(fstest.MapFS, numDirs*2)
	subDirs := make([]string, numDirs)
	for s := 0; s < numDirs; s++ {
		sub := fmt.Sprintf("seed-%03d", s)
		subDirs[s] = sub
		args := map[string]string{"GOOS": "linux", "GOARCH": "amd64", "seed": fmt.Sprintf("%d", s)}
		cdata := encodeCounterBytes(b, metaHash, meta, s, args)
		cname := fmt.Sprintf("covcounters.%x.%d.%d", metaHash, 1000+s, 1700000000000000000+int64(s))
		memFS[sub+"/"+metaName] = &fstest.MapFile{Data: metaData}
		memFS[sub+"/"+cname] = &fstest.MapFile{Data: cdata}
	}

	b.Run("BatchLoader_MemFS", func(b *testing.B) {
		loader := NewBatchLoader()
		if _, err := loader.LoadDir(memFS, subDirs[0]); err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := loader.LoadDir(memFS, subDirs[i%numDirs]); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("LoadCoverageSet_MemFS", func(b *testing.B) {
		subs := make([]fs.FS, numDirs)
		for i := range subDirs {
			sub, err := fs.Sub(memFS, subDirs[i])
			if err != nil {
				b.Fatal(err)
			}
			subs[i] = sub
		}
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			if _, err := LoadCoverageSet(subs[i%numDirs]); err != nil {
				b.Fatal(err)
			}
		}
	})
}

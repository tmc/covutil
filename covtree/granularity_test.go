package covtree_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/covutil"
	"github.com/tmc/covutil/covtree"
)

func TestRejectFunctionGranularity(t *testing.T) {
	dir := t.TempDir()
	p := &covutil.Profile{Meta: covutil.MetaFile{Mode: covutil.ModeCount, Granularity: covutil.GranularityFunc,
		Packages: []covutil.PackageMeta{{Path: "example.com/p", Name: "p", Functions: []covutil.FuncDesc{{FuncName: "F", SrcFile: "f.go", Units: []covutil.CoverableUnit{{StartLine: 1, EndLine: 2, NumStmt: 1}, {StartLine: 3, EndLine: 4, NumStmt: 1}}}}}},
	}, Counters: map[covutil.PkgFuncKey][]uint32{{PkgPath: "example.com/p", FuncName: "F"}: {5}}}
	if err := covutil.WriteProfileToDirectory(filepath.Join(dir, "func"), p); err != nil {
		t.Fatal(err)
	}
	// A valid pod alongside the unsupported pod must not hide the error.
	p.Meta.Granularity = covutil.GranularityBlock
	for key := range p.Counters {
		p.Counters[key] = []uint32{5, 0}
	}
	if err := covutil.WriteProfileToDirectory(filepath.Join(dir, "block"), p); err != nil {
		t.Fatal(err)
	}
	tree := covtree.NewCoverageTree()
	if err := tree.LoadFromDirectory(dir); err == nil || !strings.Contains(err.Error(), "per-block") {
		t.Fatalf("got %v, want unsupported granularity", err)
	}
}

func TestTreeMergesCounterSnapshots(t *testing.T) {
	for _, mode := range []covutil.CounterMode{covutil.ModeCount, covutil.ModeSet} {
		t.Run(mode.String(), func(t *testing.T) {
			dir := t.TempDir()
			p := &covutil.Profile{Meta: covutil.MetaFile{Mode: mode, Granularity: covutil.GranularityBlock,
				Packages: []covutil.PackageMeta{{Path: "example.com/p", Name: "p", Functions: []covutil.FuncDesc{{FuncName: "F", SrcFile: "f.go", Units: []covutil.CoverableUnit{{StartLine: 1, EndLine: 2, NumStmt: 1}}}}}},
			}, Counters: map[covutil.PkgFuncKey][]uint32{{PkgPath: "example.com/p", FuncName: "F"}: {1}}}
			for i := 0; i < 2; i++ {
				if err := covutil.WriteProfileToDirectory(dir, p); err != nil {
					t.Fatal(err)
				}
			}
			tree := covtree.NewCoverageTree()
			if err := tree.LoadFromDirectory(dir); err != nil {
				t.Fatal(err)
			}
			want := uint32(2)
			if mode == covutil.ModeSet {
				want = 1
			}
			if got := tree.Packages["example.com/p"].Functions[0].Units[0].Count; got != want {
				t.Fatalf("got %d, want %d", got, want)
			}
		})
	}
}

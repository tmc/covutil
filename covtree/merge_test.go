package covtree

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/covutil"
)

func TestLoadFromNestedRepositoryMergesSamePackageAcrossPods(t *testing.T) {
	root := t.TempDir()
	seedA := filepath.Join(root, "a-super")
	seedB := filepath.Join(root, "b-base")
	if err := os.MkdirAll(seedA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(seedB, 0o755); err != nil {
		t.Fatal(err)
	}

	meta := covutil.MetaFile{
		FilePath:    "covmeta.test",
		Mode:        covutil.ModeCount,
		Granularity: covutil.GranularityBlock,
		Packages: []covutil.PackageMeta{{
			Path: "example.com/demo",
			Name: "demo",
			Functions: []covutil.FuncDesc{
				{
					FuncName: "used",
					SrcFile:  "demo.go",
					Units: []covutil.CoverableUnit{
						{StartLine: 1, StartCol: 1, EndLine: 4, EndCol: 2, NumStmt: 2},
					},
				},
				{
					FuncName: "unused",
					SrcFile:  "demo.go",
					Units: []covutil.CoverableUnit{
						{StartLine: 6, StartCol: 1, EndLine: 9, EndCol: 2, NumStmt: 2},
					},
				},
			},
		}},
	}

	// seedA covers both used (count 1) and unused (count 2).
	if err := covutil.WritePodToDirectory(seedA, &covutil.Pod{
		ID: "seed-a",
		Profile: &covutil.Profile{
			Meta: meta,
			Counters: map[covutil.PkgFuncKey][]uint32{
				{PkgPath: "example.com/demo", FuncName: "used"}:   {1},
				{PkgPath: "example.com/demo", FuncName: "unused"}: {2},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	// seedB covers only used (count 3) and does not cover unused (count 0).
	if err := covutil.WritePodToDirectory(seedB, &covutil.Pod{
		ID: "seed-b",
		Profile: &covutil.Profile{
			Meta: meta,
			Counters: map[covutil.PkgFuncKey][]uint32{
				{PkgPath: "example.com/demo", FuncName: "used"}:   {3},
				{PkgPath: "example.com/demo", FuncName: "unused"}: {0},
			},
		},
	}); err != nil {
		t.Fatal(err)
	}

	tree := NewCoverageTree()
	if err := tree.LoadFromNestedRepository(root); err != nil {
		t.Fatalf("LoadFromNestedRepository: %v", err)
	}

	pkg := tree.GetPackage("example.com/demo")
	if pkg == nil {
		t.Fatal("missing package example.com/demo")
	}
	if pkg.CoveredLines != 8 || pkg.TotalLines != 8 {
		t.Fatalf("pkg lines = %d/%d, want 8/8", pkg.CoveredLines, pkg.TotalLines)
	}
	if tree.Root.TotalLines != 8 || tree.Root.CoveredLines != 8 {
		t.Fatalf("root directory lines = %d/%d, want 8/8 (must not duplicate package node)", tree.Root.CoveredLines, tree.Root.TotalLines)
	}

	counts := make(map[string]uint32)
	for _, fn := range pkg.Functions {
		if len(fn.Units) != 1 {
			t.Fatalf("func %s has %d units, want 1", fn.Name, len(fn.Units))
		}
		counts[fn.Name] = fn.Units[0].Count
		if !fn.Units[0].Covered {
			t.Errorf("func %s should be covered after merging seedA and seedB", fn.Name)
		}
	}
	if counts["used"] != 4 {
		t.Errorf("used count = %d, want 4 (1+3)", counts["used"])
	}
	if counts["unused"] != 2 {
		t.Errorf("unused count = %d, want 2 (2+0)", counts["unused"])
	}
}

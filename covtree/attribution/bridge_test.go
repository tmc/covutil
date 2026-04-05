package attribution

import (
	"testing"

	"github.com/tmc/covutil/covtree"
)

func TestBuildFromCoverageTree(t *testing.T) {
	ct := covtree.NewCoverageTree()
	ct.Packages["example.com/pkg"] = &covtree.PackageNode{
		ImportPath: "example.com/pkg",
		Name:       "pkg",
		Functions: []*covtree.FunctionNode{
			{
				Name: "Foo",
				File: "example.com/pkg/foo.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 10, StartCol: 1, EndLine: 12, EndCol: 2, Count: 3, Covered: true},
					{StartLine: 14, StartCol: 1, EndLine: 16, EndCol: 2, Count: 0, Covered: false},
				},
			},
			{
				Name: "Bar",
				File: "example.com/pkg/bar.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 5, StartCol: 1, EndLine: 7, EndCol: 2, Count: 1, Covered: true},
				},
			},
		},
	}

	g := BuildFromCoverageTree(ct)

	// Only covered units (Count > 0) become edges.
	edges := g.Edges()
	if len(edges) != 2 {
		t.Fatalf("got %d edges, want 2", len(edges))
	}

	// All edges should be package-run attributors.
	for _, e := range edges {
		if e.Attributor.Kind != AttributorPackageRun {
			t.Errorf("got kind %q, want %q", e.Attributor.Kind, AttributorPackageRun)
		}
		if e.Attributor.ID != "example.com/pkg" {
			t.Errorf("got attributor ID %q, want %q", e.Attributor.ID, "example.com/pkg")
		}
		if e.SnapshotID != "aggregate" {
			t.Errorf("got snapshot %q, want %q", e.SnapshotID, "aggregate")
		}
	}

	// Query by block.
	fooBlock := BlockKey{
		ImportPath: "example.com/pkg",
		File:       "example.com/pkg/foo.go",
		StartLine:  10, StartCol: 1,
		EndLine: 12, EndCol: 2,
	}
	blockEdges := g.EdgesByBlock(fooBlock)
	if len(blockEdges) != 1 {
		t.Fatalf("got %d edges for fooBlock, want 1", len(blockEdges))
	}
	if blockEdges[0].Count != 3 {
		t.Errorf("got count %d, want 3", blockEdges[0].Count)
	}

	// Uncovered block should not be in the graph.
	uncovered := BlockKey{
		ImportPath: "example.com/pkg",
		File:       "example.com/pkg/foo.go",
		StartLine:  14, StartCol: 1,
		EndLine: 16, EndCol: 2,
	}
	if edges := g.EdgesByBlock(uncovered); len(edges) != 0 {
		t.Fatalf("got %d edges for uncovered block, want 0", len(edges))
	}
}

func TestBuildFromCoverageTree_Empty(t *testing.T) {
	ct := covtree.NewCoverageTree()
	g := BuildFromCoverageTree(ct)

	if edges := g.Edges(); len(edges) != 0 {
		t.Fatalf("got %d edges, want 0", len(edges))
	}
}

func TestBuildFromCoverageTree_MultiplePackages(t *testing.T) {
	ct := covtree.NewCoverageTree()
	ct.Packages["a"] = &covtree.PackageNode{
		ImportPath: "a",
		Name:       "a",
		Functions: []*covtree.FunctionNode{
			{
				Name: "F",
				File: "a/f.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 1, StartCol: 1, EndLine: 2, EndCol: 1, Count: 1, Covered: true},
				},
			},
		},
	}
	ct.Packages["b"] = &covtree.PackageNode{
		ImportPath: "b",
		Name:       "b",
		Functions: []*covtree.FunctionNode{
			{
				Name: "G",
				File: "b/g.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 1, StartCol: 1, EndLine: 3, EndCol: 1, Count: 5, Covered: true},
				},
			},
		},
	}

	g := BuildFromCoverageTree(ct)

	attrs := g.Attributors()
	if len(attrs) != 2 {
		t.Fatalf("got %d attributors, want 2", len(attrs))
	}

	// Verify each package has its own attributor.
	aEdges := g.EdgesByAttributor(Attributor{Kind: AttributorPackageRun, ID: "a"})
	bEdges := g.EdgesByAttributor(Attributor{Kind: AttributorPackageRun, ID: "b"})
	if len(aEdges) != 1 {
		t.Fatalf("got %d edges for a, want 1", len(aEdges))
	}
	if len(bEdges) != 1 {
		t.Fatalf("got %d edges for b, want 1", len(bEdges))
	}
}

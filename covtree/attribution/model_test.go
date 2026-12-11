package attribution

import (
	"sort"
	"testing"
)

func TestGraphAddAndQuery(t *testing.T) {
	block1 := BlockKey{
		ImportPath: "example.com/pkg",
		File:       "example.com/pkg/foo.go",
		StartLine:  10, StartCol: 1,
		EndLine: 12, EndCol: 2,
	}
	block2 := BlockKey{
		ImportPath: "example.com/pkg",
		File:       "example.com/pkg/foo.go",
		StartLine:  20, StartCol: 1,
		EndLine: 22, EndCol: 2,
	}

	attr1 := Attributor{
		Kind:    AttributorGoTest,
		ID:      "TestFoo",
		Display: "TestFoo",
	}
	attr2 := Attributor{
		Kind:    AttributorScriptCommand,
		ID:      "exec mybin",
		Display: "exec mybin",
		Parent:  "help.txtar",
	}

	g := NewGraph()
	g.AddEdge(Edge{Block: block1, Attributor: attr1, SnapshotID: "snap1", Count: 3})
	g.AddEdge(Edge{Block: block2, Attributor: attr1, SnapshotID: "snap1", Count: 1})
	g.AddEdge(Edge{Block: block1, Attributor: attr2, SnapshotID: "snap2", Count: 5})

	t.Run("EdgesByBlock", func(t *testing.T) {
		edges := g.EdgesByBlock(block1)
		if len(edges) != 2 {
			t.Fatalf("got %d edges, want 2", len(edges))
		}
		edges = g.EdgesByBlock(block2)
		if len(edges) != 1 {
			t.Fatalf("got %d edges, want 1", len(edges))
		}
	})

	t.Run("EdgesByAttributor", func(t *testing.T) {
		edges := g.EdgesByAttributor(attr1)
		if len(edges) != 2 {
			t.Fatalf("got %d edges, want 2", len(edges))
		}
		edges = g.EdgesByAttributor(attr2)
		if len(edges) != 1 {
			t.Fatalf("got %d edges, want 1", len(edges))
		}
	})

	t.Run("EdgesBySnapshot", func(t *testing.T) {
		edges := g.EdgesBySnapshot("snap1")
		if len(edges) != 2 {
			t.Fatalf("got %d edges, want 2", len(edges))
		}
		edges = g.EdgesBySnapshot("snap2")
		if len(edges) != 1 {
			t.Fatalf("got %d edges, want 1", len(edges))
		}
	})

	t.Run("EdgesByBlock_missing", func(t *testing.T) {
		edges := g.EdgesByBlock(BlockKey{ImportPath: "nonexistent"})
		if edges != nil {
			t.Fatalf("got %v, want nil", edges)
		}
	})

	t.Run("EdgesBySnapshot_missing", func(t *testing.T) {
		edges := g.EdgesBySnapshot("nonexistent")
		if edges != nil {
			t.Fatalf("got %v, want nil", edges)
		}
	})

	t.Run("Blocks", func(t *testing.T) {
		blocks := g.Blocks()
		if len(blocks) != 2 {
			t.Fatalf("got %d blocks, want 2", len(blocks))
		}
	})

	t.Run("Attributors", func(t *testing.T) {
		attrs := g.Attributors()
		if len(attrs) != 2 {
			t.Fatalf("got %d attributors, want 2", len(attrs))
		}
	})

	t.Run("Edges", func(t *testing.T) {
		all := g.Edges()
		if len(all) != 3 {
			t.Fatalf("got %d edges, want 3", len(all))
		}
	})
}

func TestProjectToLines(t *testing.T) {
	tests := []struct {
		name  string
		edges []Edge
		want  map[int]uint32
	}{
		{
			name:  "nil edges",
			edges: nil,
			want:  nil,
		},
		{
			name:  "empty edges",
			edges: []Edge{},
			want:  nil,
		},
		{
			name: "single block",
			edges: []Edge{
				{Block: BlockKey{StartLine: 10, EndLine: 12}, Count: 3},
			},
			want: map[int]uint32{10: 3, 11: 3, 12: 3},
		},
		{
			name: "overlapping blocks take max",
			edges: []Edge{
				{Block: BlockKey{StartLine: 10, EndLine: 12}, Count: 3},
				{Block: BlockKey{StartLine: 11, EndLine: 14}, Count: 7},
			},
			want: map[int]uint32{10: 3, 11: 7, 12: 7, 13: 7, 14: 7},
		},
		{
			name: "single line block",
			edges: []Edge{
				{Block: BlockKey{StartLine: 5, EndLine: 5}, Count: 1},
			},
			want: map[int]uint32{5: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ProjectToLines(tt.edges)
			if tt.want == nil {
				if got != nil {
					t.Fatalf("got %v, want nil", got)
				}
				return
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %d lines, want %d", len(got), len(tt.want))
			}
			for line, wantCount := range tt.want {
				if got[line] != wantCount {
					t.Errorf("line %d: got count %d, want %d", line, got[line], wantCount)
				}
			}
		})
	}
}

func TestGraphEmpty(t *testing.T) {
	g := NewGraph()

	if blocks := g.Blocks(); len(blocks) != 0 {
		t.Fatalf("got %d blocks, want 0", len(blocks))
	}
	if attrs := g.Attributors(); len(attrs) != 0 {
		t.Fatalf("got %d attributors, want 0", len(attrs))
	}
	if edges := g.Edges(); len(edges) != 0 {
		t.Fatalf("got %d edges, want 0", len(edges))
	}
}

func TestAttributorKindConstants(t *testing.T) {
	// Verify the string values are stable.
	tests := []struct {
		kind AttributorKind
		want string
	}{
		{AttributorScriptCommand, "script-command"},
		{AttributorGoTest, "go-test"},
		{AttributorPackageRun, "package-run"},
		{AttributorFuzzTarget, "fuzz-target"},
		{AttributorFuzzSeed, "fuzz-seed"},
	}
	for _, tt := range tests {
		if string(tt.kind) != tt.want {
			t.Errorf("got %q, want %q", tt.kind, tt.want)
		}
	}
}

func TestGraphAttributorDedup(t *testing.T) {
	// Two edges with the same attributor Kind+ID should produce one unique attributor.
	g := NewGraph()
	attr := Attributor{Kind: AttributorGoTest, ID: "TestFoo", Display: "TestFoo"}
	block1 := BlockKey{ImportPath: "pkg", File: "a.go", StartLine: 1, EndLine: 2}
	block2 := BlockKey{ImportPath: "pkg", File: "a.go", StartLine: 5, EndLine: 6}

	g.AddEdge(Edge{Block: block1, Attributor: attr, SnapshotID: "s", Count: 1})
	g.AddEdge(Edge{Block: block2, Attributor: attr, SnapshotID: "s", Count: 2})

	attrs := g.Attributors()
	if len(attrs) != 1 {
		t.Fatalf("got %d attributors, want 1", len(attrs))
	}
	if attrs[0].ID != "TestFoo" {
		t.Errorf("got ID %q, want %q", attrs[0].ID, "TestFoo")
	}
}

func TestProjectToLines_ZeroCount(t *testing.T) {
	// Zero-count edges should still appear in projection (they represent uncovered lines).
	edges := []Edge{
		{Block: BlockKey{StartLine: 1, EndLine: 3}, Count: 0},
		{Block: BlockKey{StartLine: 2, EndLine: 4}, Count: 2},
	}
	got := ProjectToLines(edges)
	want := map[int]uint32{1: 0, 2: 2, 3: 2, 4: 2}
	if len(got) != len(want) {
		t.Fatalf("got %d lines, want %d", len(got), len(want))
	}
	for line, wantCount := range want {
		if got[line] != wantCount {
			t.Errorf("line %d: got %d, want %d", line, got[line], wantCount)
		}
	}
}

func TestEdgesByAttributor_DifferentKindSameID(t *testing.T) {
	g := NewGraph()
	block := BlockKey{ImportPath: "pkg", File: "a.go", StartLine: 1, EndLine: 1}

	a1 := Attributor{Kind: AttributorGoTest, ID: "X"}
	a2 := Attributor{Kind: AttributorScriptCommand, ID: "X"}

	g.AddEdge(Edge{Block: block, Attributor: a1, SnapshotID: "s", Count: 1})
	g.AddEdge(Edge{Block: block, Attributor: a2, SnapshotID: "s", Count: 2})

	if edges := g.EdgesByAttributor(a1); len(edges) != 1 {
		t.Fatalf("got %d edges for a1, want 1", len(edges))
	}
	if edges := g.EdgesByAttributor(a2); len(edges) != 1 {
		t.Fatalf("got %d edges for a2, want 1", len(edges))
	}

	attrs := g.Attributors()
	sort.Slice(attrs, func(i, j int) bool { return attrs[i].Kind < attrs[j].Kind })
	if len(attrs) != 2 {
		t.Fatalf("got %d attributors, want 2", len(attrs))
	}
}

package covtree

import "testing"

func makeTree(pkgs map[string]*PackageNode) *CoverageTree {
	ct := NewCoverageTree()
	for path, pkg := range pkgs {
		pkg.ImportPath = path
		ct.Packages[path] = pkg
	}
	return ct
}

func makePkg(rate float64, total, covered int, fns []*FunctionNode) *PackageNode {
	return &PackageNode{
		CoverageRate: rate,
		TotalLines:   total,
		CoveredLines: covered,
		Functions:    fns,
	}
}

func TestDiff(t *testing.T) {
	tests := []struct {
		name              string
		baseline          *CoverageTree
		current           *CoverageTree
		wantDelta         float64
		wantImproved      int
		wantRegressed     int
		wantUnchanged     int
		wantPackageDeltas map[string]float64
	}{
		{
			name: "overlapping packages with delta",
			baseline: makeTree(map[string]*PackageNode{
				"a/b": makePkg(0.5, 100, 50, nil),
				"c/d": makePkg(0.8, 100, 80, nil),
			}),
			current: makeTree(map[string]*PackageNode{
				"a/b": makePkg(0.7, 100, 70, nil),
				"c/d": makePkg(0.6, 100, 60, nil),
			}),
			wantDelta:    0.15, // (130/200) - (100/200) -- but actually based on rates
			wantImproved: 1,   // a/b improved
			wantRegressed: 1,  // c/d regressed
			wantUnchanged: 0,
			wantPackageDeltas: map[string]float64{
				"a/b": 0.2,
				"c/d": -0.2,
			},
		},
		{
			name: "package in baseline only",
			baseline: makeTree(map[string]*PackageNode{
				"a/b": makePkg(0.5, 100, 50, nil),
			}),
			current: makeTree(map[string]*PackageNode{}),
			wantImproved:  0,
			wantRegressed: 1,
			wantUnchanged: 0,
			wantPackageDeltas: map[string]float64{
				"a/b": -0.5,
			},
		},
		{
			name:     "package in current only",
			baseline: makeTree(map[string]*PackageNode{}),
			current: makeTree(map[string]*PackageNode{
				"a/b": makePkg(0.8, 100, 80, nil),
			}),
			wantImproved:  1,
			wantRegressed: 0,
			wantUnchanged: 0,
			wantPackageDeltas: map[string]float64{
				"a/b": 0.8,
			},
		},
		{
			name: "identical trees zero delta",
			baseline: makeTree(map[string]*PackageNode{
				"a/b": makePkg(0.5, 100, 50, nil),
			}),
			current: makeTree(map[string]*PackageNode{
				"a/b": makePkg(0.5, 100, 50, nil),
			}),
			wantDelta:     0,
			wantImproved:  0,
			wantRegressed: 0,
			wantUnchanged: 1,
			wantPackageDeltas: map[string]float64{
				"a/b": 0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := tt.current.Diff(tt.baseline)

			if d.Summary.PackagesImproved != tt.wantImproved {
				t.Errorf("PackagesImproved = %d, want %d", d.Summary.PackagesImproved, tt.wantImproved)
			}
			if d.Summary.PackagesRegressed != tt.wantRegressed {
				t.Errorf("PackagesRegressed = %d, want %d", d.Summary.PackagesRegressed, tt.wantRegressed)
			}
			if d.Summary.PackagesUnchanged != tt.wantUnchanged {
				t.Errorf("PackagesUnchanged = %d, want %d", d.Summary.PackagesUnchanged, tt.wantUnchanged)
			}

			for path, wantDelta := range tt.wantPackageDeltas {
				pd, ok := d.Packages[path]
				if !ok {
					t.Errorf("missing package %s in diff", path)
					continue
				}
				const epsilon = 0.001
				if diff := pd.Delta - wantDelta; diff > epsilon || diff < -epsilon {
					t.Errorf("package %s delta = %f, want %f", path, pd.Delta, wantDelta)
				}
			}
		})
	}
}

func TestDiffFunctions(t *testing.T) {
	baseline := makeTree(map[string]*PackageNode{
		"a/b": {
			CoverageRate: 0.5,
			TotalLines:   100,
			CoveredLines: 50,
			Functions: []*FunctionNode{
				{Name: "Foo", CoverageRate: 0.5},
				{Name: "Bar", CoverageRate: 1.0},
			},
		},
	})

	current := makeTree(map[string]*PackageNode{
		"a/b": {
			CoverageRate: 0.7,
			TotalLines:   100,
			CoveredLines: 70,
			Functions: []*FunctionNode{
				{Name: "Foo", CoverageRate: 1.0},
				{Name: "Baz", CoverageRate: 0.3},
			},
		},
	})

	d := current.Diff(baseline)
	pd := d.Packages["a/b"]
	if pd == nil {
		t.Fatal("missing package a/b")
	}

	fnMap := make(map[string]*FunctionDiff)
	for _, fd := range pd.Functions {
		fnMap[fd.Name] = fd
	}

	// Foo: 0.5 -> 1.0
	if fd, ok := fnMap["Foo"]; !ok {
		t.Error("missing function Foo")
	} else if fd.Delta < 0.49 || fd.Delta > 0.51 {
		t.Errorf("Foo delta = %f, want ~0.5", fd.Delta)
	}

	// Bar: 1.0 -> 0 (removed from current)
	if fd, ok := fnMap["Bar"]; !ok {
		t.Error("missing function Bar")
	} else if fd.Delta > -0.99 {
		t.Errorf("Bar delta = %f, want ~-1.0", fd.Delta)
	}

	// Baz: 0 -> 0.3 (new in current)
	if fd, ok := fnMap["Baz"]; !ok {
		t.Error("missing function Baz")
	} else if fd.Delta < 0.29 || fd.Delta > 0.31 {
		t.Errorf("Baz delta = %f, want ~0.3", fd.Delta)
	}
}

package covtree

import "testing"

func TestFilterPackagesSubstring(t *testing.T) {
	tree := NewCoverageTree()
	tree.Packages["github.com/tmc/covutil/synthetic"] = &PackageNode{
		ImportPath: "github.com/tmc/covutil/synthetic",
	}
	tree.Packages["github.com/tmc/covutil/covtree"] = &PackageNode{
		ImportPath: "github.com/tmc/covutil/covtree",
	}
	tree.Packages["github.com/tmc/covutil/internal/coverage"] = &PackageNode{
		ImportPath: "github.com/tmc/covutil/internal/coverage",
	}

	tests := []struct {
		name    string
		pattern string
		want    int
	}{
		{"substring match", "synthetic", 1},
		{"substring match partial", "covtree", 1},
		{"substring match multiple", "covutil", 3},
		{"substring cross-boundary", "tmc/covutil", 3},
		{"no match", "nonexistent", 0},
		{"empty pattern returns all", "", 3},
		{"glob pattern", "*/synthetic", 0}, // filepath.Match won't match / with *
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tree.FilterPackages(Filter{PackagePattern: tt.pattern})
			if len(result) != tt.want {
				t.Errorf("FilterPackages(%q) returned %d packages, want %d", tt.pattern, len(result), tt.want)
			}
		})
	}
}

package covtree

import "testing"

func TestCalculateCoverageIdempotent(t *testing.T) {
	fn := &FunctionNode{
		Name: "F",
		Units: []CoverableUnitNode{
			{StartLine: 1, EndLine: 4, Covered: true},
			{StartLine: 5, EndLine: 6},
		},
	}
	pkg := &PackageNode{ImportPath: "example.com/p", Functions: []*FunctionNode{fn}}
	root := &DirectoryNode{
		Children: map[string]*DirectoryNode{},
		Packages: []*PackageNode{pkg},
	}
	ct := &CoverageTree{Packages: map[string]*PackageNode{pkg.ImportPath: pkg}, Root: root}

	ct.calculateCoverage()
	type stats struct {
		total, covered int
		rate           float64
	}
	get := func() [3]stats {
		return [3]stats{
			{fn.TotalLines, fn.CoveredLines, fn.CoverageRate},
			{pkg.TotalLines, pkg.CoveredLines, pkg.CoverageRate},
			{root.TotalLines, root.CoveredLines, 0},
		}
	}
	first := get()
	if first[0] != (stats{6, 4, 4.0 / 6}) {
		t.Fatalf("first calculation = %+v", first[0])
	}
	ct.calculateCoverage()
	if second := get(); second != first {
		t.Errorf("second calculation = %+v, want %+v", second, first)
	}
}

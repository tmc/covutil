package attribution

import (
	"github.com/tmc/covutil/covtree"
)

// BuildFromCoverageTree walks a CoverageTree and creates a Graph with
// PackageRun edges from every CoverableUnit in every package. The snapshot
// ID is set to "aggregate" since the tree represents merged coverage.
func BuildFromCoverageTree(ct *covtree.CoverageTree) *Graph {
	g := NewGraph()
	for _, pkg := range ct.Packages {
		attr := Attributor{
			Kind:    AttributorPackageRun,
			ID:      pkg.ImportPath,
			Display: pkg.ImportPath,
		}
		for _, fn := range pkg.Functions {
			for _, u := range fn.Units {
				if u.Count == 0 {
					continue
				}
				g.AddEdge(Edge{
					Block: BlockKey{
						ImportPath: pkg.ImportPath,
						File:       fn.File,
						StartLine:  u.StartLine,
						StartCol:   u.StartCol,
						EndLine:    u.EndLine,
						EndCol:     u.EndCol,
					},
					Attributor: attr,
					SnapshotID: "aggregate",
					Count:      u.Count,
				})
			}
		}
	}
	return g
}

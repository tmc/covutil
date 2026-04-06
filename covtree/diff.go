package covtree

import (
	"math"
	"sort"
)

// CoverageDiff holds the result of comparing two CoverageTrees.
type CoverageDiff struct {
	Baseline *CoverageTree
	Current  *CoverageTree
	Packages map[string]*PackageDiff
	Summary  DiffSummary
}

// PackageDiff holds diff information for a single package.
type PackageDiff struct {
	ImportPath       string         `json:"ImportPath"`
	BaselineRate     float64        `json:"BaselineRate"`
	CurrentRate      float64        `json:"CurrentRate"`
	Delta            float64        `json:"Delta"`
	AddedLineCount   int            `json:"AddedLineCount"`
	RemovedLineCount int            `json:"RemovedLineCount"`
	Functions        []*FunctionDiff `json:"Functions"`
}

// FunctionDiff holds diff information for a single function.
type FunctionDiff struct {
	Name         string  `json:"Name"`
	File         string  `json:"File,omitempty"`
	BaselineRate float64 `json:"BaselineRate"`
	CurrentRate  float64 `json:"CurrentRate"`
	Delta        float64 `json:"Delta"`
}

// DiffSummary holds aggregate diff statistics.
type DiffSummary struct {
	BaselineCoverage  float64 `json:"BaselineCoverage"`
	CurrentCoverage   float64 `json:"CurrentCoverage"`
	Delta             float64 `json:"Delta"`
	PackagesImproved  int     `json:"PackagesImproved"`
	PackagesRegressed int     `json:"PackagesRegressed"`
	PackagesUnchanged int     `json:"PackagesUnchanged"`
}

// Diff computes a CoverageDiff between ct (current) and baseline.
// Packages are matched by import path. Functions within packages
// are matched by name.
func (ct *CoverageTree) Diff(baseline *CoverageTree) *CoverageDiff {
	d := &CoverageDiff{
		Baseline: baseline,
		Current:  ct,
		Packages: make(map[string]*PackageDiff),
	}

	// Collect all package import paths from both trees.
	seen := make(map[string]bool)
	for path := range baseline.Packages {
		seen[path] = true
	}
	for path := range ct.Packages {
		seen[path] = true
	}

	for path := range seen {
		bPkg := baseline.Packages[path]
		cPkg := ct.Packages[path]
		d.Packages[path] = diffPackage(path, bPkg, cPkg)
	}

	d.Summary = computeSummary(d, baseline, ct)
	return d
}

func diffPackage(importPath string, bPkg, cPkg *PackageNode) *PackageDiff {
	pd := &PackageDiff{ImportPath: importPath}

	if bPkg != nil {
		pd.BaselineRate = bPkg.CoverageRate
	}
	if cPkg != nil {
		pd.CurrentRate = cPkg.CoverageRate
	}
	pd.Delta = pd.CurrentRate - pd.BaselineRate

	// Compute added/removed coverage line counts.
	bUnits := collectUnits(bPkg)
	cUnits := collectUnits(cPkg)
	for key, bCov := range bUnits {
		cCov, ok := cUnits[key]
		if !ok {
			// Unit removed from current; if it was covered, that coverage is lost.
			if bCov {
				pd.RemovedLineCount++
			}
			continue
		}
		if !bCov && cCov {
			pd.AddedLineCount++
		} else if bCov && !cCov {
			pd.RemovedLineCount++
		}
	}
	for key, cCov := range cUnits {
		if _, ok := bUnits[key]; !ok && cCov {
			pd.AddedLineCount++
		}
	}

	// Build function diffs.
	pd.Functions = diffFunctions(bPkg, cPkg)
	return pd
}

// unitKey identifies a coverable unit by file and position.
type unitKey struct {
	file               string
	startLine, startCol uint32
	endLine, endCol     uint32
}

// collectUnits returns a map from unit key to covered status for all
// coverable units in a package.
func collectUnits(pkg *PackageNode) map[unitKey]bool {
	if pkg == nil {
		return nil
	}
	m := make(map[unitKey]bool)
	for _, fn := range pkg.Functions {
		for _, u := range fn.Units {
			k := unitKey{
				file:      fn.File,
				startLine: u.StartLine,
				startCol:  u.StartCol,
				endLine:   u.EndLine,
				endCol:    u.EndCol,
			}
			m[k] = u.Covered
		}
	}
	return m
}

func diffFunctions(bPkg, cPkg *PackageNode) []*FunctionDiff {
	bFuncs := make(map[string]*FunctionNode)
	cFuncs := make(map[string]*FunctionNode)
	if bPkg != nil {
		for _, fn := range bPkg.Functions {
			bFuncs[fn.Name] = fn
		}
	}
	if cPkg != nil {
		for _, fn := range cPkg.Functions {
			cFuncs[fn.Name] = fn
		}
	}

	seen := make(map[string]bool)
	for name := range bFuncs {
		seen[name] = true
	}
	for name := range cFuncs {
		seen[name] = true
	}

	var diffs []*FunctionDiff
	for name := range seen {
		fd := &FunctionDiff{Name: name}
		if bf, ok := bFuncs[name]; ok {
			fd.BaselineRate = bf.CoverageRate
			if fd.File == "" {
				fd.File = bf.File
			}
		}
		if cf, ok := cFuncs[name]; ok {
			fd.CurrentRate = cf.CoverageRate
			if fd.File == "" {
				fd.File = cf.File
			}
		}
		fd.Delta = fd.CurrentRate - fd.BaselineRate
		diffs = append(diffs, fd)
	}
	sort.Slice(diffs, func(i, j int) bool {
		return diffs[i].Name < diffs[j].Name
	})
	return diffs
}

func computeSummary(d *CoverageDiff, baseline, current *CoverageTree) DiffSummary {
	bSum := baseline.Summary()
	cSum := current.Summary()

	s := DiffSummary{
		BaselineCoverage: bSum.CoverageRate,
		CurrentCoverage:  cSum.CoverageRate,
		Delta:            cSum.CoverageRate - bSum.CoverageRate,
	}

	for _, pd := range d.Packages {
		switch {
		case math.Abs(pd.Delta) < 1e-9:
			s.PackagesUnchanged++
		case pd.Delta > 0:
			s.PackagesImproved++
		default:
			s.PackagesRegressed++
		}
	}
	return s
}

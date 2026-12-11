// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tmc/covutil/covtree"
)

func TestSortFuncInfosEmptyUnits(t *testing.T) {
	// Include functions with and without Units in the same file to verify
	// strict weak ordering (missing StartLine normalized to 0).
	funcs := []funcInfo{
		{function: &covtree.FunctionNode{File: "a.go", Name: "Zebra", Units: []covtree.CoverableUnitNode{{StartLine: 10}}}},
		{function: &covtree.FunctionNode{File: "a.go", Name: "Alpha", Units: []covtree.CoverableUnitNode{{StartLine: 20}}}},
		{function: &covtree.FunctionNode{File: "a.go", Name: "NoUnitsB"}},
		{function: &covtree.FunctionNode{File: "a.go", Name: "NoUnitsA"}},
	}

	sortFuncInfos(funcs)

	want := []string{"NoUnitsA", "NoUnitsB", "Zebra", "Alpha"}
	for i, w := range want {
		if funcs[i].function.Name != w {
			t.Errorf("index %d: got %q, want %q", i, funcs[i].function.Name, w)
		}
	}
}

func TestWriteFuncReportTotal(t *testing.T) {
	tree := covtree.NewCoverageTree()
	tree.Packages["example.com/p"] = &covtree.PackageNode{
		ImportPath:   "example.com/p",
		TotalLines:   10,
		CoveredLines: 5,
		CoverageRate: 0.5,
		Functions: []*covtree.FunctionNode{
			{
				File:         "example.com/p/a.go",
				Name:         "A",
				TotalLines:   10,
				CoveredLines: 5,
				CoverageRate: 0.5,
				Units:        []covtree.CoverableUnitNode{{StartLine: 10, EndLine: 19}},
			},
		},
	}

	var buf bytes.Buffer
	if err := writeFuncReport(&buf, tree); err != nil {
		t.Fatalf("writeFuncReport failed: %v", err)
	}
	got := buf.String()
	if !strings.Contains(got, "total:") || !strings.Contains(got, "(statements)") || !strings.Contains(got, "50.0%") {
		t.Errorf("expected total summary line in func report, got:\n%s", got)
	}
}

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"testing"

	"github.com/tmc/covutil/covtree"
)

func TestCollectLineCounts(t *testing.T) {
	tree := covtree.NewCoverageTree()
	tree.Packages["github.com/x/pkg"] = &covtree.PackageNode{
		ImportPath: "github.com/x/pkg",
		Functions: []*covtree.FunctionNode{
			{
				File: "github.com/x/pkg/file.go",
				Name: "Login",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 10, EndLine: 12, Count: 3, Covered: true},
					{StartLine: 14, EndLine: 16, Count: 0, Covered: false},
				},
			},
			{
				File: "github.com/x/pkg/file.go",
				Name: "Logout",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 11, EndLine: 13, Count: 5, Covered: true},
				},
			},
		},
	}

	counts := collectLineCounts(tree, "github.com/x/pkg/file.go")

	tests := []struct {
		line uint32
		want uint32
		ok   bool
	}{
		{10, 3, true},
		{11, 5, true},  // max of 3 (Login) and 5 (Logout)
		{12, 5, true},  // max of 3 (Login) and 5 (Logout)
		{13, 5, true},  // Logout only
		{14, 0, true},  // uncovered
		{15, 0, true},
		{16, 0, true},
		{9, 0, false},  // not in any block
		{17, 0, false},
	}

	for _, tt := range tests {
		got, ok := counts[tt.line]
		if ok != tt.ok {
			t.Errorf("line %d: present = %v, want %v", tt.line, ok, tt.ok)
			continue
		}
		if ok && got != tt.want {
			t.Errorf("line %d: count = %d, want %d", tt.line, got, tt.want)
		}
	}
}

func TestCollectLineCountsNoMatch(t *testing.T) {
	tree := covtree.NewCoverageTree()
	tree.Packages["github.com/x/pkg"] = &covtree.PackageNode{
		ImportPath: "github.com/x/pkg",
		Functions: []*covtree.FunctionNode{
			{
				File: "github.com/x/pkg/other.go",
				Name: "Other",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 1, EndLine: 5, Count: 1, Covered: true},
				},
			},
		},
	}

	counts := collectLineCounts(tree, "github.com/x/pkg/missing.go")
	if len(counts) != 0 {
		t.Errorf("expected empty counts for missing file, got %d entries", len(counts))
	}
}

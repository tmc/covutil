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

func TestRenderHTMLReport(t *testing.T) {
	tree := covtree.NewCoverageTree()
	tree.Packages["github.com/example/pkg"] = &covtree.PackageNode{
		ImportPath:   "github.com/example/pkg",
		Name:         "pkg",
		TotalLines:   10,
		CoveredLines: 7,
		CoverageRate: 0.7,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "Foo",
				File:         "github.com/example/pkg/foo.go",
				TotalLines:   10,
				CoveredLines: 7,
				CoverageRate: 0.7,
			},
		},
	}

	var buf bytes.Buffer
	if err := renderHTMLReport(&buf, tree); err != nil {
		t.Fatalf("renderHTMLReport failed: %v", err)
	}
	got := buf.String()

	// Verify .Summary.CoverageRate rendered the medium color (#fb8500) and percentage.
	if !strings.Contains(got, "#fb8500") {
		t.Errorf("expected medium coverage color #fb8500 in HTML output")
	}
	if !strings.Contains(got, "70.0%") {
		t.Errorf("expected 70.0%% summary coverage in HTML output")
	}

	// Verify packagesData is embedded as a JS array, not a JSON-quoted string.
	if strings.Contains(got, `const packagesData = "`) {
		t.Errorf("packagesData was emitted as a quoted string instead of a JS array")
	}
	if !strings.Contains(got, `const packagesData = [{`) {
		t.Errorf("expected packagesData to be a JS array literal")
	}

	// Verify XSS escaping helper, 1-click toggle, and maxCov=0 isNaN fix.
	for _, want := range []string{
		"function escapeHTML(",
		"escapeHTML(pkg.ImportPath)",
		"escapeHTML(fn.Name)",
		"getComputedStyle(content).display === 'none'",
		"isNaN(maxVal)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("HTML output missing %q", want)
		}
	}
}

func TestRenderHTMLReportEmpty(t *testing.T) {
	tree := covtree.NewCoverageTree()
	var buf bytes.Buffer
	if err := renderHTMLReport(&buf, tree); err != nil {
		t.Fatalf("renderHTMLReport(empty) failed: %v", err)
	}
	if !strings.Contains(buf.String(), "const packagesData = [];") {
		t.Errorf("expected empty packagesData array literal in HTML output")
	}
}

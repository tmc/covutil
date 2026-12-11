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

func TestWritePercentReportAlignmentAndTotal(t *testing.T) {
	tree := covtree.NewCoverageTree()
	tree.Packages["example.com/short"] = &covtree.PackageNode{
		ImportPath:   "example.com/short",
		TotalLines:   10,
		CoveredLines: 10,
		CoverageRate: 1.0,
	}
	tree.Packages["example.com/much/longer/package/path"] = &covtree.PackageNode{
		ImportPath:   "example.com/much/longer/package/path",
		TotalLines:   10,
		CoveredLines: 5,
		CoverageRate: 0.5,
	}

	var buf bytes.Buffer
	if err := writePercentReport(&buf, tree); err != nil {
		t.Fatalf("writePercentReport failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3:\n%s", len(lines), buf.String())
	}

	// Verify tabwriter aligns the "coverage:" column identically across all lines.
	col := strings.Index(lines[0], "coverage:")
	if col < 0 {
		t.Fatalf("missing 'coverage:' in line 0: %q", lines[0])
	}
	for i, line := range lines {
		if idx := strings.Index(line, "coverage:"); idx != col {
			t.Errorf("line %d 'coverage:' starts at col %d, want %d: %q", i, idx, col, line)
		}
	}

	if !strings.HasPrefix(lines[2], "total:") || !strings.Contains(lines[2], "75.0%") {
		t.Errorf("expected total line with 75.0%%, got %q", lines[2])
	}
}

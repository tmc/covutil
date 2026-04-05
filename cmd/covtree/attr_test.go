// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"testing"
)

func TestAttrClassifyLine(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		inFileBody bool
		want       string
	}{
		{"blank", "", false, "blank"},
		{"blank whitespace", "   ", false, "blank"},
		{"comment", "# this is a comment", false, "comment"},
		{"command exec", "exec myapp login", false, "command"},
		{"condition", "[!exec:myapp] skip", false, "condition"},
		{"file header", "-- go.mod --", false, "file-header"},
		{"file content after header", "module test", true, "file-content"},
		{"blank in file body", "", true, "blank"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := attrClassifyLine(tt.line, tt.inFileBody)
			if got != tt.want {
				t.Errorf("attrClassifyLine(%q, %v) = %q, want %q", tt.line, tt.inFileBody, got, tt.want)
			}
		})
	}
}

func TestAttrParseScriptLines(t *testing.T) {
	script := `# Setup
exec myapp init
exec myapp login admin

-- go.mod --
module test
`
	lines := attrParseScriptLines([]byte(script))

	if len(lines) != 6 {
		t.Fatalf("got %d lines, want 6", len(lines))
	}

	expected := []struct {
		kind     string
		executed bool
	}{
		{"comment", false},
		{"command", true},
		{"command", true},
		{"blank", false},
		{"file-header", false},
		{"file-content", false},
	}

	for i, want := range expected {
		if lines[i].kind != want.kind {
			t.Errorf("line %d: kind = %q, want %q", i+1, lines[i].kind, want.kind)
		}
		if lines[i].executed != want.executed {
			t.Errorf("line %d: executed = %v, want %v", i+1, lines[i].executed, want.executed)
		}
		if lines[i].number != i+1 {
			t.Errorf("line %d: number = %d, want %d", i+1, lines[i].number, i+1)
		}
	}
}

func TestFormatAttrCoverage(t *testing.T) {
	orig := noColor
	defer func() { noColor = orig }()
	noColor = true

	tests := []struct {
		name     string
		coverage []attrPackageCoverage
		want     string
	}{
		{"empty", nil, ""},
		{"single package", []attrPackageCoverage{
			{importPath: "github.com/x/auth", coverageRate: 0.667},
		}, "-> auth: 66.7%"},
		{"multiple packages", []attrPackageCoverage{
			{importPath: "github.com/x/auth", coverageRate: 0.667},
			{importPath: "github.com/x/session", coverageRate: 1.0},
		}, "-> auth: 66.7%, session: 100.0%"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := formatAttrCoverage(tt.coverage)
			if got != tt.want {
				t.Errorf("formatAttrCoverage() = %q, want %q", got, tt.want)
			}
		})
	}
}

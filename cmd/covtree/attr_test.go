// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"slices"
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

func TestParseCmdDirIndex(t *testing.T) {
	tests := []struct {
		name   string
		want   int
		wantOK bool
	}{
		{"cmd-0", 0, true},
		{"cmd-12", 12, true},
		{"cmd--1", 0, false},
		{"cmd-", 0, false},
		{"cmd-1a", 0, false},
		{"other-0", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseCmdDirIndex(tt.name)
		if ok != tt.wantOK || got != tt.want {
			t.Errorf("parseCmdDirIndex(%q) = (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestAttrParseScriptCommand(t *testing.T) {
	tests := []struct {
		line string
		want []string
	}{
		{"exec myapp login", []string{"exec", "myapp", "login"}},
		{"! exec false", []string{"exec", "false"}},
		{"[linux] exec myapp run & # bg", []string{"exec", "myapp", "run"}},
		{"exec echo 'hello ''world'''", []string{"exec", "echo", "hello 'world'"}},
	}
	for _, tt := range tests {
		got := attrParseScriptCommand(tt.line)
		if !slices.Equal(got, tt.want) {
			t.Errorf("attrParseScriptCommand(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestAttrLoadPerCommandCoverageManifestAndNegativeDir(t *testing.T) {
	script := `# demo
! exec false
[unix] exec myapp ok
exec myapp second
`
	lines := attrParseScriptLines([]byte(script))
	coverDir := t.TempDir()

	// Create malformed cmd--1 directory: must not panic.
	if err := os.MkdirAll(filepath.Join(coverDir, "cmd--1"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create cmd-0 with manifest matching "! exec false" (pod_status absent).
	cmd0 := filepath.Join(coverDir, "cmd-0")
	if err := os.MkdirAll(cmd0, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cmd0, "manifest.json"), []byte(`{"index":0,"cmd":"exec","args":["false"],"exit_code":1,"pod_status":"absent"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create cmd-1 with manifest matching "[unix] exec myapp ok".
	cmd1 := filepath.Join(coverDir, "cmd-1")
	if err := os.MkdirAll(cmd1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cmd1, "manifest.json"), []byte(`{"index":1,"cmd":"exec","args":["myapp","ok"],"exit_code":0,"pod_status":"ok"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Should not panic on cmd--1 or absent pods.
	attrLoadPerCommandCoverage(lines, coverDir)
}

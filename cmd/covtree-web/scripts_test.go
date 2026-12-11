package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClassifyLine(t *testing.T) {
	tests := []struct {
		line       string
		inFileBody bool
		want       string
	}{
		{"# this is a comment", false, "comment"},
		{"exec go test ./...", false, "command"},
		{"stdout 'PASS'", false, "command"},
		{"! exec false", false, "command"},
		{"[short] skip", false, "condition"},
		{"[!exec:git] skip", false, "condition"},
		{"-- go.mod --", false, "file-header"},
		{"-- src/main.go --", false, "file-header"},
		{"", false, "blank"},
		{"   ", false, "blank"},
		{"module example.com", true, "file-content"}, // file body content
		{"package main", true, "file-content"},        // file body content
		{"-- next.go --", true, "file-header"},    // file-header even in body
		{"", true, "blank"},                       // blank even in body
	}
	for _, tt := range tests {
		got := classifyLine(tt.line, tt.inFileBody)
		if got != tt.want {
			t.Errorf("classifyLine(%q, %v) = %q, want %q", tt.line, tt.inFileBody, got, tt.want)
		}
	}
}

func TestParseScriptLines(t *testing.T) {
	input := `# Test script
exec go test ./...
stdout 'PASS'

-- go.mod --
module example.com

go 1.21
-- main.go --
package main
`
	lines, err := parseScriptLines([]byte(input))
	if err != nil {
		t.Fatalf("parseScriptLines: %v", err)
	}
	if len(lines) != 10 {
		t.Fatalf("got %d lines, want 10", len(lines))
	}

	wantKinds := []string{
		"comment",     // # Test script
		"command",     // exec go test ./...
		"command",     // stdout 'PASS'
		"blank",       // empty line
		"file-header", // -- go.mod --
		"file-content", // module example.com (file body)
		"blank",        // empty line
		"file-content", // go 1.21 (file body)
		"file-header",  // -- main.go --
		"file-content", // package main (file body)
	}
	for i, want := range wantKinds {
		if lines[i].Kind != want {
			t.Errorf("line %d: kind = %q, want %q (text: %q)", i+1, lines[i].Kind, want, lines[i].Text)
		}
		if lines[i].Number != i+1 {
			t.Errorf("line %d: number = %d, want %d", i+1, lines[i].Number, i+1)
		}
	}

	// Command and condition lines should be marked executed.
	if !lines[1].Executed {
		t.Error("exec line should be executed")
	}
	// Comment lines should not.
	if lines[0].Executed {
		t.Error("comment line should not be executed")
	}
}

func TestLoadScripts(t *testing.T) {
	dir := t.TempDir()

	content := `# simple test
exec echo hello
stdout 'hello'
-- file.txt --
hello
`
	if err := os.WriteFile(filepath.Join(dir, "hello.txtar"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	scripts, err := loadScripts(filepath.Join(dir, "*.txtar"), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(scripts) != 1 {
		t.Fatalf("got %d scripts, want 1", len(scripts))
	}

	info, ok := scripts["hello"]
	if !ok {
		t.Fatal("missing script 'hello'")
	}
	if info.Name != "hello" {
		t.Errorf("name = %q, want %q", info.Name, "hello")
	}
	if len(info.Lines) != 5 {
		t.Errorf("got %d lines, want 5", len(info.Lines))
	}
	if info.Packages != nil {
		t.Errorf("packages should be nil with no tree, got %v", info.Packages)
	}
}

func TestLoadPerCommandCoverageNoCoverDir(t *testing.T) {
	info := &ScriptInfo{
		Name: "test",
		Lines: []ScriptLine{
			{Number: 1, Text: "exec echo hello", Kind: "command"},
		},
		// CoverDir is empty — loadPerCommandCoverage should be a no-op.
	}
	loadPerCommandCoverage(info)
	if info.Lines[0].Coverage != nil {
		t.Error("expected no coverage when CoverDir is empty")
	}
}

func TestLoadPerCommandCoverageNoCmdDirs(t *testing.T) {
	dir := t.TempDir()
	info := &ScriptInfo{
		Name:     "test",
		CoverDir: dir,
		Lines: []ScriptLine{
			{Number: 1, Text: "exec echo hello", Kind: "command"},
		},
	}
	loadPerCommandCoverage(info)
	if info.Lines[0].Coverage != nil {
		t.Error("expected no coverage when no cmd-N dirs exist")
	}
}

func TestLoadPerCommandCoverageEmptyCmdDir(t *testing.T) {
	dir := t.TempDir()
	// Create cmd-0/ with no coverage data inside.
	os.MkdirAll(filepath.Join(dir, "cmd-0"), 0o755)

	info := &ScriptInfo{
		Name:     "test",
		CoverDir: dir,
		Lines: []ScriptLine{
			{Number: 1, Text: "# comment", Kind: "comment"},
			{Number: 2, Text: "exec echo hello", Kind: "command"},
			{Number: 3, Text: "stdout hello", Kind: "command"},
		},
	}
	loadPerCommandCoverage(info)
	// cmd-0 has no valid coverage data, so exec line should remain empty.
	if info.Lines[1].Coverage != nil {
		t.Error("expected no coverage from empty cmd-0 dir")
	}
	// Non-exec command lines should never get coverage.
	if info.Lines[2].Coverage != nil {
		t.Error("non-exec line should not get coverage")
	}
}

func TestLoadScriptsNoMatch(t *testing.T) {
	dir := t.TempDir()
	scripts, err := loadScripts(filepath.Join(dir, "*.txtar"), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(scripts) != 0 {
		t.Errorf("got %d scripts, want 0", len(scripts))
	}
}

func TestParseScriptLinesEmptyAndLong(t *testing.T) {
	lines, err := parseScriptLines(nil)
	if err != nil {
		t.Fatalf("parseScriptLines(nil): %v", err)
	}
	if lines == nil {
		t.Fatal("parseScriptLines(nil) returned nil, want non-nil empty slice")
	}
	data, err := json.Marshal(lines)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "[]" {
		t.Errorf("json.Marshal(empty lines) = %s, want []", data)
	}

	// Line exceeding default 64KB bufio.Scanner limit.
	longLine := "exec echo " + strings.Repeat("x", 100*1024) + "\n"
	lines, err = parseScriptLines([]byte(longLine))
	if err != nil {
		t.Fatalf("parseScriptLines(long line): %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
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
		{"cmd-0-bak", 0, false},
		{"cmd-+1", 0, false},
		{"cmd-", 0, false},
		{"cmd-abc", 0, false},
		{"other", 0, false},
	}
	for _, tt := range tests {
		got, ok := parseCmdDirIndex(tt.name)
		if ok != tt.wantOK || got != tt.want {
			t.Errorf("parseCmdDirIndex(%q) = (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestLoadPerCommandCoverageBadCmdDirsNoPanic(t *testing.T) {
	dir := t.TempDir()
	// Malformed directories that used to panic or over-match with fmt.Sscanf.
	for _, name := range []string{"cmd--1", "cmd-0-bak", "cmd-+0"} {
		if err := os.MkdirAll(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	info := &ScriptInfo{
		Name:     "bad",
		CoverDir: dir,
		Lines: []ScriptLine{
			{Number: 1, Text: "exec echo hi", Kind: "command"},
		},
	}
	loadPerCommandCoverage(info)
	if info.Lines[0].Coverage != nil {
		t.Errorf("expected no coverage from malformed cmd dirs, got %+v", info.Lines[0].Coverage)
	}
}

func TestLoadScriptsSortedPackages(t *testing.T) {
	root := t.TempDir()
	scriptsDir := filepath.Join(root, "scripts")
	covRoot := filepath.Join(root, "cov")
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptsDir, "sorted.txtar"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	writeSyntheticPkgProfile(t, filepath.Join(covRoot, "sorted", "p1"), "example.com/z")
	writeSyntheticPkgProfile(t, filepath.Join(covRoot, "sorted", "p2"), "example.com/a")
	writeSyntheticPkgProfile(t, filepath.Join(covRoot, "sorted", "p3"), "example.com/m")

	scripts, err := loadScripts(filepath.Join(scriptsDir, "*.txtar"), nil, covRoot)
	if err != nil {
		t.Fatal(err)
	}
	info := scripts["sorted"]
	if info == nil {
		t.Fatal("missing script 'sorted'")
	}
	if info.Lines == nil {
		t.Error("0-line script should have non-nil Lines slice")
	}
	want := []string{"example.com/a", "example.com/m", "example.com/z"}
	if !slices.Equal(info.Packages, want) {
		t.Errorf("Packages = %v, want sorted %v", info.Packages, want)
	}
}

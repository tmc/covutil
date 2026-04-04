package main

import (
	"os"
	"path/filepath"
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
	lines := parseScriptLines([]byte(input))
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

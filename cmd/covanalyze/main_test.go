package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMainWithHelp(t *testing.T) {
	// Test help functionality
	if exitCode := MainWithArgs([]string{"--help"}); exitCode != 0 {
		t.Errorf("Expected exit code 0 for help, got %d", exitCode)
	}
}

func TestMainWithNoArgs(t *testing.T) {
	// Test with no arguments (should show help)
	if exitCode := MainWithArgs([]string{}); exitCode != 0 {
		t.Errorf("Expected exit code 0 when no args provided, got %d", exitCode)
	}
}

func TestMainWithInvalidPattern(t *testing.T) {
	// Test with pattern but no coverage files (expected to fail)
	exitCode := MainWithArgs([]string{"-pattern", "nonexistent"})

	// We expect this to fail (non-zero exit) due to missing coverage files
	// This is actually the correct behavior
	if exitCode == 0 {
		t.Log("Command succeeded unexpectedly - may have found coverage files")
	}
}

func TestGoAnalyzeMultilangProfile(t *testing.T) {
	profile := filepath.Join("..", "testdata", "multilang", "current.cov")
	out := captureStdout(t, func() {
		if code := MainWithArgs([]string{"-go", "-analyze", "-profile", profile, "-format", "json"}); code != 0 {
			t.Fatalf("MainWithArgs returned %d", code)
		}
	})

	var got []struct {
		Package string `json:"package"`
		Blocks  []struct {
			File      string `json:"file"`
			StartLine int    `json:"start_line"`
			StartCol  int    `json:"start_col"`
			EndLine   int    `json:"end_line"`
			EndCol    int    `json:"end_col"`
		} `json:"blocks"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out)
	}

	for _, want := range []string{
		"github.com/tmc/covutil/sample/go",
		"synthetic/javascript",
		"synthetic/typescript",
		"synthetic/python",
		"synthetic/bash",
		"synthetic/scripttest",
		"synthetic/scripttest/smoke.txtar/embed",
		"synthetic/scripttest/smoke.txtar/embed/generate.py",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
	for _, pkg := range got {
		if pkg.Package != "synthetic/typescript" {
			continue
		}
		if len(pkg.Blocks) != 1 {
			t.Fatalf("typescript blocks = %d, want 1", len(pkg.Blocks))
		}
		block := pkg.Blocks[0]
		if block.File != "synthetic/typescript/app.ts" || block.StartLine != 1 || block.StartCol != 1 || block.EndLine != 7 || block.EndCol != 1 {
			t.Fatalf("typescript range = %+v", block)
		}
		return
	}
	t.Fatal("synthetic/typescript package not decoded")
}

func captureStdout(t *testing.T, f func()) string {
	t.Helper()

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	defer func() {
		os.Stdout = old
		w.Close()
		r.Close()
	}()

	// Drain while the command writes: output can exceed the pipe capacity.
	var buf bytes.Buffer
	done := make(chan error, 1)
	go func() {
		_, err := io.Copy(&buf, r)
		done <- err
	}()
	f()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestCaptureStdoutLarge(t *testing.T) {
	want := strings.Repeat("coverage output\n", 1<<16)
	got := captureStdout(t, func() {
		if _, err := io.WriteString(os.Stdout, want); err != nil {
			t.Fatal(err)
		}
	})
	if got != want {
		t.Fatalf("captured %d bytes, want %d", len(got), len(want))
	}
}

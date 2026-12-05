package main

import (
	"bytes"
	"io"
	"io/ioutil"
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

func TestMainWithMissingFiles(t *testing.T) {
	// Test with non-existent files
	args := []string{"-legacy", "nonexistent.cov", "-scripttest", "nonexistent2.cov"}

	// Should return non-zero exit code due to missing files
	if exitCode := MainWithArgs(args); exitCode == 0 {
		t.Error("Expected non-zero exit code for missing files")
	}
}

func TestMainWithValidFiles(t *testing.T) {
	// Create temporary coverage files for testing
	tmpDir, err := ioutil.TempDir("", "covcompare-test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create mock coverage files
	legacyFile := filepath.Join(tmpDir, "legacy.cov")
	scripttestFile := filepath.Join(tmpDir, "scripttest.cov")

	// Simple coverage file format
	coverageContent := `mode: set
example.go:1.1,1.10 1 1
example.go:2.1,2.20 1 0
`

	if err := ioutil.WriteFile(legacyFile, []byte(coverageContent), 0644); err != nil {
		t.Fatalf("Failed to write legacy file: %v", err)
	}

	if err := ioutil.WriteFile(scripttestFile, []byte(coverageContent), 0644); err != nil {
		t.Fatalf("Failed to write scripttest file: %v", err)
	}

	// Test with valid files
	diffDir := filepath.Join(tmpDir, "diff")
	args := []string{
		"-legacy", legacyFile,
		"-scripttest", scripttestFile,
		"-diff-dir", diffDir,
		"-verbose",
	}

	exitCode := MainWithArgs(args)
	if exitCode != 0 {
		t.Fatalf("MainWithArgs returned %d", exitCode)
	}

	// Check that diff directory was created
	if _, err := os.Stat(diffDir); os.IsNotExist(err) {
		t.Error("Diff directory was not created")
	}

	t.Logf("Command exited with code: %d", exitCode)
}

func TestCompareMultilangProfiles(t *testing.T) {
	tmpDir := t.TempDir()
	base := filepath.Join("..", "testdata", "multilang", "base.cov")
	current := filepath.Join("..", "testdata", "multilang", "current.cov")

	out := captureStdout(t, func() {
		code := MainWithArgs([]string{
			"-legacy", base,
			"-scripttest", current,
			"-diff-dir", filepath.Join(tmpDir, "diff"),
		})
		if code != 0 {
			t.Fatalf("MainWithArgs returned %d", code)
		}
	})

	for _, want := range []string{
		"github.com/tmc/covutil/sample/go",
		"synthetic/javascript",
		"synthetic/typescript",
		"synthetic/python",
		"synthetic/bash",
		"synthetic/scripttest",
		"synthetic/typescript/app.ts:1.1,7.1",
		"synthetic/scripttest/smoke.txtar/embed/generate.py:1.1,4.1",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %q:\n%s", want, out)
		}
	}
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

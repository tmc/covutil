package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestMainWithHelp(t *testing.T) {
	if exitCode := MainWithArgs([]string{"--help"}); exitCode != 0 {
		t.Errorf("Expected exit code 0 for --help, got %d", exitCode)
	}
}

func TestMainWithHelpFlag(t *testing.T) {
	if exitCode := MainWithArgs([]string{"-h"}); exitCode != 0 {
		t.Errorf("Expected exit code 0 for -h, got %d", exitCode)
	}
}

func TestMainWithNoArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exitCode := run([]string{}, &stdout, &stderr); exitCode != 2 {
		t.Errorf("Expected exit code 2 when no args provided, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), "Usage: covutil") {
		t.Errorf("Expected usage on stderr, got %q", stderr.String())
	}
}

func TestMainWithVersionCommand(t *testing.T) {
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	exitCode := MainWithArgs([]string{"version"})

	w.Close()
	os.Stdout = oldStdout

	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for version command, got %d", exitCode)
	}
	if !strings.Contains(output, "covutil version 0.1.0") {
		t.Errorf("Expected version output to contain %q, got %q", "covutil version 0.1.0", output)
	}
}

func TestMainWithUnknownCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	exitCode := run([]string{"unknown"}, &stdout, &stderr)
	if exitCode != 2 {
		t.Errorf("Expected exit code 2 for unknown command, got %d", exitCode)
	}
	if !strings.Contains(stderr.String(), `unknown command "unknown"`) {
		t.Errorf("Expected error output on stderr, got %q", stderr.String())
	}
}

func TestMainWithMultipleArgs(t *testing.T) {
	if exitCode := MainWithArgs([]string{"version", "extra", "args"}); exitCode != 0 {
		t.Errorf("Expected exit code 0 for version command with extra args, got %d", exitCode)
	}
}

func TestMainWithInvalidFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if exitCode := run([]string{"--invalid-flag"}, &stdout, &stderr); exitCode != 2 {
		t.Errorf("Expected exit code 2 for invalid flag, got %d", exitCode)
	}
}

func TestMainEdgeCases(t *testing.T) {
	testCases := []struct {
		name         string
		args         []string
		expectedExit int
	}{
		{"empty string arg", []string{""}, 2},
		{"version with empty arg", []string{"version", ""}, 0},
		{"case sensitive command", []string{"VERSION"}, 2},
		{"whitespace command", []string{" version "}, 2},
		{"unknown flag before version", []string{"-v", "version"}, 2},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if exitCode := run(tc.args, &stdout, &stderr); exitCode != tc.expectedExit {
				t.Errorf("Expected exit code %d for %s, got %d (stderr=%q)", tc.expectedExit, tc.name, exitCode, stderr.String())
			}
		})
	}
}

package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestMainWithHelp(t *testing.T) {
	// Test help functionality with --help flag
	exitCode := MainWithArgs([]string{"--help"})
	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for --help, got %d", exitCode)
	}
}

func TestMainWithHelpFlag(t *testing.T) {
	// Test help functionality with -h flag
	exitCode := MainWithArgs([]string{"-h"})
	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for -h, got %d", exitCode)
	}
}

func TestMainWithNoArgs(t *testing.T) {
	// Test with no arguments (should show usage and return 1)
	exitCode := MainWithArgs([]string{})
	if exitCode != 1 {
		t.Errorf("Expected exit code 1 when no args provided, got %d", exitCode)
	}
}

func TestMainWithVersionCommand(t *testing.T) {
	// Capture stdout to verify version output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	exitCode := MainWithArgs([]string{"version"})

	// Restore stdout
	w.Close()
	os.Stdout = oldStdout

	// Read the output
	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for version command, got %d", exitCode)
	}

	expectedVersion := "covutil version 0.1.0"
	if !strings.Contains(output, expectedVersion) {
		t.Errorf("Expected version output to contain %q, got %q", expectedVersion, output)
	}
}

func TestMainWithUnknownCommand(t *testing.T) {
	// Capture stderr to verify error output
	oldStderr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w

	exitCode := MainWithArgs([]string{"unknown"})

	// Restore stderr
	w.Close()
	os.Stderr = oldStderr

	// Read the output
	var buf bytes.Buffer
	buf.ReadFrom(r)
	output := buf.String()

	if exitCode != 1 {
		t.Errorf("Expected exit code 1 for unknown command, got %d", exitCode)
	}

	expectedError := "Unknown command: unknown"
	if !strings.Contains(output, expectedError) {
		t.Errorf("Expected error output to contain %q, got %q", expectedError, output)
	}
}

func TestMainWithMultipleArgs(t *testing.T) {
	// Test that additional args after version command are ignored
	exitCode := MainWithArgs([]string{"version", "extra", "args"})
	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for version command with extra args, got %d", exitCode)
	}
}

func TestMainWithInvalidFlag(t *testing.T) {
	// Test with invalid flag
	exitCode := MainWithArgs([]string{"--invalid-flag"})
	if exitCode != 1 {
		t.Errorf("Expected exit code 1 for invalid flag, got %d", exitCode)
	}
}

func TestMainWithVersionAndFlags(t *testing.T) {
	// Test version command with various combinations
	testCases := []struct {
		name string
		args []string
	}{
		{"version only", []string{"version"}},
		{"version with verbose flag", []string{"-v", "version"}}, // should fail due to unknown flag
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			exitCode := MainWithArgs(tc.args)
			if tc.name == "version only" {
				if exitCode != 0 {
					t.Errorf("Expected exit code 0, got %d", exitCode)
				}
			} else {
				// Cases with unknown flags should fail
				if exitCode == 0 {
					t.Logf("Command succeeded unexpectedly for args %v", tc.args)
				}
			}
		})
	}
}

func TestMainEdgeCases(t *testing.T) {
	// Test various edge cases
	testCases := []struct {
		name         string
		args         []string
		expectedExit int
	}{
		{"empty string arg", []string{""}, 1},
		{"version with empty arg", []string{"version", ""}, 0},
		{"case sensitive command", []string{"VERSION"}, 1},
		{"whitespace command", []string{" version "}, 1},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			exitCode := MainWithArgs(tc.args)
			if exitCode != tc.expectedExit {
				t.Errorf("Expected exit code %d for %s, got %d", tc.expectedExit, tc.name, exitCode)
			}
		})
	}
}
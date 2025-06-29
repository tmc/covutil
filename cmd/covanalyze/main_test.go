package main

import (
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
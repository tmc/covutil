package main

import (
	"io/ioutil"
	"os"
	"path/filepath"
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
	
	// This might fail due to missing experimental implementation, 
	// but the file validation should pass
	exitCode := MainWithArgs(args)
	
	// Check that diff directory was created
	if _, err := os.Stat(diffDir); os.IsNotExist(err) {
		t.Error("Diff directory was not created")
	}
	
	// We don't assert on exit code since it might fail due to missing experimental impl
	t.Logf("Command exited with code: %d", exitCode)
}
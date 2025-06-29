package main

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestMainWithHelp(t *testing.T) {
	// Test help functionality
	exitCode := MainWithArgs([]string{"--help"})
	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for --help, got %d", exitCode)
	}
}

func TestMainWithHelpFlag(t *testing.T) {
	// Test help functionality with -help flag
	exitCode := MainWithArgs([]string{"-help"})
	if exitCode != 0 {
		t.Errorf("Expected exit code 0 for -help, got %d", exitCode)
	}
}

func TestMainWithDefaultArgs(t *testing.T) {
	// Create a temporary directory to work in
	tmpDir, err := ioutil.TempDir("", "go-test-cover-all-test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Change to temp directory for test
	oldPwd, _ := os.Getwd()
	defer os.Chdir(oldPwd)
	os.Chdir(tmpDir)

	// Create a minimal go.mod file
	goMod := `module test
go 1.21
`
	if err := ioutil.WriteFile("go.mod", []byte(goMod), 0644); err != nil {
		t.Fatalf("Failed to create go.mod: %v", err)
	}

	// Create a minimal go file to make it a valid Go module
	goFile := `package main

func main() {
	// test
}
`
	if err := ioutil.WriteFile("main.go", []byte(goFile), 0644); err != nil {
		t.Fatalf("Failed to create main.go: %v", err)
	}

	// Test with default arguments
	exitCode := MainWithArgs([]string{})
	
	// Command should complete, might return 0 or non-zero depending on test execution
	t.Logf("Command exited with code: %d", exitCode)
	
	// Check that coverage directory was created
	if _, err := os.Stat(".coverage"); os.IsNotExist(err) {
		t.Error("Coverage directory was not created")
	}
}

func TestMainWithInvalidFlags(t *testing.T) {
	// Test invalid flag
	exitCode := MainWithArgs([]string{"-invalid"})
	if exitCode != 1 {
		t.Errorf("Expected exit code 1 for invalid flag, got %d", exitCode)
	}
}

func TestMainWithInvalidRegexp(t *testing.T) {
	// Test with invalid include regexp
	args := []string{"-include", "[invalid"}
	
	exitCode := MainWithArgs(args)
	if exitCode != 1 {
		t.Errorf("Expected exit code 1 for invalid regexp, got %d", exitCode)
	}
}

func TestFindGoModules(t *testing.T) {
	// Test the findGoModules function directly
	tmpDir, err := ioutil.TempDir("", "findgomodules-test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a go.mod file
	goModPath := filepath.Join(tmpDir, "go.mod")
	goMod := `module testmod
go 1.21
`
	if err := ioutil.WriteFile(goModPath, []byte(goMod), 0644); err != nil {
		t.Fatalf("Failed to create go.mod: %v", err)
	}

	// Create a go file
	goFile := `package main

func main() {}
`
	if err := ioutil.WriteFile(filepath.Join(tmpDir, "main.go"), []byte(goFile), 0644); err != nil {
		t.Fatalf("Failed to create main.go: %v", err)
	}

	modules, err := findGoModules(tmpDir)
	if err != nil {
		t.Fatalf("findGoModules failed: %v", err)
	}

	if len(modules) == 0 {
		t.Error("Expected to find at least one module")
	}

	// Check if our go.mod is in the results
	found := false
	for _, mod := range modules {
		if mod == goModPath {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Expected to find %s in modules: %v", goModPath, modules)
	}
}

func TestRegexpCompilation(t *testing.T) {
	// Test various regexp patterns that might be used
	testPatterns := []struct {
		pattern string
		valid   bool
	}{
		{".", true},
		{"^cmd/", true},
		{"^(cmd/|exp/)", true},
		{".*", true},
		{"[invalid", false},
		{"*", false}, // invalid regexp, though valid glob
	}

	for _, tp := range testPatterns {
		t.Run(tp.pattern, func(t *testing.T) {
			_, err := regexp.Compile(tp.pattern)
			if tp.valid && err != nil {
				t.Errorf("Expected pattern %q to be valid, got error: %v", tp.pattern, err)
			}
			if !tp.valid && err == nil {
				t.Errorf("Expected pattern %q to be invalid, but it compiled successfully", tp.pattern)
			}
		})
	}
}

func TestCalculateTotalCoverage(t *testing.T) {
	// Test calculateTotalCoverage function with sample output
	testOutput := `github.com/tmc/covutil coverage: 20.2% of statements
github.com/tmc/covutil/cmd/covtree coverage: 45.5% of statements
github.com/tmc/covutil/internal coverage: 80.0% of statements`

	coverage := calculateTotalCoverage(testOutput, "/tmp/nonexistent")
	
	// Should calculate average: (20.2 + 45.5 + 80.0) / 3 = 48.56...
	expectedMin := 48.0
	expectedMax := 49.0
	
	if coverage < expectedMin || coverage > expectedMax {
		t.Errorf("Expected coverage between %.1f and %.1f, got %.1f", expectedMin, expectedMax, coverage)
	}
}

func TestHasGoFiles(t *testing.T) {
	// Test hasGoFiles function
	tmpDir, err := ioutil.TempDir("", "hasgofiles-test")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// Test with no Go files
	if hasGoFiles(tmpDir) {
		t.Error("Expected hasGoFiles to return false for empty directory")
	}

	// Create a Go file
	goFile := filepath.Join(tmpDir, "test.go")
	if err := ioutil.WriteFile(goFile, []byte("package main"), 0644); err != nil {
		t.Fatalf("Failed to create go file: %v", err)
	}

	if !hasGoFiles(tmpDir) {
		t.Error("Expected hasGoFiles to return true with Go file present")
	}

	// Test that it ignores test files
	os.Remove(goFile)
	testFile := filepath.Join(tmpDir, "test_test.go")
	if err := ioutil.WriteFile(testFile, []byte("package main"), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	if hasGoFiles(tmpDir) {
		t.Error("Expected hasGoFiles to return false with only test files")
	}
}
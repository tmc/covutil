package covcompare

import (
	"os"
	"regexp"
	"testing"
)

func TestMain(t *testing.T) {
	// Test help flag
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"covcompare", "-help"}
	result := Main()
	if result != 0 {
		t.Errorf("Expected Main() to return 0 for help, got %d", result)
	}
}

func TestCompareCoverage(t *testing.T) {
	// Test with non-existent files (should attempt to generate them and fail)
	result := compareCoverage("nonexistent1.covtxt", "nonexistent2.covtxt", "/tmp/test-diff")
	if result == 0 {
		t.Error("Expected compareCoverage to fail with non-existent files")
	}
}

func TestExtractFunctionCoverage(t *testing.T) {
	tests := []struct {
		name          string
		coverageFile  string
		expectError   bool
	}{
		{
			name:         "non-existent file",
			coverageFile: "nonexistent.covtxt",
			expectError:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := extractFunctionCoverage(tt.coverageFile, "/tmp/test-output.txt")
			if tt.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tt.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

func TestExtractFullyCovered(t *testing.T) {
	// Create a temporary test file with sample function coverage data
	tmpFile := "/tmp/test-func-coverage.txt"
	if err := writeLines(tmpFile, []string{
		"github.com/example/pkg:12:	TestFunction	100.0%",
		"github.com/example/pkg:15:	AnotherFunc	50.0%",
		"github.com/example/pkg:20:	FullyCovered	100.0%",
		"github.com/example/pkg:25:	PartialFunc	75.5%",
	}); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}
	defer os.Remove(tmpFile)

	outputFile := "/tmp/test-fully-covered.txt"
	defer os.Remove(outputFile)

	err := extractFullyCovered(tmpFile, outputFile)
	if err != nil {
		t.Fatalf("extractFullyCovered failed: %v", err)
	}

	// Read the output and verify only 100% covered functions are included
	lines, err := readLines(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}

	if len(lines) != 2 {
		t.Errorf("Expected 2 fully covered functions, got %d", len(lines))
	}

	for _, line := range lines {
		if !regexp.MustCompile(`100\.0%`).MatchString(line) {
			t.Errorf("Expected line to contain 100.0%%, got: %s", line)
		}
	}
}

func TestFindMissingFunctions(t *testing.T) {
	// Create test files
	legacyFile := "/tmp/test-legacy.txt"
	scripttestFile := "/tmp/test-scripttest.txt"
	
	defer os.Remove(legacyFile)
	defer os.Remove(scripttestFile)

	legacyLines := []string{
		"github.com/example/pkg:12:	FuncA	100.0%",
		"github.com/example/pkg:15:	FuncB	75.0%",
		"github.com/example/pkg:20:	FuncC	50.0%",
	}
	
	scripttestLines := []string{
		"github.com/example/pkg:12:	FuncA	100.0%",
		"github.com/example/pkg:20:	FuncC	50.0%", // FuncB is missing
	}

	if err := writeLines(legacyFile, legacyLines); err != nil {
		t.Fatalf("Failed to create legacy test file: %v", err)
	}
	
	if err := writeLines(scripttestFile, scripttestLines); err != nil {
		t.Fatalf("Failed to create scripttest test file: %v", err)
	}

	// Test findMissingFunctions
	err := findMissingFunctions(legacyFile, scripttestFile)
	if err != nil {
		t.Errorf("findMissingFunctions failed: %v", err)
	}
	// Note: This function prints to stdout, so we can't easily verify output in this test
}

func TestParseFunctionCoverage(t *testing.T) {
	// Create test file with function coverage data
	testFile := "/tmp/test-parse-coverage.txt"
	defer os.Remove(testFile)

	testLines := []string{
		"github.com/example/pkg:12:	TestFunction	100.0%",
		"github.com/example/pkg:15:	AnotherFunc	50.0%",
		"invalid line without proper format",
		"github.com/example/pkg:20:	FullyCovered	100.0%",
	}

	if err := writeLines(testFile, testLines); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	result, err := parseFunctionCoverage(testFile)
	if err != nil {
		t.Fatalf("parseFunctionCoverage failed: %v", err)
	}

	// Should parse valid lines and skip invalid ones
	expectedFunctions := 3 // Three valid lines
	if len(result) != expectedFunctions {
		t.Errorf("Expected %d functions, got %d", expectedFunctions, len(result))
	}

	// Check specific function
	key := "github.com/example/pkg:12:TestFunction"
	if funcCov, exists := result[key]; exists {
		if funcCov.Function != "TestFunction" {
			t.Errorf("Expected function name 'TestFunction', got '%s'", funcCov.Function)
		}
		if funcCov.Percentage != 100.0 {
			t.Errorf("Expected percentage 100.0, got %f", funcCov.Percentage)
		}
	} else {
		t.Errorf("Expected to find function with key '%s'", key)
	}
}

func TestCompareCoveragePercentages(t *testing.T) {
	// Create test files
	legacyFile := "/tmp/test-legacy-pct.txt"
	scripttestFile := "/tmp/test-scripttest-pct.txt"
	
	defer os.Remove(legacyFile)
	defer os.Remove(scripttestFile)

	legacyLines := []string{
		"github.com/example/pkg:12:	FuncA	100.0%",
		"github.com/example/pkg:15:	FuncB	75.0%",
		"github.com/example/pkg:20:	FuncC	50.0%",
	}
	
	scripttestLines := []string{
		"github.com/example/pkg:12:	FuncA	80.0%",  // Lower than legacy
		"github.com/example/pkg:15:	FuncB	75.0%",  // Same as legacy
		"github.com/example/pkg:20:	FuncC	60.0%",  // Higher than legacy
	}

	if err := writeLines(legacyFile, legacyLines); err != nil {
		t.Fatalf("Failed to create legacy test file: %v", err)
	}
	
	if err := writeLines(scripttestFile, scripttestLines); err != nil {
		t.Fatalf("Failed to create scripttest test file: %v", err)
	}

	// Test compareCoveragePercentages
	err := compareCoveragePercentages(legacyFile, scripttestFile)
	if err != nil {
		t.Errorf("compareCoveragePercentages failed: %v", err)
	}
	// Note: This function prints to stdout, so we can't easily verify output in this test
}

func TestReadLines(t *testing.T) {
	testFile := "/tmp/test-read-lines.txt"
	defer os.Remove(testFile)

	expectedLines := []string{
		"line 1",
		"line 2",
		"line 3",
	}

	if err := writeLines(testFile, expectedLines); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	lines, err := readLines(testFile)
	if err != nil {
		t.Fatalf("readLines failed: %v", err)
	}

	if len(lines) != len(expectedLines) {
		t.Errorf("Expected %d lines, got %d", len(expectedLines), len(lines))
	}

	for i, line := range lines {
		if line != expectedLines[i] {
			t.Errorf("Line %d: expected '%s', got '%s'", i, expectedLines[i], line)
		}
	}
}

func TestWriteLines(t *testing.T) {
	testFile := "/tmp/test-write-lines.txt"
	defer os.Remove(testFile)

	testLines := []string{
		"test line 1",
		"test line 2",
		"test line 3",
	}

	err := writeLines(testFile, testLines)
	if err != nil {
		t.Fatalf("writeLines failed: %v", err)
	}

	// Verify file was created and has correct content
	if _, err := os.Stat(testFile); os.IsNotExist(err) {
		t.Fatal("File was not created")
	}

	lines, err := readLines(testFile)
	if err != nil {
		t.Fatalf("Failed to read back written file: %v", err)
	}

	if len(lines) != len(testLines) {
		t.Errorf("Expected %d lines, got %d", len(testLines), len(lines))
	}
}

func TestFunctionCoverageStruct(t *testing.T) {
	// Test the FunctionCoverage struct initialization
	fc := FunctionCoverage{
		Function:   "TestFunc",
		Percentage: 85.5,
		Line:       "github.com/example/pkg:10: TestFunc 85.5%",
	}

	if fc.Function != "TestFunc" {
		t.Errorf("Expected Function 'TestFunc', got '%s'", fc.Function)
	}
	if fc.Percentage != 85.5 {
		t.Errorf("Expected Percentage 85.5, got %f", fc.Percentage)
	}
	if fc.Line == "" {
		t.Error("Expected Line to be non-empty")
	}
}
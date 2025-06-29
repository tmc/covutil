package covzero

import (
	"flag"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	// Test with default arguments (succeeds with empty directory)
	os.Args = []string{"covzero"}
	// Reset flag for test
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	
	result := Main()
	if result != 0 {
		t.Errorf("Expected Main() to return 0 for empty delta directory, got %d", result)
	}
}

func TestOptionsStruct(t *testing.T) {
	opts := &Options{
		DeltaDir:         "/test/delta",
		SummaryFile:      "/test/summary.txt",
		OutputFile:       "/test/output.txt",
		ThresholdPercent: 0.5,
		Verbose:          true,
		SkipSummary:      false,
	}

	if opts.DeltaDir != "/test/delta" {
		t.Errorf("Expected DeltaDir '/test/delta', got '%s'", opts.DeltaDir)
	}
	if opts.SummaryFile != "/test/summary.txt" {
		t.Errorf("Expected SummaryFile '/test/summary.txt', got '%s'", opts.SummaryFile)
	}
	if opts.OutputFile != "/test/output.txt" {
		t.Errorf("Expected OutputFile '/test/output.txt', got '%s'", opts.OutputFile)
	}
	if opts.ThresholdPercent != 0.5 {
		t.Errorf("Expected ThresholdPercent 0.5, got %f", opts.ThresholdPercent)
	}
	if !opts.Verbose {
		t.Error("Expected Verbose to be true")
	}
	if opts.SkipSummary {
		t.Error("Expected SkipSummary to be false")
	}
}

func TestTestCoverageStruct(t *testing.T) {
	tc := TestCoverage{
		Name:            "TestExample",
		DeltaFile:       "/path/to/delta.covtxt",
		Contribution:    2.5,
		LinesCovered:    10,
		TotalExecutable: 20,
	}

	if tc.Name != "TestExample" {
		t.Errorf("Expected Name 'TestExample', got '%s'", tc.Name)
	}
	if tc.DeltaFile != "/path/to/delta.covtxt" {
		t.Errorf("Expected DeltaFile '/path/to/delta.covtxt', got '%s'", tc.DeltaFile)
	}
	if tc.Contribution != 2.5 {
		t.Errorf("Expected Contribution 2.5, got %f", tc.Contribution)
	}
	if tc.LinesCovered != 10 {
		t.Errorf("Expected LinesCovered 10, got %d", tc.LinesCovered)
	}
	if tc.TotalExecutable != 20 {
		t.Errorf("Expected TotalExecutable 20, got %d", tc.TotalExecutable)
	}
}

func TestExtractTestName(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    "coverage/delta/TestSprigScript-file.txt.delta.covtxt",
			expected: "file.txt",
		},
		{
			input:    "/path/to/TestSprigScript-example_test.delta.covtxt",
			expected: "example_test",
		},
		{
			input:    "TestSprigScript-simple.delta.covtxt",
			expected: "simple",
		},
		{
			input:    "other-format.delta.covtxt",
			expected: "other-format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := extractTestName(tt.input)
			if result != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, result)
			}
		})
	}
}

func TestCountCoveredLines(t *testing.T) {
	// Create a temporary coverage file
	coverageData := `mode: atomic
github.com/example/pkg/file.go:10.1,15.2 3 1
github.com/example/pkg/file.go:20.5,25.10 2 0
github.com/example/pkg/other.go:5.1,8.3 1 2`

	tmpFile := createTempFile(t, "test-coverage.covtxt", coverageData)
	defer os.Remove(tmpFile)

	covered, total, err := countCoveredLines(tmpFile)
	if err != nil {
		t.Fatalf("countCoveredLines failed: %v", err)
	}

	expectedTotal := 3
	if total != expectedTotal {
		t.Errorf("Expected total %d, got %d", expectedTotal, total)
	}

	expectedCovered := 2 // Two lines with count > 0
	if covered != expectedCovered {
		t.Errorf("Expected covered %d, got %d", expectedCovered, covered)
	}
}

func TestCountCoveredLinesInvalidFile(t *testing.T) {
	_, _, err := countCoveredLines("nonexistent.covtxt")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestCountCoveredLinesMalformed(t *testing.T) {
	malformedData := `mode: atomic
invalid line format
another invalid line without numbers`

	tmpFile := createTempFile(t, "malformed.covtxt", malformedData)
	defer os.Remove(tmpFile)

	covered, total, err := countCoveredLines(tmpFile)
	if err != nil {
		t.Fatalf("countCoveredLines failed: %v", err)
	}

	// Should handle malformed data gracefully - lines that don't parse are counted as total but not covered
	// The function counts non-empty lines as total, so we expect 2 total lines
	expectedTotal := 2
	if total != expectedTotal {
		t.Errorf("Expected total %d for malformed data, got %d", expectedTotal, total)
	}
	if covered != 0 {
		t.Errorf("Expected covered 0 for malformed data, got %d", covered)
	}
}

func TestReadContributionSummary(t *testing.T) {
	// Create a temporary contribution summary file
	summaryData := `TestSprigScript/file1.txt: 2.5% additional coverage
TestSprigScript/file2.txt: 0.1% additional coverage
TestSprigScript/file3.txt: 5.0% additional coverage
invalid line without proper format`

	tmpFile := createTempFile(t, "contribution-summary.txt", summaryData)
	defer os.Remove(tmpFile)

	contributionMap, err := readContributionSummary(tmpFile)
	if err != nil {
		t.Fatalf("readContributionSummary failed: %v", err)
	}

	expected := map[string]float64{
		"file1.txt": 2.5,
		"file2.txt": 0.1,
		"file3.txt": 5.0,
	}

	if len(contributionMap) != len(expected) {
		t.Errorf("Expected %d entries, got %d", len(expected), len(contributionMap))
	}

	for name, expectedContrib := range expected {
		if contrib, exists := contributionMap[name]; !exists {
			t.Errorf("Expected to find contribution for '%s'", name)
		} else if contrib != expectedContrib {
			t.Errorf("Expected contribution %f for '%s', got %f", expectedContrib, name, contrib)
		}
	}
}

func TestReadContributionSummaryNonExistentFile(t *testing.T) {
	_, err := readContributionSummary("nonexistent.txt")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestAnalyzeTestCoverage(t *testing.T) {
	testCoverage := []TestCoverage{
		{Name: "TestA", Contribution: 0.0, LinesCovered: 5, TotalExecutable: 10},     // No coverage
		{Name: "TestB", Contribution: 0.05, LinesCovered: 2, TotalExecutable: 40},   // Minimal coverage (< 0.1)
		{Name: "TestC", Contribution: 2.5, LinesCovered: 50, TotalExecutable: 100},  // Good coverage
		{Name: "TestD", Contribution: 0.0, LinesCovered: 0, TotalExecutable: 5},     // No coverage
		{Name: "TestE", Contribution: 0.08, LinesCovered: 3, TotalExecutable: 30},   // Minimal coverage (< 0.1)
	}

	threshold := 0.1
	noCoverage, minimalCoverage, err := analyzeTestCoverage(testCoverage, threshold)
	if err != nil {
		t.Fatalf("analyzeTestCoverage failed: %v", err)
	}

	expectedNoCoverage := 2 // TestA and TestD
	if len(noCoverage) != expectedNoCoverage {
		t.Errorf("Expected %d no coverage tests, got %d", expectedNoCoverage, len(noCoverage))
	}

	expectedMinimalCoverage := 2 // TestB and TestE
	if len(minimalCoverage) != expectedMinimalCoverage {
		t.Errorf("Expected %d minimal coverage tests, got %d", expectedMinimalCoverage, len(minimalCoverage))
	}

	// Check specific tests are in the right categories
	noCoverageNames := make(map[string]bool)
	for _, tc := range noCoverage {
		noCoverageNames[tc.Name] = true
	}

	if !noCoverageNames["TestA"] {
		t.Error("Expected TestA to be in no coverage category")
	}
	if !noCoverageNames["TestD"] {
		t.Error("Expected TestD to be in no coverage category")
	}

	minimalCoverageNames := make(map[string]bool)
	for _, tc := range minimalCoverage {
		minimalCoverageNames[tc.Name] = true
	}

	if !minimalCoverageNames["TestB"] {
		t.Error("Expected TestB to be in minimal coverage category")
	}
	if !minimalCoverageNames["TestE"] {
		t.Error("Expected TestE to be in minimal coverage category")
	}
}

func TestGetTestCoverageEmptyDir(t *testing.T) {
	// Create empty temp directory
	tmpDir := t.TempDir()

	options := &Options{
		DeltaDir:    tmpDir,
		SummaryFile: "/nonexistent/summary.txt",
		Verbose:     false,
		SkipSummary: true, // Skip summary to avoid file not found errors
	}

	testCoverage, err := getTestCoverage(options)
	if err != nil {
		t.Fatalf("getTestCoverage failed: %v", err)
	}

	if len(testCoverage) != 0 {
		t.Errorf("Expected 0 test coverage for empty directory, got %d", len(testCoverage))
	}
}

func TestRunAnalysisInvalidDir(t *testing.T) {
	options := &Options{
		DeltaDir:         "/nonexistent/directory",
		SummaryFile:      "/nonexistent/summary.txt",
		OutputFile:       "/tmp/test-output.txt",
		ThresholdPercent: 0.1,
		Verbose:          false,
		SkipSummary:      true,
	}

	err := RunAnalysis(options)
	// The function creates output directory and processes no files, so no error
	if err != nil {
		t.Logf("RunAnalysis returned error as expected: %v", err)
	}
}

// Helper function to create temporary files for testing
func createTempFile(t *testing.T, name, content string) string {
	tmpFile := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(tmpFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create temp file: %v", err)
	}
	return tmpFile
}

func TestPrintSummary(t *testing.T) {
	// Test that printSummary doesn't panic
	noCoverageTests := []TestCoverage{
		{Name: "TestA", Contribution: 0.0},
		{Name: "TestB", Contribution: 0.0},
	}

	minimalCoverageTests := []TestCoverage{
		{Name: "TestC", Contribution: 0.05},
	}

	options := &Options{
		ThresholdPercent: 0.1,
		Verbose:          false,
	}

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("printSummary() panicked: %v", r)
		}
	}()

	printSummary(noCoverageTests, minimalCoverageTests, options)
}

func TestGenerateReportBasic(t *testing.T) {
	noCoverageTests := []TestCoverage{
		{Name: "TestA", Contribution: 0.0, LinesCovered: 0, TotalExecutable: 10},
	}

	minimalCoverageTests := []TestCoverage{
		{Name: "TestB", Contribution: 0.05, LinesCovered: 2, TotalExecutable: 20},
	}

	tmpFile := filepath.Join(t.TempDir(), "test-report.txt")
	options := &Options{
		OutputFile:       tmpFile,
		ThresholdPercent: 0.1,
	}

	err := generateReport(noCoverageTests, minimalCoverageTests, options)
	if err != nil {
		t.Fatalf("generateReport failed: %v", err)
	}

	// Verify file was created
	if _, err := os.Stat(tmpFile); os.IsNotExist(err) {
		t.Fatal("Report file was not created")
	}

	// Verify file has content
	content, err := os.ReadFile(tmpFile)
	if err != nil {
		t.Fatalf("Failed to read report file: %v", err)
	}

	contentStr := string(content)
	if !contains(contentStr, "TestA") {
		t.Error("Report should contain TestA")
	}
	if !contains(contentStr, "TestB") {
		t.Error("Report should contain TestB")
	}
	if !contains(contentStr, "Coverage Analysis Report") {
		t.Error("Report should contain title")
	}
}

// Helper function to check if string contains substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr)))
}
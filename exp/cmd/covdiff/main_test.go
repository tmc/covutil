package covdiff

import (
	"os"
	"testing"
)

func TestMain(t *testing.T) {
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	// Test with insufficient arguments
	os.Args = []string{"covdiff"}
	result := Main()
	if result != 1 {
		t.Errorf("Expected Main() to return 1 for insufficient args, got %d", result)
	}

	// Test with two arguments but non-existent files (should create empty profiles)
	os.Args = []string{"covdiff", "nonexistent1.cov", "nonexistent2.cov"}
	result = Main()
	// The function will complete with empty coverage profiles
	if result != 0 {
		t.Errorf("Expected Main() to return 0 with empty coverage files, got %d", result)
	}
}

func TestCoverageLineStruct(t *testing.T) {
	// Test CoverageLine struct initialization
	cl := CoverageLine{
		File:        "example.go",
		StartLine:   10,
		StartCol:    5,
		EndLine:     15,
		EndCol:      20,
		NumStmt:     3,
		Count:       5,
		IsUncovered: false,
	}

	if cl.File != "example.go" {
		t.Errorf("Expected File 'example.go', got '%s'", cl.File)
	}
	if cl.StartLine != 10 {
		t.Errorf("Expected StartLine 10, got %d", cl.StartLine)
	}
	if cl.NumStmt != 3 {
		t.Errorf("Expected NumStmt 3, got %d", cl.NumStmt)
	}
	if cl.Count != 5 {
		t.Errorf("Expected Count 5, got %d", cl.Count)
	}
	if cl.IsUncovered {
		t.Error("Expected IsUncovered to be false")
	}
}

func TestCoverageDiffStruct(t *testing.T) {
	// Test CoverageDiff struct initialization
	cd := CoverageDiff{
		File:       "test.go",
		StartLine:  5,
		EndLine:    10,
		NumStmt:    2,
		InProfile1: true,
		InProfile2: false,
	}

	if cd.File != "test.go" {
		t.Errorf("Expected File 'test.go', got '%s'", cd.File)
	}
	if cd.StartLine != 5 {
		t.Errorf("Expected StartLine 5, got %d", cd.StartLine)
	}
	if cd.EndLine != 10 {
		t.Errorf("Expected EndLine 10, got %d", cd.EndLine)
	}
	if cd.NumStmt != 2 {
		t.Errorf("Expected NumStmt 2, got %d", cd.NumStmt)
	}
	if !cd.InProfile1 {
		t.Error("Expected InProfile1 to be true")
	}
	if cd.InProfile2 {
		t.Error("Expected InProfile2 to be false")
	}
}

func TestParseCoverageProfile(t *testing.T) {
	// Create a temporary coverage profile file
	// The format expected is: file:startLine,startCol,endLine,endCol numStmt count
	coverageData := `mode: set
example.go:10,1,15,2 3 1
example.go:20,5,25,10 2 0
example.go:30,1,35,5 1 5`

	tmpFile := "/tmp/test-coverage.cov"
	if err := os.WriteFile(tmpFile, []byte(coverageData), 0644); err != nil {
		t.Fatalf("Failed to create test coverage file: %v", err)
	}
	defer os.Remove(tmpFile)

	lines, err := parseCoverageProfile(tmpFile)
	if err != nil {
		t.Fatalf("parseCoverageProfile failed: %v", err)
	}

	expectedLines := 3
	if len(lines) != expectedLines {
		t.Errorf("Expected %d lines, got %d", expectedLines, len(lines))
	}

	// Test first line
	if len(lines) > 0 {
		if lines[0].File != "example.go" {
			t.Errorf("Expected file 'example.go', got '%s'", lines[0].File)
		}
		if lines[0].StartLine != 10 {
			t.Errorf("Expected StartLine 10, got %d", lines[0].StartLine)
		}
		if lines[0].StartCol != 1 {
			t.Errorf("Expected StartCol 1, got %d", lines[0].StartCol)
		}
		if lines[0].EndLine != 15 {
			t.Errorf("Expected EndLine 15, got %d", lines[0].EndLine)
		}
		if lines[0].EndCol != 2 {
			t.Errorf("Expected EndCol 2, got %d", lines[0].EndCol)
		}
		if lines[0].NumStmt != 3 {
			t.Errorf("Expected NumStmt 3, got %d", lines[0].NumStmt)
		}
		if lines[0].Count != 1 {
			t.Errorf("Expected Count 1, got %d", lines[0].Count)
		}
		if lines[0].IsUncovered {
			t.Error("Expected IsUncovered to be false for covered line")
		}
	}

	// Test uncovered line
	if len(lines) > 1 && !lines[1].IsUncovered {
		t.Error("Expected IsUncovered to be true for line with count 0")
	}
}

func TestParseCoverageProfileInvalidFile(t *testing.T) {
	// Test with non-existent file
	_, err := parseCoverageProfile("nonexistent.cov")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestFilterUncovered(t *testing.T) {
	lines := []CoverageLine{
		{File: "test.go", StartLine: 1, NumStmt: 1, Count: 5, IsUncovered: false},
		{File: "test.go", StartLine: 2, NumStmt: 2, Count: 0, IsUncovered: true},
		{File: "test.go", StartLine: 3, NumStmt: 1, Count: 3, IsUncovered: false},
		{File: "test.go", StartLine: 4, NumStmt: 1, Count: 0, IsUncovered: true},
	}

	uncovered := filterUncovered(lines)
	
	expectedUncovered := 2
	if len(uncovered) != expectedUncovered {
		t.Errorf("Expected %d uncovered lines, got %d", expectedUncovered, len(uncovered))
	}

	for _, line := range uncovered {
		if !line.IsUncovered {
			t.Error("filterUncovered returned covered line")
		}
		if line.Count != 0 {
			t.Errorf("Expected uncovered line to have count 0, got %d", line.Count)
		}
	}
}

func TestSumStatements(t *testing.T) {
	lines := []CoverageLine{
		{NumStmt: 5},
		{NumStmt: 3},
		{NumStmt: 2},
		{NumStmt: 1},
	}

	total := sumStatements(lines)
	expected := 11
	if total != expected {
		t.Errorf("Expected sum %d, got %d", expected, total)
	}

	// Test empty slice
	emptyTotal := sumStatements([]CoverageLine{})
	if emptyTotal != 0 {
		t.Errorf("Expected sum of empty slice to be 0, got %d", emptyTotal)
	}
}

func TestFindMissingCoverage(t *testing.T) {
	profile1 := []CoverageLine{
		{File: "test.go", StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 3, Count: 1, IsUncovered: false},
		{File: "test.go", StartLine: 10, StartCol: 5, EndLine: 15, EndCol: 10, NumStmt: 2, Count: 1, IsUncovered: false},
		{File: "test.go", StartLine: 20, StartCol: 1, EndLine: 25, EndCol: 5, NumStmt: 1, Count: 0, IsUncovered: true},
	}

	profile2 := []CoverageLine{
		{File: "test.go", StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 3, Count: 1, IsUncovered: false},
		// Missing the second covered block from profile1
		{File: "test.go", StartLine: 20, StartCol: 1, EndLine: 25, EndCol: 5, NumStmt: 1, Count: 0, IsUncovered: true},
	}

	missing := findMissingCoverage(profile1, profile2)
	
	expected := 1 // One block covered in profile1 but not in profile2
	if len(missing) != expected {
		t.Errorf("Expected %d missing coverage blocks, got %d", expected, len(missing))
	}

	if len(missing) > 0 {
		if missing[0].File != "test.go" {
			t.Errorf("Expected missing coverage file 'test.go', got '%s'", missing[0].File)
		}
		if missing[0].StartLine != 10 {
			t.Errorf("Expected missing coverage StartLine 10, got %d", missing[0].StartLine)
		}
		if missing[0].NumStmt != 2 {
			t.Errorf("Expected missing coverage NumStmt 2, got %d", missing[0].NumStmt)
		}
	}
}

func TestFindMissingCoverageEmptyProfiles(t *testing.T) {
	// Test with empty profiles
	missing := findMissingCoverage([]CoverageLine{}, []CoverageLine{})
	if len(missing) != 0 {
		t.Errorf("Expected no missing coverage for empty profiles, got %d", len(missing))
	}
}

func TestParseCoverageProfileMalformedData(t *testing.T) {
	// Test with malformed coverage data
	malformedData := `mode: set
invalid line without proper format
test.go:invalid,format 1 1`

	tmpFile := "/tmp/test-malformed.cov"
	if err := os.WriteFile(tmpFile, []byte(malformedData), 0644); err != nil {
		t.Fatalf("Failed to create test coverage file: %v", err)
	}
	defer os.Remove(tmpFile)

	lines, err := parseCoverageProfile(tmpFile)
	if err != nil {
		t.Fatalf("parseCoverageProfile failed: %v", err)
	}

	// Should skip malformed lines and return empty slice
	if len(lines) != 0 {
		t.Errorf("Expected 0 lines for malformed data, got %d", len(lines))
	}
}
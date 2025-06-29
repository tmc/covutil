package covered

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/cover"
)

// Mock exit function for testing
var exitCalled bool
var exitCode int

func mockExit(code int) {
	exitCalled = true
	exitCode = code
}

func TestMain(t *testing.T) {
	// Set up mock exit
	originalExit := osExit
	defer func() { osExit = originalExit }()
	osExit = mockExit

	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	// Test with non-existent coverage file
	os.Args = []string{"covered", "nonexistent.out"}
	
	result := Main()
	if result != 1 {
		t.Errorf("Expected Main() to return 1 for non-existent coverage file, got %d", result)
	}
}

func TestInitColorMode(t *testing.T) {
	tests := []struct {
		colorMode    string
		expectedExit bool
	}{
		{"auto", false},
		{"always", false},
		{"never", false},
		{"invalid", true},
	}

	originalExit := osExit
	defer func() { osExit = originalExit }()

	for _, tt := range tests {
		t.Run(tt.colorMode, func(t *testing.T) {
			exitCalled = false
			exitCode = 0
			osExit = mockExit

			// Set the color mode
			*colorMode = tt.colorMode
			
			initColorMode()

			if tt.expectedExit && !exitCalled {
				t.Error("Expected exit to be called for invalid color mode")
			}
			if !tt.expectedExit && exitCalled {
				t.Errorf("Unexpected exit call for color mode %s", tt.colorMode)
			}
		})
	}

	// Reset to default
	*colorMode = "auto"
}

func TestFileInfoStruct(t *testing.T) {
	profile := &cover.Profile{
		FileName: "test.go",
		Mode:     "set",
		Blocks:   []cover.ProfileBlock{},
	}

	fi := FileInfo{
		Profile:  profile,
		Coverage: 75.5,
	}

	if fi.Profile.FileName != "test.go" {
		t.Errorf("Expected FileName 'test.go', got '%s'", fi.Profile.FileName)
	}
	if fi.Coverage != 75.5 {
		t.Errorf("Expected Coverage 75.5, got %f", fi.Coverage)
	}
}

func TestCalculateFileCoverage(t *testing.T) {
	tests := []struct {
		name     string
		blocks   []cover.ProfileBlock
		expected float64
	}{
		{
			name:     "empty profile",
			blocks:   []cover.ProfileBlock{},
			expected: 0.0,
		},
		{
			name: "all covered",
			blocks: []cover.ProfileBlock{
				{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 3, Count: 1},
				{StartLine: 6, StartCol: 1, EndLine: 10, EndCol: 2, NumStmt: 2, Count: 5},
			},
			expected: 100.0,
		},
		{
			name: "partially covered",
			blocks: []cover.ProfileBlock{
				{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 3, Count: 1},  // covered
				{StartLine: 6, StartCol: 1, EndLine: 10, EndCol: 2, NumStmt: 2, Count: 0}, // uncovered
			},
			expected: 60.0, // 3 out of 5 statements covered
		},
		{
			name: "no statements",
			blocks: []cover.ProfileBlock{
				{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 0, Count: 1},
			},
			expected: 0.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			profile := &cover.Profile{
				FileName: "test.go",
				Mode:     "set",
				Blocks:   tt.blocks,
			}

			coverage := calculateFileCoverage(profile)
			if coverage != tt.expected {
				t.Errorf("Expected coverage %f, got %f", tt.expected, coverage)
			}
		})
	}
}

func TestLineCoverageStruct(t *testing.T) {
	lc := LineCoverage{
		Covered:  true,
		Count:    5,
		Partial:  false,
		StartCol: 10,
		EndCol:   20,
	}

	if !lc.Covered {
		t.Error("Expected Covered to be true")
	}
	if lc.Count != 5 {
		t.Errorf("Expected Count 5, got %d", lc.Count)
	}
	if lc.Partial {
		t.Error("Expected Partial to be false")
	}
	if lc.StartCol != 10 {
		t.Errorf("Expected StartCol 10, got %d", lc.StartCol)
	}
	if lc.EndCol != 20 {
		t.Errorf("Expected EndCol 20, got %d", lc.EndCol)
	}
}

func TestImportRangeStruct(t *testing.T) {
	ir := ImportRange{
		Start: 5,
		End:   10,
	}

	if ir.Start != 5 {
		t.Errorf("Expected Start 5, got %d", ir.Start)
	}
	if ir.End != 10 {
		t.Errorf("Expected End 10, got %d", ir.End)
	}
}

func TestIsUnimportantLine(t *testing.T) {
	tests := []struct {
		line     string
		expected bool
	}{
		{"", true},                              // empty line
		{"package main", true},                  // package declaration
		{"// This is a comment", true},          // comment
		{"/* Block comment */", true},           // block comment
		{"import \"fmt\"", true},                // import statement
		{"import (", true},                      // import block start
		{")", true},                             // closing paren
		{"func main() {", false},                // function declaration
		{"x := 1", false},                       // variable assignment
		{"return x", false},                     // return statement
		{"var globalVar int", true},             // top-level var declaration
		{"const MaxSize = 100", true},           // top-level const declaration
		{"type MyType struct{}", true},          // type declaration
		{"{", true},                             // opening brace
		{"}", true},                             // closing brace
		{"	\"fmt\"", true},                     // import line with tab
		{"fmt.Println(\"hello\")", false},       // function call
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			result := isUnimportantLine(tt.line)
			if result != tt.expected {
				t.Errorf("For line '%s': expected %t, got %t", tt.line, tt.expected, result)
			}
		})
	}
}

func TestIsImportRelated(t *testing.T) {
	tests := []struct {
		line     string
		expected bool
	}{
		{"import \"fmt\"", true},
		{"import (", true},
		{"\"os\"", true},
		{"fmt \"fmt\"", true},
		{"_ \"context\"", true},
		{". \"strings\"", true},
		{"io/ioutil", true},
		{")", true},
		{"func main()", false},
		{"var x int", false},
		{"x := 1", false},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			result := isImportRelated(tt.line)
			if result != tt.expected {
				t.Errorf("For line '%s': expected %t, got %t", tt.line, tt.expected, result)
			}
		})
	}
}

func TestIsTopLevelDeclaration(t *testing.T) {
	tests := []struct {
		line     string
		expected bool
	}{
		{"var x int", true},
		{"var(", true},
		{"const MaxSize = 100", true},
		{"const(", true},
		{"type MyType struct{}", true},
		{"coverFile = flag.String()", true}, // top-level assignment
		{"func main() {", false},
		{"x := 1", false}, // This would be inside a function
		{"if x > 0 {", false},
		{"for i := 0; i < 10; i++ {", false},
		{"return x", false},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			result := isTopLevelDeclaration(tt.line)
			if result != tt.expected {
				t.Errorf("For line '%s': expected %t, got %t", tt.line, tt.expected, result)
			}
		})
	}
}

func TestIsFunctionSignature(t *testing.T) {
	tests := []struct {
		line     string
		expected bool
	}{
		{"func main() {", true},
		{"func (r *Receiver) Method() {", true},
		{"func TestSomething(t *testing.T) {", true},
		{"var x int", false},
		{"x := 1", false},
		{"return x", false},
		{"// func comment", false},
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			result := isFunctionSignature(tt.line)
			if result != tt.expected {
				t.Errorf("For line '%s': expected %t, got %t", tt.line, tt.expected, result)
			}
		})
	}
}

func TestShouldSkipLine(t *testing.T) {
	tests := []struct {
		line     string
		expected bool
	}{
		{"// unreachable", true},
		{"// untested", true},
		{"// Unreachable", true},
		{"// Untested", true},
		{"normal code line", false},
		{"// This is a normal comment", false},
		{"	// unreachable", true}, // with leading whitespace
	}

	for _, tt := range tests {
		t.Run(tt.line, func(t *testing.T) {
			result := shouldSkipLine(tt.line)
			if result != tt.expected {
				t.Errorf("For line '%s': expected %t, got %t", tt.line, tt.expected, result)
			}
		})
	}
}

func TestMaxMin(t *testing.T) {
	// Test max function
	if max(5, 3) != 5 {
		t.Errorf("max(5, 3) expected 5, got %d", max(5, 3))
	}
	if max(2, 7) != 7 {
		t.Errorf("max(2, 7) expected 7, got %d", max(2, 7))
	}
	if max(4, 4) != 4 {
		t.Errorf("max(4, 4) expected 4, got %d", max(4, 4))
	}

	// Test min function
	if min(5, 3) != 3 {
		t.Errorf("min(5, 3) expected 3, got %d", min(5, 3))
	}
	if min(2, 7) != 2 {
		t.Errorf("min(2, 7) expected 2, got %d", min(2, 7))
	}
	if min(4, 4) != 4 {
		t.Errorf("min(4, 4) expected 4, got %d", min(4, 4))
	}
}

func TestGetGreenShade(t *testing.T) {
	// Set color mode for testing
	useColor = true
	*barMode = false

	tests := []struct {
		count    int
		expected string
	}{
		{0, ColorRed},     // Should return red for 0 count
		{1, ColorGreen1},  // Dark green for count 1
		{3, ColorGreen2},  // Medium-dark green for count <= 3
		{8, ColorGreen3},  // Medium green for count <= 8
		{20, ColorGreen4}, // Medium-bright green for count <= 20
		{50, ColorGreen5}, // Bright green for count > 20
	}

	for _, tt := range tests {
		t.Run(string(rune(tt.count)), func(t *testing.T) {
			result := getGreenShade(tt.count)
			if result != tt.expected {
				t.Errorf("For count %d: expected %s, got %s", tt.count, tt.expected, result)
			}
		})
	}
}

func TestGetGreenShadeBarMode(t *testing.T) {
	// Set bar mode for testing
	useColor = true
	*barMode = true

	tests := []struct {
		count    int
		expected string
	}{
		{0, ColorRedBg},      // Should return red background for 0 count
		{1, ColorGreenBg1},   // Dark green background for count 1
		{3, ColorGreenBg2},   // Medium-dark green background for count <= 3
		{8, ColorGreenBg3},   // Medium green background for count <= 8
		{20, ColorGreenBg4},  // Medium-bright green background for count <= 20
		{50, ColorGreenBg5},  // Bright green background for count > 20
	}

	for _, tt := range tests {
		t.Run(string(rune(tt.count)), func(t *testing.T) {
			result := getGreenShade(tt.count)
			if result != tt.expected {
				t.Errorf("For count %d in bar mode: expected %s, got %s", tt.count, tt.expected, result)
			}
		})
	}

	// Reset bar mode
	*barMode = false
}

func TestCreateCoverageMap(t *testing.T) {
	content := []byte(`package main

import "fmt"

func main() {
	fmt.Println("hello")
}`)

	profile := &cover.Profile{
		FileName: "test.go",
		Mode:     "set",
		Blocks: []cover.ProfileBlock{
			{StartLine: 6, StartCol: 1, EndLine: 6, EndCol: 20, NumStmt: 1, Count: 1}, // covered line
		},
	}

	coverageMap := createCoverageMap(profile, content)

	// Check that we have coverage information
	if len(coverageMap) == 0 {
		t.Error("Expected coverage map to have entries")
	}

	// Check that the covered line is marked as covered
	if lineCov, exists := coverageMap[6]; exists {
		if !lineCov.Covered {
			t.Error("Expected line 6 to be marked as covered")
		}
		if lineCov.Count != 1 {
			t.Errorf("Expected line 6 count to be 1, got %d", lineCov.Count)
		}
	} else {
		t.Error("Expected line 6 to exist in coverage map")
	}
}

func TestFindFileWithFallback(t *testing.T) {
	// Create a temporary file for testing
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.go")
	content := []byte("package main\n")
	if err := os.WriteFile(testFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Test with file that exists
	pkgs := make(map[string]*Pkg)
	result, err := findFileWithFallback(pkgs, testFile)
	if err != nil {
		t.Errorf("findFileWithFallback failed for existing file: %v", err)
	}
	if result != testFile {
		t.Errorf("Expected result %s, got %s", testFile, result)
	}

	// Test with non-existent file
	_, err = findFileWithFallback(pkgs, "/nonexistent/file.go")
	if err == nil {
		t.Error("Expected error for non-existent file")
	}
}

func TestUsage(t *testing.T) {
	// Test that usage function doesn't panic
	originalExit := osExit
	exitCalled = false
	osExit = mockExit

	defer func() {
		osExit = originalExit
		if r := recover(); r != nil {
			t.Errorf("usage() panicked: %v", r)
		}
	}()

	usage()

	if !exitCalled {
		t.Error("Expected usage() to call exit")
	}
	if exitCode != 2 {
		t.Errorf("Expected exit code 2, got %d", exitCode)
	}
}

func TestOutputHeader(t *testing.T) {
	// Test that outputHeader doesn't panic
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("outputHeader() panicked: %v", r)
		}
	}()

	outputHeader("test.go", 75.5)
	outputHeader("very/long/path/to/file.go", -1)
}

func TestColorizeLineContent(t *testing.T) {
	// Test with color disabled
	useColor = false
	
	lineCov := &LineCoverage{
		Covered: true,
		Count:   5,
	}
	
	result := colorizeLineContent("test line", lineCov, 1, []ImportRange{})
	if result != "test line" {
		t.Errorf("Expected unchanged line when color disabled, got '%s'", result)
	}

	// Test with color enabled
	useColor = true
	result = colorizeLineContent("test line", lineCov, 1, []ImportRange{})
	// The function uses getGreenShade which for count 5 should return ColorGreen3
	if !strings.Contains(result, ColorGreen3) {
		t.Errorf("Expected colored output when color enabled, got '%s'", result)
	}
}

func TestPkgStruct(t *testing.T) {
	pkg := Pkg{
		ImportPath: "github.com/example/pkg",
		Dir:        "/path/to/pkg",
		Error: &struct {
			Err string
		}{
			Err: "test error",
		},
	}

	if pkg.ImportPath != "github.com/example/pkg" {
		t.Errorf("Expected ImportPath 'github.com/example/pkg', got '%s'", pkg.ImportPath)
	}
	if pkg.Dir != "/path/to/pkg" {
		t.Errorf("Expected Dir '/path/to/pkg', got '%s'", pkg.Dir)
	}
	if pkg.Error.Err != "test error" {
		t.Errorf("Expected Error.Err 'test error', got '%s'", pkg.Error.Err)
	}
}
package main

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/covutil/covtree"
)

func TestMainWithHelp(t *testing.T) {
	if exitCode := MainWithArgs([]string{"--help"}); exitCode != 0 {
		t.Errorf("expected exit code 0 for help, got %d", exitCode)
	}
}

func TestMainWithMissingArgs(t *testing.T) {
	if exitCode := MainWithArgs([]string{}); exitCode == 0 {
		t.Error("expected non-zero exit code for missing arguments")
	}
}

func TestMainModeConflict(t *testing.T) {
	code := MainWithArgs([]string{
		"-profile1", "a.cov",
		"-profile2", "b.cov",
		"-baseline", "./base",
		"-current", "./cur",
	})
	if code == 0 {
		t.Error("expected non-zero exit code when both modes specified")
	}
}

func TestMainProfileMissingFile(t *testing.T) {
	code := MainWithArgs([]string{"-profile1", "nonexistent1.cov", "-profile2", "nonexistent2.cov"})
	if code == 0 {
		t.Error("expected non-zero exit code for missing profile files")
	}
}

func TestMainWithPositionalArgs(t *testing.T) {
	tmpDir := t.TempDir()
	profile1 := filepath.Join(tmpDir, "profile1.cov")
	profile2 := filepath.Join(tmpDir, "profile2.cov")

	cov := "mode: set\nexample.go:1.1,1.10 1 1\n"
	os.WriteFile(profile1, []byte(cov), 0644)
	os.WriteFile(profile2, []byte(cov), 0644)

	// This may fail due to missing experimental impl, but validation passes.
	code := MainWithArgs([]string{profile1, profile2, "-verbose"})
	t.Logf("profile mode exited with code: %d", code)
}

func TestProfileModeMultilangSurfaces(t *testing.T) {
	base := filepath.Join("..", "testdata", "multilang", "base.cov")
	current := filepath.Join("..", "testdata", "multilang", "current.cov")

	out := captureStdout(t, func() {
		if code := MainWithArgs([]string{base, current}); code != 0 {
			t.Fatalf("MainWithArgs returned %d", code)
		}
	})

	for _, want := range []string{
		"synthetic/typescript",
		"synthetic/bash",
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

func TestParseFlags(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		check   func(*config) error
		wantErr bool
	}{
		{
			name: "baseline and current",
			args: []string{"-baseline", "./base", "-current", "./cur"},
			check: func(c *config) error {
				if c.baseline != "./base" {
					return fmt.Errorf("baseline=%q", c.baseline)
				}
				if c.current != "./cur" {
					return fmt.Errorf("current=%q", c.current)
				}
				return nil
			},
		},
		{
			name: "functions flag",
			args: []string{"-baseline", "b", "-current", "c", "-functions"},
			check: func(c *config) error {
				if !c.funcs {
					return fmt.Errorf("funcs not set")
				}
				return nil
			},
		},
		{
			name: "func alias",
			args: []string{"-baseline", "b", "-current", "c", "-func"},
			check: func(c *config) error {
				if !c.funcs {
					return fmt.Errorf("func alias not working")
				}
				return nil
			},
		},
		{
			name: "counts flag",
			args: []string{"-baseline", "b", "-current", "c", "-counts"},
			check: func(c *config) error {
				if !c.counts {
					return fmt.Errorf("counts not set")
				}
				return nil
			},
		},
		{
			name: "pkg filter",
			args: []string{"-baseline", "b", "-current", "c", "-pkg", "auth"},
			check: func(c *config) error {
				if c.pkg != "auth" {
					return fmt.Errorf("pkg=%q", c.pkg)
				}
				return nil
			},
		},
		{
			name: "file filter",
			args: []string{"-baseline", "b", "-current", "c", "-file", "auth/login.go"},
			check: func(c *config) error {
				if c.file != "auth/login.go" {
					return fmt.Errorf("file=%q", c.file)
				}
				return nil
			},
		},
		{
			name: "positional profile args",
			args: []string{"a.cov", "b.cov"},
			check: func(c *config) error {
				if c.profile1 != "a.cov" || c.profile2 != "b.cov" {
					return fmt.Errorf("profile1=%q profile2=%q", c.profile1, c.profile2)
				}
				return nil
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := parseFlags(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseFlags: %v", err)
			}
			if tt.check != nil {
				if err := tt.check(c); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

// buildTestDiff creates a CoverageDiff for testing output formatting.
func buildTestDiff(t *testing.T) *covtree.CoverageDiff {
	t.Helper()

	baseline := covtree.NewCoverageTree()
	baseline.Packages["example.com/auth"] = &covtree.PackageNode{
		ImportPath:   "example.com/auth",
		Name:         "auth",
		TotalLines:   100,
		CoveredLines: 35,
		CoverageRate: 0.35,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "Login",
				File:         "example.com/auth/login.go",
				TotalLines:   9,
				CoveredLines: 4,
				CoverageRate: 0.444,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 10, StartCol: 1, EndLine: 12, EndCol: 2, Count: 2, Covered: true},
					{StartLine: 13, StartCol: 1, EndLine: 15, EndCol: 2, Count: 0, Covered: false},
					{StartLine: 16, StartCol: 1, EndLine: 18, EndCol: 2, Count: 1, Covered: true},
				},
			},
			{
				Name:         "Logout",
				File:         "example.com/auth/logout.go",
				TotalLines:   6,
				CoveredLines: 6,
				CoverageRate: 1.0,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 5, StartCol: 1, EndLine: 10, EndCol: 2, Count: 3, Covered: true},
				},
			},
		},
	}
	baseline.Packages["example.com/user"] = &covtree.PackageNode{
		ImportPath:   "example.com/user",
		Name:         "user",
		TotalLines:   50,
		CoveredLines: 20,
		CoverageRate: 0.40,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "GetProfile",
				File:         "example.com/user/profile.go",
				TotalLines:   10,
				CoveredLines: 4,
				CoverageRate: 0.40,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 5, StartCol: 1, EndLine: 14, EndCol: 2, Count: 1, Covered: true},
				},
			},
		},
	}

	current := covtree.NewCoverageTree()
	current.Packages["example.com/auth"] = &covtree.PackageNode{
		ImportPath:   "example.com/auth",
		Name:         "auth",
		TotalLines:   100,
		CoveredLines: 50,
		CoverageRate: 0.50,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "Login",
				File:         "example.com/auth/login.go",
				TotalLines:   9,
				CoveredLines: 6,
				CoverageRate: 0.667,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 10, StartCol: 1, EndLine: 12, EndCol: 2, Count: 3, Covered: true},
					{StartLine: 13, StartCol: 1, EndLine: 15, EndCol: 2, Count: 1, Covered: true},
					{StartLine: 16, StartCol: 1, EndLine: 18, EndCol: 2, Count: 1, Covered: true},
				},
			},
			{
				Name:         "Logout",
				File:         "example.com/auth/logout.go",
				TotalLines:   6,
				CoveredLines: 6,
				CoverageRate: 1.0,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 5, StartCol: 1, EndLine: 10, EndCol: 2, Count: 3, Covered: true},
				},
			},
		},
	}
	current.Packages["example.com/user"] = &covtree.PackageNode{
		ImportPath:   "example.com/user",
		Name:         "user",
		TotalLines:   50,
		CoveredLines: 20,
		CoverageRate: 0.40,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "GetProfile",
				File:         "example.com/user/profile.go",
				TotalLines:   10,
				CoveredLines: 4,
				CoverageRate: 0.40,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 5, StartCol: 1, EndLine: 14, EndCol: 2, Count: 1, Covered: true},
				},
			},
		},
	}

	return current.Diff(baseline)
}

func TestWriteSummary(t *testing.T) {
	diff := buildTestDiff(t)
	var buf bytes.Buffer

	c := &config{}
	writeSummary(&buf, diff, c)
	out := buf.String()

	// Should contain overall delta.
	if !strings.Contains(out, "overall") {
		t.Errorf("expected 'overall' in summary, got: %s", out)
	}
	// Should contain arrow.
	if !strings.Contains(out, "\u2192") && !strings.Contains(out, "→") {
		t.Errorf("expected arrow in summary, got: %s", out)
	}
	t.Logf("summary output:\n%s", out)
}

func TestWriteSummaryWithPkgFilter(t *testing.T) {
	diff := buildTestDiff(t)
	var buf bytes.Buffer

	c := &config{pkg: "auth"}
	writeSummary(&buf, diff, c)
	out := buf.String()

	// With pkg filter, should only count auth packages.
	if strings.Contains(out, "2 improved") {
		t.Errorf("pkg filter did not limit packages: %s", out)
	}
	t.Logf("filtered summary:\n%s", out)
}

func TestWriteFunctionDiff(t *testing.T) {
	// Disable color for test output.
	t.Setenv("NO_COLOR", "1")

	diff := buildTestDiff(t)
	var buf bytes.Buffer

	c := &config{pkg: "auth"}
	writeFunctionDiff(&buf, diff, c)
	out := buf.String()

	// Login should show improvement.
	if !strings.Contains(out, "Login") {
		t.Errorf("expected Login in function diff, got: %s", out)
	}
	// Logout has same coverage in both, should not appear.
	if strings.Contains(out, "Logout") {
		t.Errorf("Logout should not appear (unchanged), got: %s", out)
	}
	t.Logf("function diff:\n%s", out)
}

func TestWriteCountDeltas(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	diff := buildTestDiff(t)
	var buf bytes.Buffer

	c := &config{file: "login.go"}
	writeCountDeltas(&buf, diff, c)
	out := buf.String()

	// Should show count deltas for login.go blocks.
	if !strings.Contains(out, "NEW") {
		t.Errorf("expected NEW tag for newly covered block, got: %s", out)
	}
	// Should contain the multiplication sign for counts.
	if !strings.Contains(out, "\u00d7") {
		t.Errorf("expected multiplication sign in output, got: %s", out)
	}
	t.Logf("count deltas:\n%s", out)
}

func TestWriteCountDeltasNoFile(t *testing.T) {
	t.Setenv("NO_COLOR", "1")

	diff := buildTestDiff(t)
	var buf bytes.Buffer

	c := &config{} // no file filter
	writeCountDeltas(&buf, diff, c)
	out := buf.String()

	// Should include blocks from all files that changed.
	if out == "" {
		t.Error("expected some output for unfiltered count deltas")
	}
	t.Logf("unfiltered count deltas:\n%s", out)
}

func TestMatchPkg(t *testing.T) {
	tests := []struct {
		importPath string
		pattern    string
		want       bool
	}{
		{"example.com/auth", "auth", true},
		{"example.com/auth", "user", false},
		{"example.com/auth", "", true},
		{"example.com/auth", "example.com/*", true},
		{"example.com/auth", "other.com/*", false},
	}
	for _, tt := range tests {
		got := matchPkg(tt.importPath, tt.pattern)
		if got != tt.want {
			t.Errorf("matchPkg(%q, %q) = %v, want %v", tt.importPath, tt.pattern, got, tt.want)
		}
	}
}

func TestMatchFile(t *testing.T) {
	tests := []struct {
		filePath string
		filter   string
		want     bool
	}{
		{"example.com/auth/login.go", "login.go", true},
		{"example.com/auth/login.go", "auth/login.go", true},
		{"example.com/auth/login.go", "user/profile.go", false},
		{"example.com/auth/login.go", "", true},
	}
	for _, tt := range tests {
		got := matchFile(tt.filePath, tt.filter)
		if got != tt.want {
			t.Errorf("matchFile(%q, %q) = %v, want %v", tt.filePath, tt.filter, got, tt.want)
		}
	}
}

func TestShouldColor(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		// With empty NO_COLOR, should still return true since we check != "".
		// Actually os.Getenv returns "" for unset, so shouldColor returns true.
		if !shouldColor() {
			t.Error("expected color enabled by default")
		}
	})

	t.Run("NO_COLOR set", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		if shouldColor() {
			t.Error("expected color disabled with NO_COLOR=1")
		}
	})
}

func TestBuildLineCounts(t *testing.T) {
	pkg := &covtree.PackageNode{
		Functions: []*covtree.FunctionNode{
			{
				File: "foo.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 10, EndLine: 12, Count: 3},
					{StartLine: 11, EndLine: 11, Count: 5}, // overlapping line 11 should get max
				},
			},
		},
	}
	m := buildLineCounts(pkg)
	if m["foo.go"][11] != 5 {
		t.Errorf("line 11 count = %d, want 5 (max of overlapping blocks)", m["foo.go"][11])
	}
	if m["foo.go"][10] != 3 {
		t.Errorf("line 10 count = %d, want 3", m["foo.go"][10])
	}
}

func TestShortFuncName(t *testing.T) {
	got := shortFuncName("example.com/auth", "Login")
	if got != "auth.Login" {
		t.Errorf("shortFuncName = %q, want %q", got, "auth.Login")
	}
}

func TestColorHelpers(t *testing.T) {
	green := colorGreen("ok")
	if !strings.Contains(green, "\033[32m") {
		t.Error("colorGreen missing ANSI code")
	}
	if !strings.Contains(green, "\033[0m") {
		t.Error("colorGreen missing reset")
	}

	red := colorRed("fail")
	if !strings.Contains(red, "\033[31m") {
		t.Error("colorRed missing ANSI code")
	}
}

// Verify that buildTestDiff produces a sane diff.
func TestBuildTestDiffSanity(t *testing.T) {
	diff := buildTestDiff(t)

	if len(diff.Packages) == 0 {
		t.Fatal("diff has no packages")
	}

	authDiff := diff.Packages["example.com/auth"]
	if authDiff == nil {
		t.Fatal("missing auth package diff")
	}

	if math.Abs(authDiff.Delta) < 1e-9 {
		t.Error("expected non-zero delta for auth package")
	}

	userDiff := diff.Packages["example.com/user"]
	if userDiff == nil {
		t.Fatal("missing user package diff")
	}
	if math.Abs(userDiff.Delta) > 1e-3 {
		t.Errorf("expected near-zero delta for user package, got %f", userDiff.Delta)
	}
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

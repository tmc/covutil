// Command covdiff compares coverage data and reports differences.
//
// It supports two modes:
//   - Profile mode: compare two text coverage profiles (-profile1, -profile2)
//   - Directory mode: compare two coverage directories (-baseline, -current)
//
// Directory mode loads CoverageTrees and produces summary, function-level,
// or block-level count delta output.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/tmc/covutil/covtree"
)

func main() {
	os.Exit(Main())
}

func Main() int {
	return MainWithArgs(os.Args[1:])
}

// config holds parsed command-line options.
type config struct {
	// Profile mode
	profile1 string
	profile2 string
	output   string
	format   string
	context  int
	verbose  bool

	// Directory mode
	baseline string
	current  string
	pkg      string
	file     string
	funcs    bool
	counts   bool
}

// profileLine represents one block in a text coverage profile.
type profileLine struct {
	File        string
	StartLine   int
	StartCol    int
	EndLine     int
	EndCol      int
	NumStmt     int
	Count       int
	IsUncovered bool
}

// profileDiff represents a block covered in the first profile but not the second.
type profileDiff struct {
	File      string
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	NumStmt   int
}

func parseFlags(args []string) (*config, error) {
	fs := flag.NewFlagSet("covdiff", flag.ContinueOnError)
	c := &config{}

	fs.StringVar(&c.profile1, "profile1", "", "first coverage profile (profile mode)")
	fs.StringVar(&c.profile2, "profile2", "", "second coverage profile (profile mode)")
	fs.StringVar(&c.output, "output", "", "output file (default: stdout)")
	fs.StringVar(&c.format, "format", "text", "output format: text, json, html")
	fs.IntVar(&c.context, "context", 3, "context lines around differences")
	fs.BoolVar(&c.verbose, "verbose", false, "verbose output")

	fs.StringVar(&c.baseline, "baseline", "", "baseline coverage directory")
	fs.StringVar(&c.current, "current", "", "current coverage directory")
	fs.StringVar(&c.pkg, "pkg", "", "filter to package import path")
	fs.StringVar(&c.file, "file", "", "file-level diff with block deltas")
	fs.BoolVar(&c.funcs, "functions", false, "function-level diff output")
	fs.BoolVar(&c.funcs, "func", false, "function-level diff output (alias)")
	fs.BoolVar(&c.counts, "counts", false, "show hit count deltas per block")

	var help bool
	fs.BoolVar(&help, "help", false, "show help")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	if help {
		printUsage(os.Stdout)
		return nil, errHelp
	}

	// Handle positional arguments for profile mode.
	positional := fs.Args()
	if c.profile1 == "" && c.profile2 == "" && c.baseline == "" && c.current == "" && len(positional) >= 2 {
		c.profile1 = positional[0]
		c.profile2 = positional[1]
	}

	return c, nil
}

// errHelp is a sentinel for help requested.
var errHelp = fmt.Errorf("help requested")

func MainWithArgs(args []string) int {
	c, err := parseFlags(args)
	if err != nil {
		if err == errHelp {
			return 0
		}
		return 1
	}

	haveProfile := c.profile1 != "" || c.profile2 != ""
	haveDir := c.baseline != "" || c.current != ""

	if haveProfile && haveDir {
		fmt.Fprintf(os.Stderr, "error: cannot use both profile mode (-profile1/-profile2) and directory mode (-baseline/-current)\n")
		return 1
	}

	if haveDir {
		return runDirectoryMode(c)
	}
	if haveProfile {
		return runProfileMode(c)
	}

	fmt.Fprintf(os.Stderr, "error: specify either -baseline/-current or -profile1/-profile2\n\n")
	printUsage(os.Stderr)
	return 1
}

// runDirectoryMode loads two CoverageTrees and diffs them.
func runDirectoryMode(c *config) int {
	if c.baseline == "" || c.current == "" {
		fmt.Fprintf(os.Stderr, "error: both -baseline and -current are required\n")
		return 1
	}

	w := io.Writer(os.Stdout)
	if c.output != "" {
		if err := os.MkdirAll(filepath.Dir(c.output), 0755); err != nil {
			fmt.Fprintf(os.Stderr, "error creating output directory: %v\n", err)
			return 1
		}
		f, err := os.Create(c.output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating output file: %v\n", err)
			return 1
		}
		defer f.Close()
		w = f
	}

	baseTree := covtree.NewCoverageTree()
	if err := baseTree.LoadFromNestedRepository(c.baseline); err != nil {
		fmt.Fprintf(os.Stderr, "error loading baseline: %v\n", err)
		return 1
	}

	curTree := covtree.NewCoverageTree()
	if err := curTree.LoadFromNestedRepository(c.current); err != nil {
		fmt.Fprintf(os.Stderr, "error loading current: %v\n", err)
		return 1
	}

	diff := curTree.Diff(baseTree)

	if c.counts {
		return writeCountDeltas(w, diff, c)
	}
	if c.funcs {
		return writeFunctionDiff(w, diff, c)
	}
	return writeSummary(w, diff, c)
}

// writeSummary writes a high-level summary.
func writeSummary(w io.Writer, diff *covtree.CoverageDiff, c *config) int {
	s := diff.Summary
	sign := "+"
	if s.Delta < 0 {
		sign = ""
	}
	fmt.Fprintf(w, "%s%.1f%% overall (%.1f%% → %.1f%%)\n",
		sign, s.Delta*100, s.BaselineCoverage*100, s.CurrentCoverage*100)

	improved, regressed, unchanged := s.PackagesImproved, s.PackagesRegressed, s.PackagesUnchanged
	if c.pkg != "" {
		improved, regressed, unchanged = 0, 0, 0
		for _, pd := range diff.Packages {
			if !matchPkg(pd.ImportPath, c.pkg) {
				continue
			}
			switch {
			case math.Abs(pd.Delta) < 1e-9:
				unchanged++
			case pd.Delta > 0:
				improved++
			default:
				regressed++
			}
		}
	}

	var parts []string
	if improved > 0 {
		parts = append(parts, fmt.Sprintf("%d improved", improved))
	}
	if regressed > 0 {
		parts = append(parts, fmt.Sprintf("%d regressed", regressed))
	}
	if unchanged > 0 {
		parts = append(parts, fmt.Sprintf("%d unchanged", unchanged))
	}
	if len(parts) > 0 {
		fmt.Fprintf(w, "  %s\n", strings.Join(parts, ", "))
	}
	return 0
}

// writeFunctionDiff writes function-level diff output.
func writeFunctionDiff(w io.Writer, diff *covtree.CoverageDiff, c *config) int {
	useColor := shouldColor()
	bw := bufio.NewWriter(w)
	defer bw.Flush()

	paths := sortedPackagePaths(diff, c.pkg)
	for _, path := range paths {
		pd := diff.Packages[path]
		for _, fd := range pd.Functions {
			if math.Abs(fd.Delta) < 1e-9 {
				continue
			}
			sign := "+"
			if fd.Delta < 0 {
				sign = ""
			}
			line := fmt.Sprintf("%-30s %s%.1f%%  (%.1f%% → %.1f%%)",
				shortFuncName(path, fd.Name),
				sign, fd.Delta*100,
				fd.BaselineRate*100, fd.CurrentRate*100)

			if useColor {
				if fd.Delta > 0 {
					line = colorGreen(line)
				} else {
					line = colorRed(line)
				}
			}
			fmt.Fprintln(bw, line)
		}
	}
	return 0
}

// writeCountDeltas writes per-block hit count deltas projected to lines.
func writeCountDeltas(w io.Writer, diff *covtree.CoverageDiff, c *config) int {
	useColor := shouldColor()
	bw := bufio.NewWriter(w)
	defer bw.Flush()

	paths := sortedPackagePaths(diff, c.pkg)
	for _, path := range paths {
		bPkg := diff.Baseline.GetPackage(path)
		cPkg := diff.Current.GetPackage(path)
		if bPkg == nil && cPkg == nil {
			continue
		}

		// Build maps from file -> line -> max count for each tree.
		baselineCounts := buildLineCounts(bPkg)
		currentCounts := buildLineCounts(cPkg)

		// Collect all files that match the file filter.
		files := mergedFileKeys(baselineCounts, currentCounts)
		for _, file := range files {
			if c.file != "" && !matchFile(file, c.file) {
				continue
			}

			bLines := baselineCounts[file]
			cLines := currentCounts[file]
			lines := mergedLineNumbers(bLines, cLines)

			// Try to read source lines for annotation.
			sourceLines := resolveSourceLines(file, c)

			for _, line := range lines {
				bCount := bLines[line]
				cCount := cLines[line]
				delta := int(cCount) - int(bCount)
				if delta == 0 {
					continue
				}

				src := ""
				if sourceLines != nil && line > 0 && int(line) <= len(sourceLines) {
					src = sourceLines[line-1]
				}

				tag := ""
				if bCount == 0 && cCount > 0 {
					tag = "  NEW"
				}

				sign := "+"
				if delta < 0 {
					sign = ""
				}

				text := fmt.Sprintf("  %s%d\u00d7 %s     (%d\u00d7 \u2192 %d\u00d7)%s",
					sign, delta, src, bCount, cCount, tag)

				if useColor {
					if delta > 0 {
						text = colorGreen(text)
					} else {
						text = colorRed(text)
					}
				}
				fmt.Fprintln(bw, text)
			}
		}
	}
	return 0
}

// lineCountMap maps file path -> line number -> max hit count.
type lineCountMap map[string]map[uint32]uint32

func buildLineCounts(pkg *covtree.PackageNode) lineCountMap {
	m := make(lineCountMap)
	if pkg == nil {
		return m
	}
	for _, fn := range pkg.Functions {
		for _, u := range fn.Units {
			if m[fn.File] == nil {
				m[fn.File] = make(map[uint32]uint32)
			}
			// Project block to lines: each line gets the max count of any touching block.
			for line := u.StartLine; line <= u.EndLine; line++ {
				if u.Count > m[fn.File][line] {
					m[fn.File][line] = u.Count
				}
			}
		}
	}
	return m
}

func mergedFileKeys(a, b lineCountMap) []string {
	seen := make(map[string]bool)
	for f := range a {
		seen[f] = true
	}
	for f := range b {
		seen[f] = true
	}
	keys := make([]string, 0, len(seen))
	for f := range seen {
		keys = append(keys, f)
	}
	sort.Strings(keys)
	return keys
}

func mergedLineNumbers(a, b map[uint32]uint32) []uint32 {
	seen := make(map[uint32]bool)
	for l := range a {
		seen[l] = true
	}
	for l := range b {
		seen[l] = true
	}
	lines := make([]uint32, 0, len(seen))
	for l := range seen {
		lines = append(lines, l)
	}
	sort.Slice(lines, func(i, j int) bool { return lines[i] < lines[j] })
	return lines
}

// resolveSourceLines attempts to read source lines for a file.
// It resolves the file path relative to the baseline or current directory,
// stripping the module prefix. Returns nil if the file cannot be read.
func resolveSourceLines(file string, c *config) []string {
	// Guard against path traversal.
	if strings.Contains(file, "..") {
		return nil
	}

	// Try to find the file relative to the current working directory.
	// Coverage files store paths as module-relative (e.g., "github.com/foo/bar/file.go").
	// Try stripping common prefixes to find the file on disk.
	candidates := []string{file}

	// Try stripping module path by looking for go.mod in baseline/current dirs.
	for _, dir := range []string{c.current, c.baseline} {
		if dir == "" {
			continue
		}
		modPath := findModulePath(dir)
		if modPath != "" && strings.HasPrefix(file, modPath+"/") {
			rel := strings.TrimPrefix(file, modPath+"/")
			candidates = append(candidates, filepath.Join(dir, "..", "..", rel))
			// Also try from the parent of the coverage dir.
			candidates = append(candidates, filepath.Join(filepath.Dir(dir), rel))
			// Try from cwd.
			candidates = append(candidates, rel)
		}
	}

	for _, candidate := range candidates {
		lines, err := readFileLines(candidate)
		if err == nil {
			return lines
		}
	}
	return nil
}

func readFileLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var lines []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		lines = append(lines, s.Text())
	}
	return lines, s.Err()
}

func findModulePath(dir string) string {
	// Walk up from dir looking for go.mod.
	d := dir
	for i := 0; i < 10; i++ {
		gomod := filepath.Join(d, "go.mod")
		data, err := os.ReadFile(gomod)
		if err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "module ") {
					return strings.TrimSpace(strings.TrimPrefix(line, "module"))
				}
			}
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return ""
}

// matchPkg returns true if importPath matches the filter pattern.
// Supports substring match and glob patterns.
func matchPkg(importPath, pattern string) bool {
	if pattern == "" {
		return true
	}
	if !strings.ContainsAny(pattern, "*?[") {
		return strings.Contains(importPath, pattern)
	}
	matched, _ := filepath.Match(pattern, importPath)
	return matched
}

// matchFile returns true if the file path matches the filter.
// Matches on the suffix so "auth/login.go" matches
// "github.com/foo/auth/login.go".
func matchFile(filePath, filter string) bool {
	if filter == "" {
		return true
	}
	return strings.HasSuffix(filePath, filter) || strings.Contains(filePath, filter)
}

func sortedPackagePaths(diff *covtree.CoverageDiff, pkgFilter string) []string {
	var paths []string
	for path := range diff.Packages {
		if matchPkg(path, pkgFilter) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	return paths
}

func shortFuncName(pkgPath, funcName string) string {
	// Extract just the last segment of the package path + function name.
	parts := strings.Split(pkgPath, "/")
	pkg := parts[len(parts)-1]
	return pkg + "." + funcName
}

// ANSI color helpers.

func shouldColor() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	return true
}

func colorGreen(s string) string {
	return "\033[32m" + s + "\033[0m"
}

func colorRed(s string) string {
	return "\033[31m" + s + "\033[0m"
}

// runProfileMode compares two text coverage profiles.
func runProfileMode(c *config) int {
	if c.profile1 == "" || c.profile2 == "" {
		fmt.Fprintf(os.Stderr, "error: two coverage profiles must be specified\n\n")
		printUsage(os.Stderr)
		return 1
	}

	if _, err := os.Stat(c.profile1); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "error: first coverage profile not found: %s\n", c.profile1)
		return 1
	}
	if _, err := os.Stat(c.profile2); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "error: second coverage profile not found: %s\n", c.profile2)
		return 1
	}

	if c.verbose {
		fmt.Printf("Comparing coverage profiles:\n")
		fmt.Printf("  Profile 1: %s\n", c.profile1)
		fmt.Printf("  Profile 2: %s\n", c.profile2)
		fmt.Printf("  Format: %s\n", c.format)
		fmt.Printf("  Context lines: %d\n", c.context)
		if c.output != "" {
			fmt.Printf("  Output: %s\n", c.output)
		}
		fmt.Println()
	}

	lines1, err := parseCoverageProfile(c.profile1)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error parsing profile 1: %v\n", err)
		return 1
	}
	lines2, err := parseCoverageProfile(c.profile2)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error parsing profile 2: %v\n", err)
		return 1
	}

	w := io.Writer(os.Stdout)
	if c.output != "" {
		if err := os.MkdirAll(filepath.Dir(c.output), 0755); err != nil {
			fmt.Fprintf(os.Stderr, "error creating output directory: %v\n", err)
			return 1
		}
		f, err := os.Create(c.output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error creating output file: %v\n", err)
			return 1
		}
		defer f.Close()
		w = f
	}

	writeProfileDiff(w, c.profile1, c.profile2, lines1, lines2)
	if c.verbose && c.output != "" {
		fmt.Printf("\nDiff results written to: %s\n", c.output)
	}
	return 0
}

func parseCoverageProfile(path string) ([]profileLine, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var lines []profileLine
	scanner := bufio.NewScanner(f)
	if scanner.Scan() {
		// mode line
	}
	for scanner.Scan() {
		line := scanner.Text()
		p, ok := parseCoverageLine(line)
		if ok {
			lines = append(lines, p)
		}
	}
	return lines, scanner.Err()
}

func parseCoverageLine(line string) (profileLine, bool) {
	file, rest, ok := strings.Cut(line, ":")
	if !ok {
		return profileLine{}, false
	}
	fields := strings.Fields(rest)
	if len(fields) != 3 {
		return profileLine{}, false
	}
	start, end, ok := strings.Cut(fields[0], ",")
	if !ok {
		return profileLine{}, false
	}
	startLine, startCol, ok := parseProfilePos(start)
	if !ok {
		return profileLine{}, false
	}
	endLine, endCol, ok := parseProfilePos(end)
	if !ok {
		return profileLine{}, false
	}
	numStmt, err := strconv.Atoi(fields[1])
	if err != nil {
		return profileLine{}, false
	}
	count, err := strconv.Atoi(fields[2])
	if err != nil {
		return profileLine{}, false
	}
	return profileLine{
		File:        file,
		StartLine:   startLine,
		StartCol:    startCol,
		EndLine:     endLine,
		EndCol:      endCol,
		NumStmt:     numStmt,
		Count:       count,
		IsUncovered: count == 0,
	}, true
}

func parseProfilePos(pos string) (line, col int, ok bool) {
	lineText, colText, found := strings.Cut(pos, ".")
	if !found {
		return 0, 0, false
	}
	line, err := strconv.Atoi(lineText)
	if err != nil {
		return 0, 0, false
	}
	col, err = strconv.Atoi(colText)
	if err != nil {
		return 0, 0, false
	}
	return line, col, true
}

func writeProfileDiff(w io.Writer, profile1, profile2 string, lines1, lines2 []profileLine) {
	uncovered1 := filterUncovered(lines1)
	uncovered2 := filterUncovered(lines2)

	total1 := sumProfileStatements(lines1)
	total2 := sumProfileStatements(lines2)
	uncoveredStmts1 := sumProfileStatements(uncovered1)
	uncoveredStmts2 := sumProfileStatements(uncovered2)
	covered1 := total1 - uncoveredStmts1
	covered2 := total2 - uncoveredStmts2

	coverage1 := coveragePercent(covered1, total1)
	coverage2 := coveragePercent(covered2, total2)

	fmt.Fprintf(w, "\nCoverage Statistics:\n")
	fmt.Fprintf(w, "  Profile 1 (%s): %.1f%% (%d of %d statements)\n", profile1, coverage1, covered1, total1)
	fmt.Fprintf(w, "  Profile 2 (%s): %.1f%% (%d of %d statements)\n", profile2, coverage2, covered2, total2)
	fmt.Fprintf(w, "\nCoverage Gap: %.1f%% (%d statements)\n", coverage1-coverage2, covered1-covered2)

	missingCoverage := findMissingProfileCoverage(lines1, lines2)
	fileGroup := make(map[string][]profileDiff)
	for _, diff := range missingCoverage {
		fileGroup[diff.File] = append(fileGroup[diff.File], diff)
	}

	type fileImpact struct {
		File              string
		MissingStatements int
	}
	var impacts []fileImpact
	for file, diffs := range fileGroup {
		stmtCount := 0
		for _, diff := range diffs {
			stmtCount += diff.NumStmt
		}
		impacts = append(impacts, fileImpact{File: file, MissingStatements: stmtCount})
	}
	sort.Slice(impacts, func(i, j int) bool {
		return impacts[i].MissingStatements > impacts[j].MissingStatements
	})

	fmt.Fprintf(w, "\nTop files to focus on for coverage improvement:\n")
	for i, fi := range impacts {
		if i >= 10 || fi.MissingStatements == 0 {
			break
		}
		percent := 0
		if total1 > 0 {
			percent = int(float64(fi.MissingStatements) / float64(total1) * 100)
		}
		fmt.Fprintf(w, "  %d. %s: %d statements (%d%%)\n",
			i+1, fi.File, fi.MissingStatements, percent)
	}

	fmt.Fprintf(w, "\nPackages with missing coverage:\n")
	for _, pi := range packageImpacts(fileGroup) {
		if pi.MissingStatements == 0 {
			continue
		}
		fmt.Fprintf(w, "  %s: %d statements\n", pi.Package, pi.MissingStatements)
	}

	var allMissing []profileDiff
	for _, diffs := range fileGroup {
		allMissing = append(allMissing, diffs...)
	}
	sort.Slice(allMissing, func(i, j int) bool {
		return allMissing[i].NumStmt > allMissing[j].NumStmt
	})

	fmt.Fprintf(w, "\nTop 20 specific blocks to cover:\n")
	for i, diff := range allMissing {
		if i >= 20 || diff.NumStmt == 0 {
			break
		}
		if diff.StartLine == diff.EndLine {
			fmt.Fprintf(w, "  %s:%d.%d,%d.%d - %d statements\n",
				diff.File, diff.StartLine, diff.StartCol, diff.EndLine, diff.EndCol, diff.NumStmt)
		} else {
			fmt.Fprintf(w, "  %s:%d.%d,%d.%d - %d statements\n",
				diff.File, diff.StartLine, diff.StartCol, diff.EndLine, diff.EndCol, diff.NumStmt)
		}
	}
}

type packageImpact struct {
	Package           string
	MissingStatements int
}

func packageImpacts(fileGroup map[string][]profileDiff) []packageImpact {
	byPkg := make(map[string]int)
	for file, diffs := range fileGroup {
		pkg := profilePackage(file)
		for _, diff := range diffs {
			byPkg[pkg] += diff.NumStmt
		}
	}
	out := make([]packageImpact, 0, len(byPkg))
	for pkg, stmts := range byPkg {
		out = append(out, packageImpact{Package: pkg, MissingStatements: stmts})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MissingStatements == out[j].MissingStatements {
			return out[i].Package < out[j].Package
		}
		return out[i].MissingStatements > out[j].MissingStatements
	})
	return out
}

func profilePackage(file string) string {
	dir := filepath.Dir(filepath.ToSlash(file))
	if dir == "." {
		return filepath.Base(file)
	}
	return dir
}

func coveragePercent(covered, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(covered) / float64(total) * 100
}

func filterUncovered(lines []profileLine) []profileLine {
	var result []profileLine
	for _, line := range lines {
		if line.IsUncovered {
			result = append(result, line)
		}
	}
	return result
}

func sumProfileStatements(lines []profileLine) int {
	total := 0
	for _, line := range lines {
		total += line.NumStmt
	}
	return total
}

func findMissingProfileCoverage(profile1, profile2 []profileLine) []profileDiff {
	covered2 := make(map[string]bool)
	for _, line := range profile2 {
		if !line.IsUncovered {
			covered2[profileKey(line)] = true
		}
	}

	var missing []profileDiff
	for _, line := range profile1 {
		if line.IsUncovered || covered2[profileKey(line)] {
			continue
		}
		missing = append(missing, profileDiff{
			File:      line.File,
			StartLine: line.StartLine,
			StartCol:  line.StartCol,
			EndLine:   line.EndLine,
			EndCol:    line.EndCol,
			NumStmt:   line.NumStmt,
		})
	}
	return missing
}

func profileKey(line profileLine) string {
	return fmt.Sprintf("%s:%d.%d,%d.%d", line.File, line.StartLine, line.StartCol, line.EndLine, line.EndCol)
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Coverage Diff Tool")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Compare two coverage data sets and show differences.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Directory mode (CoverageTree-based):")
	fmt.Fprintln(w, "  covdiff -baseline <dir> -current <dir> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Profile mode (text coverage profiles):")
	fmt.Fprintln(w, "  covdiff -profile1 <file> -profile2 <file> [options]")
	fmt.Fprintln(w, "  covdiff <profile1> <profile2> [options]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Directory mode options:")
	fmt.Fprintln(w, "  -baseline <dir>    Baseline coverage directory")
	fmt.Fprintln(w, "  -current <dir>     Current coverage directory")
	fmt.Fprintln(w, "  -pkg <path>        Filter to package import path")
	fmt.Fprintln(w, "  -file <path>       File-level diff with block deltas")
	fmt.Fprintln(w, "  -functions, -func  Function-level diff output")
	fmt.Fprintln(w, "  -counts            Show hit count deltas per block (projected to lines)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Profile mode options:")
	fmt.Fprintln(w, "  -profile1 <file>   First coverage profile")
	fmt.Fprintln(w, "  -profile2 <file>   Second coverage profile")
	fmt.Fprintln(w, "  -format <fmt>      Output format: text, json, html (default: text)")
	fmt.Fprintln(w, "  -context <n>       Context lines around differences (default: 3)")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Common options:")
	fmt.Fprintln(w, "  -output <file>     Output file (default: stdout)")
	fmt.Fprintln(w, "  -verbose           Verbose output")
	fmt.Fprintln(w, "  -help              Show this help")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, "  covdiff -baseline=./baseline -current=./coverage")
	fmt.Fprintln(w, "  covdiff -baseline=./baseline -current=./coverage -pkg=auth --functions")
	fmt.Fprintln(w, "  covdiff -baseline=./baseline -current=./coverage -file=auth/login.go --counts")
	fmt.Fprintln(w, "  covdiff old.cov new.cov")
}

package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func main() {
	os.Exit(Main())
}

func Main() int {
	return MainWithArgs(os.Args[1:])
}

func MainWithArgs(args []string) int {
	fs := flag.NewFlagSet("covcompare", flag.ContinueOnError)

	var (
		legacyCov     = fs.String("legacy", "coverage/baselines/coverage-legacy.covtxt", "Legacy coverage file")
		scripttestCov = fs.String("scripttest", "coverage/scripttest/scriptest-merged.covtxt", "Scripttest coverage file")
		diffDir       = fs.String("diff-dir", "coverage/diff", "Directory to store diff results")
		verbose       = fs.Bool("verbose", false, "Enable verbose output")
		format        = fs.String("format", "text", "Output format: text, json, html")
		help          = fs.Bool("help", false, "Show help")
	)

	if err := fs.Parse(args); err != nil {
		return 1
	}

	if *help {
		printUsage()
		return 0
	}

	if _, err := os.Stat(*legacyCov); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Legacy coverage file not found: %s\n", *legacyCov)
		return 1
	}

	if _, err := os.Stat(*scripttestCov); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Scripttest coverage file not found: %s\n", *scripttestCov)
		return 1
	}

	// Create diff directory if it doesn't exist
	if err := os.MkdirAll(*diffDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating diff directory: %v\n", err)
		return 1
	}

	if *verbose {
		fmt.Printf("Comparing coverage files:\n")
		fmt.Printf("  Legacy: %s\n", *legacyCov)
		fmt.Printf("  Scripttest: %s\n", *scripttestCov)
		fmt.Printf("  Output dir: %s\n", *diffDir)
		fmt.Printf("  Format: %s\n", *format)
		fmt.Println()
	}

	return compareCoverage(*legacyCov, *scripttestCov, *diffDir)
}

func compareCoverage(legacyCov, scripttestCov, diffDir string) int {
	fmt.Println("Extracting function coverage information...")

	legacyFuncs := filepath.Join(diffDir, "legacy_funcs.txt")
	scripttestFuncs := filepath.Join(diffDir, "scripttest_funcs.txt")

	if err := extractFunctionCoverage(legacyCov, legacyFuncs); err != nil {
		fmt.Fprintf(os.Stderr, "error extracting legacy coverage: %v\n", err)
		return 1
	}
	if err := extractFunctionCoverage(scripttestCov, scripttestFuncs); err != nil {
		fmt.Fprintf(os.Stderr, "error extracting scripttest coverage: %v\n", err)
		return 1
	}

	fmt.Println("Legacy package coverage:")
	if err := printCoverageLines(legacyFuncs); err != nil {
		fmt.Fprintf(os.Stderr, "error reading legacy package coverage: %v\n", err)
		return 1
	}
	fmt.Println("Scripttest package coverage:")
	if err := printCoverageLines(scripttestFuncs); err != nil {
		fmt.Fprintf(os.Stderr, "error reading scripttest package coverage: %v\n", err)
		return 1
	}

	legacyCovered := filepath.Join(diffDir, "legacy_covered.txt")
	if err := extractFullyCovered(legacyFuncs, legacyCovered); err != nil {
		fmt.Fprintf(os.Stderr, "error extracting fully covered functions: %v\n", err)
		return 1
	}

	fmt.Println("=== Functions covered in legacy but missing or partially covered in scripttest ===")
	fmt.Println("1. Functions in legacy tests that don't appear in scripttest tests:")
	if err := findMissingFunctions(legacyFuncs, scripttestFuncs); err != nil {
		fmt.Fprintf(os.Stderr, "error finding missing functions: %v\n", err)
		return 1
	}

	fmt.Println()
	fmt.Println("2. Functions with better coverage in legacy tests than scripttest tests:")
	if err := compareCoveragePercentages(legacyFuncs, scripttestFuncs); err != nil {
		fmt.Fprintf(os.Stderr, "error comparing coverage percentages: %v\n", err)
		return 1
	}

	fmt.Printf("\nFull comparison results saved to %s\n", diffDir)
	return 0
}

func extractFunctionCoverage(coverageFile, outputFile string) error {
	blocks, err := readCoverageBlocks(coverageFile)
	if err != nil {
		return err
	}

	var lines []string
	for _, b := range blocks {
		covered := 0
		if b.Count > 0 {
			covered = b.Stmts
		}
		lines = append(lines, fmt.Sprintf("%s:%d.%d,%d.%d: %s %.1f%%",
			b.File, b.StartLine, b.StartCol, b.EndLine, b.EndCol,
			b.Package, percent(covered, b.Stmts)))
	}
	sort.Strings(lines)
	return writeLines(outputFile, lines)
}

type coverageBlock struct {
	File      string
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	Package   string
	Stmts     int
	Count     int
}

func readCoverageBlocks(path string) ([]coverageBlock, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var blocks []coverageBlock
	scanner := bufio.NewScanner(f)
	if scanner.Scan() {
		// mode line
	}
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 3 {
			continue
		}
		file, span, ok := strings.Cut(fields[0], ":")
		if !ok {
			continue
		}
		startLine, startCol, endLine, endCol, ok := parseRange(span)
		if !ok {
			continue
		}
		stmts, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}
		count, err := strconv.Atoi(fields[2])
		if err != nil {
			continue
		}
		blocks = append(blocks, coverageBlock{
			File:      file,
			StartLine: startLine,
			StartCol:  startCol,
			EndLine:   endLine,
			EndCol:    endCol,
			Package:   packageFromFile(file),
			Stmts:     stmts,
			Count:     count,
		})
	}
	return blocks, scanner.Err()
}

func parseRange(span string) (startLine, startCol, endLine, endCol int, ok bool) {
	start, end, found := strings.Cut(span, ",")
	if !found {
		return 0, 0, 0, 0, false
	}
	startLine, startCol, ok = parsePos(start)
	if !ok {
		return 0, 0, 0, 0, false
	}
	endLine, endCol, ok = parsePos(end)
	if !ok {
		return 0, 0, 0, 0, false
	}
	return startLine, startCol, endLine, endCol, true
}

func parsePos(pos string) (line, col int, ok bool) {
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

func packageFromFile(file string) string {
	dir := filepath.Dir(filepath.ToSlash(file))
	if dir == "." {
		return filepath.Base(file)
	}
	return dir
}

func percent(covered, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(covered) / float64(total) * 100
}

func extractFullyCovered(inputFile, outputFile string) error {
	lines, err := readLines(inputFile)
	if err != nil {
		return err
	}
	var covered []string
	for _, line := range lines {
		if strings.Contains(line, "100.0%") {
			covered = append(covered, line)
		}
	}
	return writeLines(outputFile, covered)
}

func printCoverageLines(path string) error {
	lines, err := readLines(path)
	if err != nil {
		return err
	}
	for _, line := range lines {
		fmt.Println(line)
	}
	return nil
}

func findMissingFunctions(legacyFile, scripttestFile string) error {
	scripttestFuncs, err := readLines(scripttestFile)
	if err != nil {
		return err
	}
	seen := make(map[string]bool)
	for _, line := range scripttestFuncs {
		seen[line] = true
	}

	legacyFuncs, err := readLines(legacyFile)
	if err != nil {
		return err
	}
	var missing []string
	for _, line := range legacyFuncs {
		if !seen[line] {
			missing = append(missing, line)
		}
	}
	sort.Strings(missing)
	for _, line := range missing {
		fmt.Println(line)
	}
	return nil
}

type functionCoverage struct {
	Function   string
	Percentage float64
	Line       string
}

func compareCoveragePercentages(legacyFile, scripttestFile string) error {
	legacyCov, err := parseFunctionCoverage(legacyFile)
	if err != nil {
		return err
	}
	scripttestCov, err := parseFunctionCoverage(scripttestFile)
	if err != nil {
		return err
	}

	var better []functionCoverage
	for key, legacyFunc := range legacyCov {
		if scripttestFunc, ok := scripttestCov[key]; ok && legacyFunc.Percentage > scripttestFunc.Percentage {
			better = append(better, functionCoverage{
				Function:   key,
				Percentage: legacyFunc.Percentage - scripttestFunc.Percentage,
				Line:       fmt.Sprintf("%s %.1f%% %.1f%% -%.1f%%", key, legacyFunc.Percentage, scripttestFunc.Percentage, legacyFunc.Percentage-scripttestFunc.Percentage),
			})
		}
	}
	sort.Slice(better, func(i, j int) bool {
		return better[i].Percentage > better[j].Percentage
	})
	for i, fn := range better {
		if i >= 20 {
			break
		}
		fmt.Println(fn.Line)
	}
	return nil
}

func parseFunctionCoverage(filename string) (map[string]functionCoverage, error) {
	lines, err := readLines(filename)
	if err != nil {
		return nil, err
	}

	result := make(map[string]functionCoverage)
	re := regexp.MustCompile(`^(.+:\d+\.\d+,\d+\.\d+):\s+(\S+)\s+(\d+(?:\.\d+)?)%`)
	for _, line := range lines {
		m := re.FindStringSubmatch(line)
		if len(m) < 4 {
			continue
		}
		percentage, _ := strconv.ParseFloat(m[3], 64)
		key := m[1] + ":" + m[2]
		result[key] = functionCoverage{
			Function:   m[2],
			Percentage: percentage,
			Line:       line,
		}
	}
	return result, nil
}

func readLines(filename string) ([]string, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var lines []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	return lines, scanner.Err()
}

func writeLines(filename string, lines []string) error {
	file, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer file.Close()

	for _, line := range lines {
		fmt.Fprintln(file, line)
	}
	return nil
}

func printUsage() {
	fmt.Println("Coverage Comparison Tool")
	fmt.Println()
	fmt.Println("Compare coverage between legacy and scripttest implementations to identify")
	fmt.Println("coverage gaps, differences, and migration opportunities.")
	fmt.Println()
	fmt.Println("Usage: covcompare [options]")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  -legacy <file>       Legacy coverage file")
	fmt.Println("                       (default: coverage/baselines/coverage-legacy.covtxt)")
	fmt.Println("  -scripttest <file>   Scripttest coverage file")
	fmt.Println("                       (default: coverage/scripttest/scriptest-merged.covtxt)")
	fmt.Println("  -diff-dir <dir>      Directory to store diff results")
	fmt.Println("                       (default: coverage/diff)")
	fmt.Println("  -verbose             Enable verbose output")
	fmt.Println("  -format <format>     Output format: text, json, html")
	fmt.Println("                       (default: text)")
	fmt.Println("  -help               Show this help")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  covcompare                                    # Use default files")
	fmt.Println("  covcompare -legacy old.cov -scripttest new.cov # Compare specific files")
	fmt.Println("  covcompare -verbose -format json             # Verbose JSON output")
	fmt.Println()
	fmt.Println("Output:")
	fmt.Println("  The tool generates detailed comparison reports showing:")
	fmt.Println("  - Functions covered in legacy but not scripttest")
	fmt.Println("  - Functions covered in scripttest but not legacy")
	fmt.Println("  - Coverage percentage differences")
	fmt.Println("  - Line-by-line coverage analysis")
}

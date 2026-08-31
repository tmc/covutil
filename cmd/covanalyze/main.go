package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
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
	fs := flag.NewFlagSet("covanalyze", flag.ContinueOnError)

	var (
		compare   = fs.Bool("compare", false, "Compare coverage between legacy and scripttest")
		analyze   = fs.Bool("analyze", false, "Run comprehensive coverage analysis")
		pattern   = fs.String("pattern", "", "Search for functions matching a pattern")
		missing   = fs.Bool("missing", false, "Show functions missing from scripttest coverage")
		uncovered = fs.Bool("uncovered", false, "Show uncovered functions")
		topTests  = fs.Bool("top-tests", false, "Show top tests by coverage contribution")
		goImpl    = fs.Bool("go", false, "Use Go-based implementation")
		profile   = fs.String("profile", "", "coverage profile to analyze with -go")
		format    = fs.String("format", "text", "output format for -go: text or json")
		help      = fs.Bool("help", false, "Show help")
	)

	if err := fs.Parse(args); err != nil {
		return 1
	}

	if *help || (!*compare && !*analyze && *pattern == "" && !*missing && !*uncovered && !*topTests) {
		printUsage()
		return 0
	}

	if *goImpl {
		return runGoImplementation(*compare, *analyze, *pattern, *missing, *uncovered, *topTests, *profile, *format)
	}

	return runShellImplementation(*compare, *analyze, *pattern, *missing, *uncovered, *topTests)
}

func printUsage() {
	fmt.Println("Coverage Analysis Tools")
	fmt.Println()
	fmt.Println("Usage: covanalyze [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  -compare                     Compare coverage between legacy and scripttest")
	fmt.Println("  -analyze                     Run comprehensive coverage analysis")
	fmt.Println("  -pattern <pattern>           Search for functions matching a pattern")
	fmt.Println("  -missing                     Show functions missing from scripttest coverage")
	fmt.Println("  -uncovered                   Show uncovered functions")
	fmt.Println("  -top-tests                   Show top tests by coverage contribution")
	fmt.Println("  -go                          Use Go-based implementation")
	fmt.Println("  -profile <file>              Coverage profile for -go analysis")
	fmt.Println("  -format <text|json>          Output format for -go analysis")
	fmt.Println("  -help                        Show this help")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  covanalyze -compare          # Compare coverage between test types")
	fmt.Println("  covanalyze -analyze          # Run comprehensive analysis")
	fmt.Println("  covanalyze -pattern crypto   # Find crypto functions coverage")
}

func runGoImplementation(compare, analyze bool, pattern string, missing, uncovered, topTests bool, profile, format string) int {
	if profile == "" {
		fmt.Fprintln(os.Stderr, "error: -go requires -profile")
		return 1
	}
	lines, err := parseProfile(profile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading profile: %v\n", err)
		return 1
	}
	summaries := summarizePackages(lines)
	if len(summaries) == 0 {
		fmt.Fprintln(os.Stderr, "error: no coverage blocks found")
		return 1
	}

	if compare {
		fmt.Fprintln(os.Stderr, "error: -compare requires covcompare")
		return 1
	}
	if topTests {
		fmt.Fprintln(os.Stderr, "error: -top-tests is not available for plain profiles")
		return 1
	}

	if pattern != "" {
		summaries = filterSummaries(summaries, pattern)
	}

	if missing || uncovered {
		if format == "json" {
			return writeJSON(os.Stdout, summaries, true)
		}
		writeUncovered(os.Stdout, summaries)
		return 0
	}

	if format == "json" {
		return writeJSON(os.Stdout, summaries, false)
	}
	writeSummary(os.Stdout, summaries)
	return 0
}

func runShellImplementation(compare, analyze bool, pattern string, missing, uncovered, topTests bool) int {
	var cmd *exec.Cmd
	switch {
	case compare:
		cmd = exec.Command("make", "-f", "Makefile.coverage", "coverage-compare")
	case analyze:
		cmd = exec.Command("make", "-f", "Makefile.coverage", "coverage-uncover-delta")
	case pattern != "":
		cmd = exec.Command("make", "-f", "Makefile.coverage", "coverage-for", "PATTERN="+pattern)
	case missing:
		cmd = exec.Command("make", "-f", "Makefile.coverage", "coverage-generate-missing-coverage-list")
	case uncovered:
		cmd = exec.Command("make", "-f", "Makefile.coverage", "coverage-uncover", "coverage-top-uncovered")
	case topTests:
		cmd = exec.Command("make", "-f", "Makefile.coverage", "coverage-list-significant")
	default:
		fmt.Fprintln(os.Stderr, "error: no valid command specified")
		return 1
	}

	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "error running command: %v\n", err)
		return 1
	}
	return 0
}

type profileBlock struct {
	File      string
	StartLine int
	StartCol  int
	EndLine   int
	EndCol    int
	Stmts     int
	Count     int
	Package   string
}

type packageSummary struct {
	Package string
	Files   map[string]bool
	Blocks  []profileBlock
	Total   int
	Covered int
}

func parseProfile(path string) ([]profileBlock, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var blocks []profileBlock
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
		blocks = append(blocks, profileBlock{
			File:      file,
			StartLine: startLine,
			StartCol:  startCol,
			EndLine:   endLine,
			EndCol:    endCol,
			Stmts:     stmts,
			Count:     count,
			Package:   packageFromFile(file),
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

func summarizePackages(blocks []profileBlock) []packageSummary {
	byPkg := make(map[string]*packageSummary)
	for _, b := range blocks {
		s := byPkg[b.Package]
		if s == nil {
			s = &packageSummary{Package: b.Package, Files: make(map[string]bool)}
			byPkg[b.Package] = s
		}
		s.Files[b.File] = true
		s.Blocks = append(s.Blocks, b)
		s.Total += b.Stmts
		if b.Count > 0 {
			s.Covered += b.Stmts
		}
	}

	out := make([]packageSummary, 0, len(byPkg))
	for _, s := range byPkg {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Package < out[j].Package
	})
	return out
}

func filterSummaries(in []packageSummary, pattern string) []packageSummary {
	var out []packageSummary
	for _, s := range in {
		if strings.Contains(s.Package, pattern) {
			out = append(out, s)
		}
	}
	return out
}

func writeSummary(w io.Writer, summaries []packageSummary) {
	fmt.Fprintln(w, "Package coverage:")
	for _, s := range summaries {
		fmt.Fprintf(w, "  %-32s %5.1f%% (%d/%d statements, %d files)\n",
			s.Package, percent(s.Covered, s.Total), s.Covered, s.Total, len(s.Files))
	}
}

func writeUncovered(w io.Writer, summaries []packageSummary) {
	fmt.Fprintln(w, "Packages with uncovered statements:")
	for _, s := range summaries {
		if s.Covered == s.Total {
			continue
		}
		fmt.Fprintf(w, "  %-32s %d uncovered statements\n", s.Package, s.Total-s.Covered)
	}
}

type packageSummaryJSON struct {
	Package             string      `json:"package"`
	Files               []string    `json:"files"`
	Blocks              []blockJSON `json:"blocks"`
	CoveredStatements   int         `json:"covered_statements"`
	TotalStatements     int         `json:"total_statements"`
	UncoveredStatements int         `json:"uncovered_statements"`
	Coverage            float64     `json:"coverage"`
}

type blockJSON struct {
	File       string `json:"file"`
	StartLine  int    `json:"start_line"`
	StartCol   int    `json:"start_col"`
	EndLine    int    `json:"end_line"`
	EndCol     int    `json:"end_col"`
	Statements int    `json:"statements"`
	Count      int    `json:"count"`
}

func writeJSON(w io.Writer, summaries []packageSummary, onlyUncovered bool) int {
	out := make([]packageSummaryJSON, 0, len(summaries))
	for _, s := range summaries {
		if onlyUncovered && s.Covered == s.Total {
			continue
		}
		files := make([]string, 0, len(s.Files))
		for file := range s.Files {
			files = append(files, file)
		}
		sort.Strings(files)
		blocks := make([]blockJSON, 0, len(s.Blocks))
		for _, b := range s.Blocks {
			blocks = append(blocks, blockJSON{
				File:       b.File,
				StartLine:  b.StartLine,
				StartCol:   b.StartCol,
				EndLine:    b.EndLine,
				EndCol:     b.EndCol,
				Statements: b.Stmts,
				Count:      b.Count,
			})
		}
		out = append(out, packageSummaryJSON{
			Package:             s.Package,
			Files:               files,
			Blocks:              blocks,
			CoveredStatements:   s.Covered,
			TotalStatements:     s.Total,
			UncoveredStatements: s.Total - s.Covered,
			Coverage:            percent(s.Covered, s.Total),
		})
	}
	if err := json.NewEncoder(w).Encode(out); err != nil {
		fmt.Fprintf(os.Stderr, "error writing json: %v\n", err)
		return 1
	}
	return 0
}

func percent(covered, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(covered) / float64(total) * 100
}

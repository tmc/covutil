// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/tmc/covutil/covtree"
)

var cmdAttr = &Command{
	UsageLine: "covtree attr -scripts=<glob> -script-coverage=<dir>",
	Short:     "show scripttest attribution in terminal",
	Long: `
Attr displays scripttest coverage attribution for each exec line
in txtar script files.

The -scripts flag specifies a glob pattern matching txtar files.
The -script-coverage flag specifies the directory containing
per-script coverage subdirectories (e.g., smoke/ for smoke.txtar).

Example:

	covtree attr -scripts='./testdata/*.txtar' -script-coverage=./coverage
`,
}

var (
	attrScriptsGlob = cmdAttr.Flag.String("scripts", "", "glob pattern for scripttest txtar files")
	attrCoverageDir = cmdAttr.Flag.String("script-coverage", "", "directory with per-script coverage subdirs")
)

func init() {
	cmdAttr.Run = runAttr
}

// attrScriptLine holds a classified line from a txtar script.
type attrScriptLine struct {
	number   int
	text     string
	kind     string // "command", "comment", "condition", "file-header", "file-content", "blank"
	executed bool
	coverage []attrPackageCoverage
}

// attrPackageCoverage summarizes coverage for one package from a single command.
type attrPackageCoverage struct {
	importPath   string
	coverageRate float64
	coveredLines int
	totalLines   int
}

var attrFileHeaderRe = regexp.MustCompile(`^-- .+ --$`)

// attrClassifyLine returns the kind for a scripttest line.
func attrClassifyLine(line string, inFileBody bool) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "blank"
	}
	if attrFileHeaderRe.MatchString(trimmed) {
		return "file-header"
	}
	if inFileBody {
		return "file-content"
	}
	if strings.HasPrefix(trimmed, "#") {
		return "comment"
	}
	if strings.HasPrefix(trimmed, "[") {
		return "condition"
	}
	return "command"
}

// attrParseScriptLines reads a txtar script and classifies each line.
func attrParseScriptLines(data []byte) []attrScriptLine {
	var lines []attrScriptLine
	scanner := bufio.NewScanner(bytes.NewReader(data))
	num := 0
	inFileBody := false
	for scanner.Scan() {
		num++
		text := scanner.Text()
		kind := attrClassifyLine(text, inFileBody)
		executed := kind == "command" || kind == "condition"
		lines = append(lines, attrScriptLine{
			number:   num,
			text:     text,
			kind:     kind,
			executed: executed,
		})
		if kind == "file-header" {
			inFileBody = true
		}
	}
	return lines
}

// attrCommandManifest mirrors the JSON written to cmd-N/manifest.json by scripttest.
type attrCommandManifest struct {
	Index     int      `json:"index"`
	Cmd       string   `json:"cmd"`
	Args      []string `json:"args"`
	ExitCode  int      `json:"exit_code"`
	PodStatus string   `json:"pod_status"`
	PodError  string   `json:"pod_error,omitempty"`
}

func parseCmdDirIndex(name string) (int, bool) {
	s, ok := strings.CutPrefix(name, "cmd-")
	if !ok || s == "" {
		return 0, false
	}
	idx, err := strconv.Atoi(s)
	if err != nil || idx < 0 {
		return 0, false
	}
	return idx, true
}

func readAttrCommandManifest(dir string) (attrCommandManifest, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return attrCommandManifest{}, false
	}
	var m attrCommandManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return attrCommandManifest{}, false
	}
	return m, true
}

func attrManifestTokens(m attrCommandManifest) []string {
	if len(m.Args) > 0 {
		tokens := make([]string, 0, 1+len(m.Args))
		tokens = append(tokens, m.Cmd)
		tokens = append(tokens, m.Args...)
		return tokens
	}
	if m.Cmd != "" {
		return attrParseScriptCommand(m.Cmd)
	}
	return nil
}

func attrFindMatchingLine(lineTokens [][]string, matched []bool, start int, want []string) int {
	for i := start; i < len(lineTokens); i++ {
		if !matched[i] && slices.Equal(lineTokens[i], want) {
			return i
		}
	}
	for i := 0; i < start && i < len(lineTokens); i++ {
		if !matched[i] && slices.Equal(lineTokens[i], want) {
			return i
		}
	}
	return -1
}

// attrParseScriptCommand tokenizes a scripttest line, stripping leading [cond]
// guards, leading "!" negation, trailing "&" background markers, and trailing
// comments. Single-quoted strings follow rsc.io/script conventions ('' escapes ').
func attrParseScriptCommand(line string) []string {
	var tokens []string
	var cur strings.Builder
	inToken := false
	inQuote := false

	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuote {
			if c == '\'' {
				if i+1 < len(line) && line[i+1] == '\'' {
					cur.WriteByte('\'')
					i++
				} else {
					inQuote = false
				}
			} else {
				cur.WriteByte(c)
			}
			continue
		}
		switch c {
		case '#':
			if !inToken {
				goto done
			}
			cur.WriteByte(c)
		case ' ', '\t', '\r':
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
		case '\'':
			inQuote = true
			inToken = true
		default:
			cur.WriteByte(c)
			inToken = true
		}
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}

done:
	for len(tokens) > 0 && strings.HasPrefix(tokens[0], "[") && strings.HasSuffix(tokens[0], "]") {
		tokens = tokens[1:]
	}
	if len(tokens) > 0 && tokens[0] == "!" {
		tokens = tokens[1:]
	}
	if len(tokens) > 0 && tokens[len(tokens)-1] == "&" {
		tokens = tokens[:len(tokens)-1]
	}
	return tokens
}

func loadAttrDirCoverage(dir string) []attrPackageCoverage {
	tree := covtree.NewCoverageTree()
	if err := tree.LoadFromNestedRepository(dir); err != nil {
		return nil
	}

	var coverage []attrPackageCoverage
	for _, pkg := range tree.Packages {
		coverage = append(coverage, attrPackageCoverage{
			importPath:   pkg.ImportPath,
			coverageRate: pkg.CoverageRate,
			coveredLines: pkg.CoveredLines,
			totalLines:   pkg.TotalLines,
		})
	}
	sort.Slice(coverage, func(i, j int) bool {
		return coverage[i].importPath < coverage[j].importPath
	})
	return coverage
}

// attrLoadPerCommandCoverage scans coverDir for cmd-N/ subdirectories
// and attaches coverage data to the corresponding lines in the script.
// When cmd-N/manifest.json is present, commands are matched by command text
// and arguments; otherwise legacy positional matching against "exec " lines is used.
func attrLoadPerCommandCoverage(lines []attrScriptLine, coverDir string) {
	entries, err := os.ReadDir(coverDir)
	if err != nil {
		return
	}

	type cmdDir struct {
		index int
		path  string
	}
	var dirs []cmdDir
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if idx, ok := parseCmdDirIndex(e.Name()); ok {
			dirs = append(dirs, cmdDir{idx, filepath.Join(coverDir, e.Name())})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].index < dirs[j].index })

	if len(dirs) == 0 {
		return
	}

	lineTokens := make([][]string, len(lines))
	var execLineIndices []int
	for i, line := range lines {
		if line.kind == "command" || line.kind == "condition" {
			lineTokens[i] = attrParseScriptCommand(line.text)
		}
		if line.kind == "command" && strings.HasPrefix(strings.TrimSpace(line.text), "exec ") {
			execLineIndices = append(execLineIndices, i)
		}
	}

	matchedLines := make([]bool, len(lines))
	nextSearchLine := 0

	for _, d := range dirs {
		if m, ok := readAttrCommandManifest(d.path); ok {
			want := attrManifestTokens(m)
			if len(want) == 0 {
				continue
			}
			lineIdx := attrFindMatchingLine(lineTokens, matchedLines, nextSearchLine, want)
			if lineIdx < 0 {
				continue
			}
			matchedLines[lineIdx] = true
			if lineIdx >= nextSearchLine {
				nextSearchLine = lineIdx + 1
			}
			if m.PodStatus == "absent" || m.PodStatus == "load_error" {
				continue
			}
			if cov := loadAttrDirCoverage(d.path); len(cov) > 0 {
				lines[lineIdx].coverage = cov
			}
			continue
		}

		// Legacy fallback: cmd-N maps to the Nth "exec " line.
		if d.index >= len(execLineIndices) {
			continue
		}
		lineIdx := execLineIndices[d.index]
		if cov := loadAttrDirCoverage(d.path); len(cov) > 0 {
			lines[lineIdx].coverage = cov
		}
	}
}

func runAttr(ctx context.Context, args []string) error {
	if *attrScriptsGlob == "" {
		return fmt.Errorf("must specify -scripts glob")
	}

	matches, err := filepath.Glob(*attrScriptsGlob)
	if err != nil {
		return fmt.Errorf("bad scripts glob: %w", err)
	}
	if len(matches) == 0 {
		return fmt.Errorf("no scripts matched: %s", *attrScriptsGlob)
	}

	coverageRoot := *attrCoverageDir

	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read script: %w", err)
		}

		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		lines := attrParseScriptLines(data)

		// Try per-script coverage directory.
		if coverageRoot != "" {
			scriptCovDir := filepath.Join(coverageRoot, name)
			if st, statErr := os.Stat(scriptCovDir); statErr == nil && st.IsDir() {
				attrLoadPerCommandCoverage(lines, scriptCovDir)
			}
		}

		fmt.Printf("%s:\n", filepath.Base(path))
		for _, line := range lines {
			renderAttrLine(line)
		}
		fmt.Println()
	}

	return nil
}

// renderAttrLine renders a single script line with ANSI coloring.
func renderAttrLine(line attrScriptLine) {
	prefix := fmt.Sprintf("  %3d  ", line.number)

	switch line.kind {
	case "blank":
		fmt.Println()
	case "comment":
		fmt.Printf("%s%s\n", prefix, dim(line.text))
	case "file-header", "file-content":
		fmt.Printf("%s%s\n", prefix, dim(line.text))
	case "command", "condition":
		covSummary := formatAttrCoverage(line.coverage)
		if covSummary != "" {
			fmt.Printf("%s%s  %s\n", prefix, green(line.text), covSummary)
		} else {
			fmt.Printf("%s%s\n", prefix, green(line.text))
		}
	default:
		fmt.Printf("%s%s\n", prefix, line.text)
	}
}

// formatAttrCoverage formats coverage summaries for an exec line.
func formatAttrCoverage(coverage []attrPackageCoverage) string {
	if len(coverage) == 0 {
		return ""
	}
	var parts []string
	for _, c := range coverage {
		// Use short package name (last path segment).
		short := c.importPath
		if i := strings.LastIndex(short, "/"); i >= 0 {
			short = short[i+1:]
		}
		parts = append(parts, fmt.Sprintf("%s: %.1f%%", short, c.coverageRate*100))
	}
	return dim("-> ") + yellow(strings.Join(parts, ", "))
}

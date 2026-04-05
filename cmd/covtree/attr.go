// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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

// attrLoadPerCommandCoverage scans coverDir for cmd-N/ subdirectories
// and attaches coverage data to the corresponding exec lines.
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
		var idx int
		if _, err := fmt.Sscanf(e.Name(), "cmd-%d", &idx); err == nil {
			dirs = append(dirs, cmdDir{idx, filepath.Join(coverDir, e.Name())})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].index < dirs[j].index })

	if len(dirs) == 0 {
		return
	}

	// Build index of exec lines.
	var execLineIndices []int
	for i, line := range lines {
		if line.kind == "command" && strings.HasPrefix(strings.TrimSpace(line.text), "exec ") {
			execLineIndices = append(execLineIndices, i)
		}
	}

	for _, d := range dirs {
		if d.index >= len(execLineIndices) {
			break
		}
		lineIdx := execLineIndices[d.index]

		tree := covtree.NewCoverageTree()
		if err := tree.LoadFromNestedRepository(d.path); err != nil {
			continue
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
		lines[lineIdx].coverage = coverage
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

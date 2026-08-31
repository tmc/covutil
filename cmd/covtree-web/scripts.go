package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/tmc/covutil/covtree"
)

// ScriptInfo holds metadata and coverage linkage for a scripttest file.
type ScriptInfo struct {
	Name     string       `json:"name"`
	Lines    []ScriptLine `json:"lines"`
	CoverDir string       `json:"cover_dir,omitempty"`
	Packages []string     `json:"packages"` // package import paths this script covers
}

// ScriptLine holds a single line from a scripttest file with classification.
type ScriptLine struct {
	Number   int               `json:"number"`
	Text     string            `json:"text"`
	Kind     string            `json:"kind"` // "command", "comment", "condition", "file-header", "blank"
	Executed bool              `json:"executed"`
	Coverage []PackageCoverage `json:"coverage,omitempty"` // per-command coverage for exec lines
}

// PackageCoverage summarizes coverage for one package from a single command.
type PackageCoverage struct {
	ImportPath   string  `json:"import_path"`
	CoverageRate float64 `json:"coverage_rate"`
	CoveredLines int     `json:"covered_lines"`
	TotalLines   int     `json:"total_lines"`
}

var fileHeaderRe = regexp.MustCompile(`^-- .+ --$`)

// classifyLine returns the Kind for a scripttest line.
// If inFileBody is true, the line follows a file-header and is part of embedded file content.
func classifyLine(line string, inFileBody bool) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return "blank"
	}
	if fileHeaderRe.MatchString(trimmed) {
		return "file-header"
	}
	if inFileBody {
		// Lines after a file-header are embedded file content, not commands.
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

// parseScriptLines reads a txtar-style script and classifies each line.
func parseScriptLines(data []byte) []ScriptLine {
	var lines []ScriptLine
	scanner := bufio.NewScanner(bytes.NewReader(data))
	num := 0
	inFileBody := false
	for scanner.Scan() {
		num++
		text := scanner.Text()
		kind := classifyLine(text, inFileBody)
		executed := kind == "command" || kind == "condition"
		lines = append(lines, ScriptLine{
			Number:   num,
			Text:     text,
			Kind:     kind,
			Executed: executed,
		})
		if kind == "file-header" {
			inFileBody = true
		}
	}
	return lines
}

// loadScripts finds txtar files matching pattern and builds ScriptInfo entries.
// If coverageRoot is non-empty, it is scanned for per-script coverage
// subdirectories named after each script (e.g., <coverageRoot>/help/ for
// help.txtar). Each subdirectory is loaded as an independent coverage tree
// to determine which packages the script exercises.
// If coverageRoot is empty, tree is used for metadata-based correlation.
func loadScripts(pattern string, tree *covtree.CoverageTree, coverageRoot string) (map[string]*ScriptInfo, error) {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	scripts := make(map[string]*ScriptInfo, len(matches))
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		info := &ScriptInfo{
			Name:  name,
			Lines: parseScriptLines(data),
		}

		// Try per-script coverage directory first.
		if coverageRoot != "" {
			scriptCovDir := filepath.Join(coverageRoot, name)
			if st, err := os.Stat(scriptCovDir); err == nil && st.IsDir() {
				info.CoverDir = scriptCovDir
				covTree := covtree.NewCoverageTree()
				if err := covTree.LoadFromNestedRepository(scriptCovDir); err == nil {
					for importPath := range covTree.Packages {
						info.Packages = append(info.Packages, importPath)
					}
				}
			}
		}

		// Fall back to metadata-based correlation.
		if len(info.Packages) == 0 {
			info.Packages = correlatePackages(name, tree)
		}

		// Attach per-command coverage if cmd-N/ subdirectories exist.
		loadPerCommandCoverage(info)

		scripts[name] = info
	}
	return scripts, nil
}

// loadPerCommandCoverage scans scriptCovDir for cmd-N/ subdirectories
// and attaches coverage data to the corresponding exec lines in the script.
// Command indices are assigned in order of exec/condition lines.
func loadPerCommandCoverage(info *ScriptInfo) {
	if info.CoverDir == "" {
		return
	}

	// Collect cmd-N directories sorted by index.
	entries, err := os.ReadDir(info.CoverDir)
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
			dirs = append(dirs, cmdDir{idx, filepath.Join(info.CoverDir, e.Name())})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].index < dirs[j].index })

	if len(dirs) == 0 {
		return
	}

	// Build index of exec lines (commands that run external binaries).
	// The Nth exec line in the script corresponds to cmd-N/.
	var execLineIndices []int
	for i, line := range info.Lines {
		if line.Kind == "command" && strings.HasPrefix(strings.TrimSpace(line.Text), "exec ") {
			execLineIndices = append(execLineIndices, i)
		}
	}

	// Correlate: cmd-N maps to the Nth exec line.
	for _, d := range dirs {
		if d.index >= len(execLineIndices) {
			break
		}
		lineIdx := execLineIndices[d.index]

		tree := covtree.NewCoverageTree()
		if err := tree.LoadFromNestedRepository(d.path); err != nil {
			continue
		}

		var coverage []PackageCoverage
		for _, pkg := range tree.Packages {
			coverage = append(coverage, PackageCoverage{
				ImportPath:   pkg.ImportPath,
				CoverageRate: pkg.CoverageRate,
				CoveredLines: pkg.CoveredLines,
				TotalLines:   pkg.TotalLines,
			})
		}
		sort.Slice(coverage, func(i, j int) bool {
			return coverage[i].ImportPath < coverage[j].ImportPath
		})
		info.Lines[lineIdx].Coverage = coverage
	}
}

// correlatePackages returns package import paths from the coverage tree
// that are associated with the named script via the script_name metadata label.
func correlatePackages(scriptName string, tree *covtree.CoverageTree) []string {
	if tree == nil {
		return nil
	}
	var pkgs []string
	for importPath, pkg := range tree.Packages {
		if pkg.Metadata != nil && pkg.Metadata["script_name"] == scriptName {
			pkgs = append(pkgs, importPath)
		}
	}
	if len(pkgs) == 0 {
		return nil
	}
	return pkgs
}

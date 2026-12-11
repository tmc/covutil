package main

import (
	"bufio"
	"bytes"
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
	"github.com/tmc/covutil/covtree/attribution"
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
	Number    int               `json:"number"`
	Text      string            `json:"text"`
	Kind      string            `json:"kind"` // "command", "comment", "condition", "file-header", "blank"
	Executed  bool              `json:"executed"`
	ExitCode  *int              `json:"exit_code,omitempty"`
	PodStatus string            `json:"pod_status,omitempty"`
	Coverage  []PackageCoverage `json:"coverage,omitempty"` // per-command coverage for exec lines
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
func parseScriptLines(data []byte) ([]ScriptLine, error) {
	lines := []ScriptLine{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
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
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

// loadScripts finds txtar files matching pattern and builds ScriptInfo entries.
// If coverageRoot is non-empty, it is scanned for per-script coverage
// subdirectories named after each script (e.g., <coverageRoot>/help/ for
// help.txtar). Each subdirectory is loaded as an independent coverage tree
// to determine which packages the script exercises.
// If coverageRoot is empty, tree is used for metadata-based correlation.
func loadScripts(pattern string, tree *covtree.CoverageTree, coverageRoot string) (map[string]*ScriptInfo, error) {
	scripts, _, err := loadScriptsWithAttribution(pattern, tree, coverageRoot)
	return scripts, err
}

// loadScriptsWithAttribution loads scripttest files like loadScripts and also
// populates an attribution.Graph with script-command edges for every covered
// block in each per-command cmd-N/ coverage directory.
func loadScriptsWithAttribution(pattern string, tree *covtree.CoverageTree, coverageRoot string) (map[string]*ScriptInfo, *attribution.Graph, error) {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil, nil, err
	}
	scripts := make(map[string]*ScriptInfo, len(matches))
	graph := attribution.NewGraph()
	for _, path := range matches {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, nil, err
		}
		name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
		lines, err := parseScriptLines(data)
		if err != nil {
			return nil, nil, fmt.Errorf("parse script %s: %w", path, err)
		}
		info := &ScriptInfo{
			Name:  name,
			Lines: lines,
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
					sort.Strings(info.Packages)
				}
			}
		}

		// Fall back to metadata-based correlation.
		if len(info.Packages) == 0 {
			info.Packages = correlatePackages(name, tree)
		}

		// Attach per-command coverage if cmd-N/ subdirectories exist.
		loadPerCommandCoverageWithGraph(info, graph)

		scripts[name] = info
	}
	return scripts, graph, nil
}

// commandManifest mirrors the JSON written to cmd-N/manifest.json by scripttest.
type commandManifest struct {
	Index     int      `json:"index"`
	Cmd       string   `json:"cmd"`
	Args      []string `json:"args"`
	ExitCode  int      `json:"exit_code"`
	PodStatus string   `json:"pod_status"`
	PodError  string   `json:"pod_error,omitempty"`
}

// loadPerCommandCoverage scans scriptCovDir for cmd-N/ subdirectories
// and attaches coverage data to the corresponding lines in the script.
// When cmd-N/manifest.json is present, commands are matched by command text
// and arguments so negated commands ("! exec"), skipped conditional commands
// ("[cond] exec"), and background commands ("exec &") align accurately.
// Legacy cmd-N/ directories without manifest.json fall back to positional
// matching against "exec " lines.
func loadPerCommandCoverage(info *ScriptInfo) {
	loadPerCommandCoverageWithGraph(info, nil)
}

func loadPerCommandCoverageWithGraph(info *ScriptInfo, graph *attribution.Graph) {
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
		if idx, ok := parseCmdDirIndex(e.Name()); ok {
			dirs = append(dirs, cmdDir{idx, filepath.Join(info.CoverDir, e.Name())})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].index < dirs[j].index })

	if len(dirs) == 0 {
		return
	}

	// Precompute parsed command tokens for manifest-based matching and
	// positional exec line indices for legacy fallback.
	lineTokens := make([][]string, len(info.Lines))
	var execLineIndices []int
	for i, line := range info.Lines {
		if line.Kind == "command" || line.Kind == "condition" {
			lineTokens[i] = parseScriptCommand(line.Text)
		}
		if line.Kind == "command" && strings.HasPrefix(strings.TrimSpace(line.Text), "exec ") {
			execLineIndices = append(execLineIndices, i)
		}
	}

	matchedLines := make([]bool, len(info.Lines))
	nextSearchLine := 0

	for _, d := range dirs {
		if m, ok := readCommandManifest(d.path); ok {
			want := manifestTokens(m)
			if len(want) == 0 {
				continue
			}
			lineIdx := findMatchingScriptLine(lineTokens, matchedLines, nextSearchLine, want)
			if lineIdx < 0 {
				continue
			}
			matchedLines[lineIdx] = true
			if lineIdx >= nextSearchLine {
				nextSearchLine = lineIdx + 1
			}
			exitCode := m.ExitCode
			info.Lines[lineIdx].ExitCode = &exitCode
			info.Lines[lineIdx].PodStatus = m.PodStatus
			if m.PodStatus == "absent" || m.PodStatus == "load_error" {
				continue
			}
			if cmdTree, cov := loadDirCoverageTree(d.path); len(cov) > 0 {
				info.Lines[lineIdx].Coverage = cov
				addCommandAttribution(graph, cmdTree, info.Name, d.index, strings.Join(want, " "))
			}
			continue
		}

		// Legacy fallback: cmd-N maps to the Nth "exec " line.
		if d.index >= len(execLineIndices) {
			continue
		}
		lineIdx := execLineIndices[d.index]
		if cmdTree, cov := loadDirCoverageTree(d.path); len(cov) > 0 {
			info.Lines[lineIdx].Coverage = cov
			addCommandAttribution(graph, cmdTree, info.Name, d.index, strings.TrimSpace(info.Lines[lineIdx].Text))
		}
	}
}

func readCommandManifest(dir string) (commandManifest, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return commandManifest{}, false
	}
	var m commandManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return commandManifest{}, false
	}
	return m, true
}

func manifestTokens(m commandManifest) []string {
	if len(m.Args) > 0 {
		tokens := make([]string, 0, 1+len(m.Args))
		tokens = append(tokens, m.Cmd)
		tokens = append(tokens, m.Args...)
		return tokens
	}
	if m.Cmd != "" {
		return parseScriptCommand(m.Cmd)
	}
	return nil
}

func findMatchingScriptLine(lineTokens [][]string, matched []bool, start int, want []string) int {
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

// parseScriptCommand tokenizes a scripttest line, stripping leading [cond]
// guards, leading "!" negation, trailing "&" background markers, and trailing
// comments. Single-quoted strings follow rsc.io/script conventions (” escapes ').
func parseScriptCommand(line string) []string {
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

func loadDirCoverageTree(dir string) (*covtree.CoverageTree, []PackageCoverage) {
	tree := covtree.NewCoverageTree()
	if err := tree.LoadFromNestedRepository(dir); err != nil {
		return nil, nil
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
	return tree, coverage
}

func addCommandAttribution(graph *attribution.Graph, tree *covtree.CoverageTree, scriptName string, cmdIndex int, display string) {
	if graph == nil || tree == nil {
		return
	}
	id := fmt.Sprintf("%s#cmd-%d", scriptName, cmdIndex)
	if display == "" {
		display = id
	}
	attr := attribution.Attributor{
		Kind:    attribution.AttributorScriptCommand,
		ID:      id,
		Display: display,
		Parent:  scriptName,
	}
	snapID := fmt.Sprintf("%s/cmd-%d", scriptName, cmdIndex)
	for _, pkg := range tree.Packages {
		for _, fn := range pkg.Functions {
			for _, u := range fn.Units {
				if u.Count == 0 {
					continue
				}
				graph.AddEdge(attribution.Edge{
					Block: attribution.BlockKey{
						ImportPath: pkg.ImportPath,
						File:       fn.File,
						StartLine:  u.StartLine,
						StartCol:   u.StartCol,
						EndLine:    u.EndLine,
						EndCol:     u.EndCol,
					},
					Attributor: attr,
					SnapshotID: snapID,
					Count:      u.Count,
				})
			}
		}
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
	sort.Strings(pkgs)
	return pkgs
}

func parseCmdDirIndex(name string) (int, bool) {
	s, ok := strings.CutPrefix(name, "cmd-")
	if !ok || s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	idx, err := strconv.Atoi(s)
	if err != nil || idx < 0 {
		return 0, false
	}
	return idx, true
}

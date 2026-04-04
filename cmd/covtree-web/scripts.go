package main

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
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
	Number   int    `json:"number"`
	Text     string `json:"text"`
	Kind     string `json:"kind"` // "command", "comment", "condition", "file-header", "blank"
	Executed bool   `json:"executed"`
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
		return "command"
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
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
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
// If tree is non-nil, coverage correlation is attempted.
func loadScripts(pattern string, tree *covtree.CoverageTree) (map[string]*ScriptInfo, error) {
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
			Name:     name,
			Lines:    parseScriptLines(data),
			Packages: correlatePackages(name, tree),
		}
		scripts[name] = info
	}
	return scripts, nil
}

// correlatePackages returns package import paths from the coverage tree
// that are associated with the named script. For now this uses a simple
// heuristic: scan package metadata for a script_name label matching the
// script name. If no metadata match is found, return nil.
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

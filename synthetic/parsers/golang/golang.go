// Package golang provides a parser for Go source files.
package golang

import (
	"regexp"
	"strings"
)

// Parser handles Go source files.
type Parser struct{}

// Name returns the parser name.
func (p *Parser) Name() string { return "go" }

// Extensions returns supported file extensions and aliases.
func (p *Parser) Extensions() []string {
	return []string{".go", "golang", "go"}
}

// Description returns the parser description.
func (p *Parser) Description() string {
	return "Go source syntax including imports, functions, control flow, assignments, and calls"
}

// ParseScript analyzes Go source and identifies executable lines.
func (p *Parser) ParseScript(content string) map[int]string {
	lines := strings.Split(content, "\n")
	commands := make(map[int]string)
	inBlockComment := false

	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		if inBlockComment {
			if strings.Contains(trimmed, "*/") {
				inBlockComment = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "/*") {
			if !strings.Contains(trimmed, "*/") {
				inBlockComment = true
			}
			continue
		}

		if idx := strings.Index(trimmed, "//"); idx >= 0 {
			trimmed = strings.TrimSpace(trimmed[:idx])
		}
		if p.IsExecutable(trimmed) {
			commands[lineNum] = trimmed
		}
	}

	return commands
}

// IsExecutable reports whether line is executable Go source.
func (p *Parser) IsExecutable(line string) bool {
	if line == "" || strings.HasPrefix(line, "//") || line == "{" || line == "}" {
		return false
	}

	patterns := []string{
		`^import\s+`, // import declaration
		`^func\s+`,   // function or method declaration
		`^(if|for|switch|select|case|default|go|defer)\b`, // control flow
		`^return\b`,                            // return
		`^var\s+`,                              // var declaration
		`^const\s+`,                            // const declaration
		`^[A-Za-z_][A-Za-z0-9_]*\s*:=`,         // short declaration
		`^[A-Za-z_][A-Za-z0-9_.]*\s*=`,         // assignment
		`^[A-Za-z_][A-Za-z0-9_.]*\s*(\+\+|--)`, // inc/dec
		`^[A-Za-z_][A-Za-z0-9_.]*\s*\(`,        // call
	}

	for _, pattern := range patterns {
		if matched, _ := regexp.MatchString(pattern, line); matched {
			return true
		}
	}
	return false
}

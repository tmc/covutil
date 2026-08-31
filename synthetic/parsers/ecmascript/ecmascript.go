// Package ecmascript provides parsers for JavaScript and TypeScript files.
package ecmascript

import (
	"regexp"
	"strings"
)

// JavaScript parses JavaScript source.
type JavaScript struct{}

// Name returns the parser name.
func (p *JavaScript) Name() string { return "javascript" }

// Extensions returns supported JavaScript extensions and aliases.
func (p *JavaScript) Extensions() []string {
	return []string{".js", ".jsx", "javascript", "js", "jsx"}
}

// Description returns the parser description.
func (p *JavaScript) Description() string {
	return "JavaScript syntax including imports, functions, classes, assignments, and calls"
}

// ParseScript analyzes JavaScript content and identifies executable lines.
func (p *JavaScript) ParseScript(content string) map[int]string {
	return parse(content, p.IsExecutable)
}

// IsExecutable reports whether line is executable JavaScript.
func (p *JavaScript) IsExecutable(line string) bool {
	return isExecutable(line)
}

// TypeScript parses TypeScript source.
type TypeScript struct{}

// Name returns the parser name.
func (p *TypeScript) Name() string { return "typescript" }

// Extensions returns supported TypeScript extensions and aliases.
func (p *TypeScript) Extensions() []string {
	return []string{".ts", ".tsx", "typescript", "ts", "tsx"}
}

// Description returns the parser description.
func (p *TypeScript) Description() string {
	return "TypeScript syntax including imports, exports, types, classes, awaits, and calls"
}

// ParseScript analyzes TypeScript content and identifies executable lines.
func (p *TypeScript) ParseScript(content string) map[int]string {
	return parse(content, p.IsExecutable)
}

// IsExecutable reports whether line is executable TypeScript.
func (p *TypeScript) IsExecutable(line string) bool {
	return isExecutable(line)
}

func parse(content string, executable func(string) bool) map[int]string {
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

		trimmed = stripLineComment(trimmed)
		if executable(trimmed) {
			commands[lineNum] = trimmed
		}
	}

	return commands
}

func stripLineComment(line string) string {
	inSingle := false
	inDouble := false
	inBacktick := false
	escaped := false
	for i := 0; i+1 < len(line); i++ {
		c := line[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		switch c {
		case '\'':
			if !inDouble && !inBacktick {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle && !inBacktick {
				inDouble = !inDouble
			}
		case '`':
			if !inSingle && !inDouble {
				inBacktick = !inBacktick
			}
		case '/':
			if !inSingle && !inDouble && !inBacktick && line[i+1] == '/' {
				return strings.TrimSpace(line[:i])
			}
		}
	}
	return strings.TrimSpace(line)
}

func isExecutable(line string) bool {
	if line == "" || strings.HasPrefix(line, "//") {
		return false
	}

	patterns := []string{
		`^import\s+`, // import statement
		`^export\s+`, // export statement
		`^(async\s+)?function\s+[A-Za-z_$][A-Za-z0-9_$]*`,      // function declaration
		`^class\s+[A-Za-z_$][A-Za-z0-9_$]*`,                    // class declaration
		`^(if|else\s+if|for|while|switch|try|catch|finally)\b`, // control flow
		`^(const|let|var)\s+[A-Za-z_$][A-Za-z0-9_$]*`,          // declaration
		`^[A-Za-z_$][A-Za-z0-9_$.]*\s*=`,                       // assignment
		`^[A-Za-z_$][A-Za-z0-9_$.]*\s*(\+\+|--)`,               // increment/decrement
		`^await\s+`,                                            // top-level await
		`^return\b`,                                            // return
		`^throw\b`,                                             // throw
		`^new\s+[A-Za-z_$][A-Za-z0-9_$.]*\s*\(`,                // construction
		`^[A-Za-z_$][A-Za-z0-9_$.]*\s*\(`,                      // call
		`^[A-Za-z_$][A-Za-z0-9_$]*\s*:\s*[^=]+=>`,              // typed arrow callback
	}

	for _, pattern := range patterns {
		if matched, _ := regexp.MatchString(pattern, line); matched {
			return true
		}
	}
	return false
}

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// readModulePath reads go.mod from dir and returns the module path.
func readModulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module") && len(line) > len("module") && (line[len("module")] == ' ' || line[len("module")] == '\t') {
			mod := strings.TrimSpace(line[len("module"):])
			if unq, err := strconv.Unquote(mod); err == nil {
				mod = unq
			}
			if mod != "" {
				return mod, nil
			}
		}
	}
	return "", fmt.Errorf("no module directive in go.mod")
}

// normalizeCoverageFilePath normalizes a -file argument (relative or full
// import path) to match coverage data file paths.
func normalizeCoverageFilePath(file, modulePath string) string {
	clean := filepath.ToSlash(filepath.Clean(file))
	clean = strings.TrimPrefix(clean, "./")
	if strings.HasPrefix(clean, "/") {
		return clean
	}
	if modulePath != "" && !strings.HasPrefix(clean, modulePath+"/") && clean != modulePath {
		return modulePath + "/" + clean
	}
	return clean
}

func isOutsideDir(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel)
}

// resolveSourceFile maps a coverage file path (e.g. "github.com/x/y/pkg/file.go")
// to a local filesystem path relative to srcDir, stripping the module prefix.
// It guards against path traversal and symlink escapes outside srcDir.
func resolveSourceFile(file, modulePath, srcDir string) (string, error) {
	rel := file
	if modulePath != "" && strings.HasPrefix(file, modulePath+"/") {
		rel = strings.TrimPrefix(file, modulePath+"/")
	}

	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("path outside source directory: %s", file)
	}

	absDir, err := filepath.Abs(srcDir)
	if err != nil {
		return "", fmt.Errorf("resolve source dir: %w", err)
	}
	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return "", fmt.Errorf("resolve source dir: %w", err)
	}

	absPath := filepath.Join(absDir, filepath.FromSlash(rel))
	resolved, err := filepath.Rel(absDir, absPath)
	if err != nil || isOutsideDir(resolved) {
		return "", fmt.Errorf("path outside source directory: %s", file)
	}

	realPath, err := filepath.EvalSymlinks(absPath)
	if err == nil {
		realRel, relErr := filepath.Rel(realDir, realPath)
		if relErr != nil || isOutsideDir(realRel) {
			return "", fmt.Errorf("path outside source directory: %s", file)
		}
		return absPath, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("resolve source file: %w", err)
	}
	// Reject dangling symlinks (EvalSymlinks returns ErrNotExist for them).
	if fi, lerr := os.Lstat(absPath); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("path outside source directory: %s", file)
	}

	return absPath, nil
}

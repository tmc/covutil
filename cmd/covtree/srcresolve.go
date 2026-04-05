// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// readModulePath reads go.mod from dir and returns the module path.
func readModulePath(dir string) (string, error) {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return "", fmt.Errorf("read go.mod: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module ")), nil
		}
	}
	return "", fmt.Errorf("no module directive in go.mod")
}

// resolveSourceFile maps a coverage file path (e.g. "github.com/x/y/pkg/file.go")
// to a local filesystem path relative to srcDir, stripping the module prefix.
// It guards against path traversal outside srcDir.
func resolveSourceFile(file, modulePath, srcDir string) (string, error) {
	rel := file
	if strings.HasPrefix(file, modulePath+"/") {
		rel = strings.TrimPrefix(file, modulePath+"/")
	}

	// Reject paths that start with / or contain ..
	if filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", fmt.Errorf("path outside source directory: %s", file)
	}

	absDir, err := filepath.Abs(srcDir)
	if err != nil {
		return "", fmt.Errorf("resolve source dir: %w", err)
	}

	absPath := filepath.Join(absDir, filepath.FromSlash(rel))

	// Double-check the resolved path is under srcDir.
	resolved, err := filepath.Rel(absDir, absPath)
	if err != nil || strings.HasPrefix(resolved, "..") {
		return "", fmt.Errorf("path outside source directory: %s", file)
	}

	return absPath, nil
}

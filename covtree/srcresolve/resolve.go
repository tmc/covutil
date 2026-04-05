// Package srcresolve maps coverage file paths to filesystem paths.
//
// It reads go.mod to determine the module path, then strips that prefix
// from coverage import paths to produce relative paths within the source
// directory. Path traversal outside the source directory is rejected.
package srcresolve

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Resolver maps coverage file paths to absolute filesystem paths.
type Resolver struct {
	SrcDir     string
	ModulePath string
}

// NewResolver reads go.mod from srcDir to determine the module path.
func NewResolver(srcDir string) (*Resolver, error) {
	absDir, err := filepath.Abs(srcDir)
	if err != nil {
		return nil, fmt.Errorf("resolve source directory: %w", err)
	}

	modPath, err := readModulePath(absDir)
	if err != nil {
		return nil, err
	}

	return &Resolver{
		SrcDir:     absDir,
		ModulePath: modPath,
	}, nil
}

// Resolve maps a coverage file path to an absolute filesystem path.
// The coveragePath typically looks like "github.com/tmc/covutil/covtree/diff.go".
// It strips the module path prefix, converts to a filesystem path, and
// verifies the result does not escape srcDir.
func (r *Resolver) Resolve(coveragePath string) (string, error) {
	relPath := coveragePath
	if strings.HasPrefix(coveragePath, r.ModulePath+"/") {
		relPath = strings.TrimPrefix(coveragePath, r.ModulePath+"/")
	} else if coveragePath == r.ModulePath {
		relPath = "."
	}

	absPath := filepath.Join(r.SrcDir, filepath.FromSlash(relPath))
	rel, err := filepath.Rel(r.SrcDir, absPath)
	if err != nil {
		return "", fmt.Errorf("resolve path: %w", err)
	}
	if strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("path outside source directory: %s", coveragePath)
	}

	return absPath, nil
}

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
	return "", fmt.Errorf("no module directive found in %s/go.mod", dir)
}

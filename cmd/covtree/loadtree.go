package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/tmc/covutil/covtree"
)

// loadCoverageTree loads a CoverageTree from the given path.
// If the path looks like a file (has a known extension), it loads as a profile.
// Otherwise it tries loading as a nested repository directory.
func loadCoverageTree(path string) (*covtree.CoverageTree, error) {
	tree := covtree.NewCoverageTree()

	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", path, err)
	}

	if !info.IsDir() && (strings.HasSuffix(path, ".cov") || strings.HasSuffix(path, ".out")) {
		if err := tree.LoadFromProfile(path); err != nil {
			return nil, fmt.Errorf("load profile %s: %w", path, err)
		}
		return tree, nil
	}

	if err := tree.LoadFromNestedRepository(path); err != nil {
		return nil, fmt.Errorf("load directory %s: %w", path, err)
	}
	return tree, nil
}

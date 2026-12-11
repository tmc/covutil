// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"sort"
	"text/tabwriter"

	"github.com/tmc/covutil/covtree"
)

var cmdPercent = &Command{
	UsageLine: "covtree percent -i=<directory>",
	Short:     "report coverage percentages by package",
	Long: `
Percent reports the coverage percentage for each package found in the
specified input directory tree.

The -i flag specifies a directory to scan recursively for coverage data.
The directory can contain nested subdirectories with coverage data files
produced by running "go build -cover" or similar. All found coverage
directories will be processed.

The -o flag specifies an output file. If not specified, output is written
to stdout.

Example:

	covtree percent -i=./coverage-repo
	covtree percent -i=/path/to/nested/coverage -o=coverage.out
`,
}

var (
	percentInputDir = cmdPercent.Flag.String("i", "", "input directory to scan recursively for coverage data")
	percentOutput   = cmdPercent.Flag.String("o", "", "output file (default stdout)")
)

func init() {
	cmdPercent.Run = runPercent
}

func runPercent(ctx context.Context, args []string) error {
	if *percentInputDir == "" {
		return fmt.Errorf("must specify input directory with -i flag")
	}

	// Validate directory exists
	if _, err := os.Stat(*percentInputDir); os.IsNotExist(err) {
		return fmt.Errorf("input directory does not exist: %s", *percentInputDir)
	}

	// Load coverage data - try direct directory first, then nested repository
	tree := covtree.NewCoverageTree()

	// Check if the input directory itself contains coverage files
	dirs, err := covtree.ScanForCoverageDirectories(*percentInputDir)
	if err != nil {
		return fmt.Errorf("failed to scan for coverage directories: %v", err)
	}

	// If the input directory itself is the only coverage directory found, load it directly
	if len(dirs) == 1 && dirs[0] == *percentInputDir {
		if err := tree.LoadFromDirectory(*percentInputDir); err != nil {
			return fmt.Errorf("failed to load coverage data from %s: %v", *percentInputDir, err)
		}
	} else {
		// Otherwise use nested repository loading
		if err := tree.LoadFromNestedRepository(*percentInputDir); err != nil {
			return fmt.Errorf("failed to load coverage data from %s: %v", *percentInputDir, err)
		}
	}

	// Prepare output
	if *percentOutput != "" {
		f, err := os.Create(*percentOutput)
		if err != nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
		writeErr := writePercentReport(f, tree)
		closeErr := f.Close()
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}

	return writePercentReport(os.Stdout, tree)
}

func writePercentReport(w io.Writer, tree *covtree.CoverageTree) error {
	packages := make([]*covtree.PackageNode, 0, len(tree.Packages))
	for _, pkg := range tree.Packages {
		packages = append(packages, pkg)
	}
	sort.Slice(packages, func(i, j int) bool {
		return packages[i].ImportPath < packages[j].ImportPath
	})

	tw := tabwriter.NewWriter(w, 0, 8, 2, ' ', 0)
	for _, pkg := range packages {
		fmt.Fprintf(tw, "%s\tcoverage: %.1f%% of statements\n",
			pkg.ImportPath, pkg.CoverageRate*100)
	}
	summary := tree.Summary()
	fmt.Fprintf(tw, "total:\tcoverage: %.1f%% of statements\n",
		summary.CoverageRate*100)

	return tw.Flush()
}

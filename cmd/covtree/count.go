// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/tmc/covutil/covtree"
)

var cmdCount = &Command{
	UsageLine: "covtree count -i=<directory> -file=<path>",
	Short:     "report per-line hit counts",
	Long: `
Count reports the execution count for each line in the specified file.

The -i flag specifies a directory to scan recursively for coverage data.
The -file flag specifies the source file path as it appears in coverage
data (e.g., github.com/x/y/pkg/file.go).
The -src flag specifies the source directory containing go.mod (default ".").

Blocks are the canonical coverage unit. Line counts are projections:
each line shows the maximum hit count of any block touching that line.

Example:

	covtree count -i=./coverage -file=auth/login.go -src=.
`,
}

var (
	countInputDir = cmdCount.Flag.String("i", "", "input directory to scan for coverage data")
	countFile     = cmdCount.Flag.String("file", "", "source file path (as in coverage data)")
	countSrcDir   = cmdCount.Flag.String("src", ".", "source directory containing go.mod")
)

func init() {
	cmdCount.Run = runCount
}

func runCount(ctx context.Context, args []string) error {
	if *countInputDir == "" {
		return fmt.Errorf("must specify input directory with -i flag")
	}
	if *countFile == "" {
		return fmt.Errorf("must specify file with -file flag")
	}

	tree := covtree.NewCoverageTree()
	if err := tree.LoadFromNestedRepository(*countInputDir); err != nil {
		return fmt.Errorf("load coverage: %w", err)
	}

	modulePath, err := readModulePath(*countSrcDir)
	if err != nil {
		return fmt.Errorf("detect module: %w", err)
	}

	// Resolve the file argument to match coverage data file paths.
	// Accept both full import path form and relative form.
	filePath := *countFile
	if !strings.Contains(filePath, modulePath) {
		// Assume relative; prepend module path.
		filePath = modulePath + "/" + strings.TrimPrefix(filePath, "/")
	}

	// Collect blocks for the target file.
	lineCounts := collectLineCounts(tree, filePath)
	if len(lineCounts) == 0 {
		return fmt.Errorf("no coverage data for file: %s", filePath)
	}

	// Read the source file for display.
	srcPath, err := resolveSourceFile(filePath, modulePath, *countSrcDir)
	if err != nil {
		return fmt.Errorf("resolve source: %w", err)
	}

	f, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open source: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		text := scanner.Text()
		count, hasCoverage := lineCounts[uint32(lineNum)]
		if hasCoverage {
			prefix := fmt.Sprintf("%3d", count)
			fmt.Printf("  %s %s\n", coverageColor(prefix+"\u00d7", count), text)
		} else {
			fmt.Printf("       %s\n", dim(text))
		}
	}
	return scanner.Err()
}

// collectLineCounts builds a map from line number to maximum hit count
// across all blocks touching that line for the given file.
// Every line touched by a block appears in the map (even with count 0).
func collectLineCounts(tree *covtree.CoverageTree, file string) map[uint32]uint32 {
	counts := make(map[uint32]uint32)
	for _, pkg := range tree.Packages {
		for _, fn := range pkg.Functions {
			if fn.File != file {
				continue
			}
			for _, u := range fn.Units {
				for line := u.StartLine; line <= u.EndLine; line++ {
					prev, exists := counts[line]
					if !exists || u.Count > prev {
						counts[line] = u.Count
					}
				}
			}
		}
	}
	return counts
}

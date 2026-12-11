// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
)

var cmdSrc = &Command{
	UsageLine: "covtree src -i=<directory> -src=<dir> -file=<path>",
	Short:     "show source with coverage coloring",
	Long: `
Src displays a source file with ANSI color overlays indicating coverage.

Green lines are covered, red lines are uncovered, and bold green indicates
higher hit counts. Lines without coverage data are dimmed.

The -i flag specifies a directory to scan recursively for coverage data.
The -file flag specifies the source file path (as in coverage data).
The -src flag specifies the source directory containing go.mod (default ".").

Blocks are the canonical unit. Line coloring reflects the maximum hit count
of any block touching that line.

Example:

	covtree src -i=./coverage -src=. -file=auth/login.go
`,
}

var (
	srcInputDir = cmdSrc.Flag.String("i", "", "input directory to scan for coverage data")
	srcFile     = cmdSrc.Flag.String("file", "", "source file path (as in coverage data)")
	srcSrcDir   = cmdSrc.Flag.String("src", ".", "source directory containing go.mod")
)

func init() {
	cmdSrc.Run = runSrc
}

func runSrc(ctx context.Context, args []string) error {
	if *srcInputDir == "" {
		return fmt.Errorf("must specify input directory with -i flag")
	}
	if *srcFile == "" {
		return fmt.Errorf("must specify file with -file flag")
	}

	tree, err := loadCoverageTree(*srcInputDir)
	if err != nil {
		return fmt.Errorf("load coverage: %w", err)
	}

	modulePath, err := readModulePath(*srcSrcDir)
	if err != nil {
		return fmt.Errorf("detect module: %w", err)
	}

	filePath := normalizeCoverageFilePath(*srcFile, modulePath)

	lineCounts := collectLineCounts(tree, filePath)
	if len(lineCounts) == 0 {
		return fmt.Errorf("no coverage data for file: %s", filePath)
	}

	srcPath, err := resolveSourceFile(filePath, modulePath, *srcSrcDir)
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
		renderSrcLine(uint32(lineNum), text, lineCounts)
	}
	return scanner.Err()
}

// renderSrcLine renders a single source line with ANSI coverage coloring,
// or with +/-/space gutter markers when color is disabled.
func renderSrcLine(lineNum uint32, text string, lineCounts map[uint32]uint32) {
	count, hasCoverage := lineCounts[lineNum]
	lineNumStr := fmt.Sprintf("%4d", lineNum)

	if noColor {
		marker := " "
		if hasCoverage {
			if count == 0 {
				marker = "-"
			} else {
				marker = "+"
			}
		}
		fmt.Printf("%s %s %s\n", lineNumStr, marker, text)
		return
	}

	if !hasCoverage {
		// No coverage data for this line (non-executable).
		fmt.Printf("%s  %s\n", dim(lineNumStr), dim(text))
		return
	}

	if count == 0 {
		// Uncovered executable line.
		fmt.Printf("%s  %s\n", red(lineNumStr), red(text))
		return
	}

	// Covered line; intensity varies with count.
	fmt.Printf("%s  %s\n", coverageColor(lineNumStr, count), coverageColor(text, count))
}

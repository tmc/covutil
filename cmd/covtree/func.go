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
	"strings"
	"text/tabwriter"

	"github.com/tmc/covutil/covtree"
)

var cmdFunc = &Command{
	UsageLine: "covtree func -i=<directory>",
	Short:     "report coverage percentages by function",
	Long: `
Func reports the coverage percentage for each function found in the
specified input directory tree.

The -i flag specifies a directory to scan recursively for coverage data.
The directory can contain nested subdirectories with coverage data files
produced by running "go build -cover" or similar. All found coverage
directories will be processed.

The -o flag specifies an output file. If not specified, output is written
to stdout.

Example:

	covtree func -i=./coverage-repo
	covtree func -i=/path/to/nested/coverage -o=functions.out
`,
}

var (
	funcInputDir = cmdFunc.Flag.String("i", "", "input directory to scan recursively for coverage data")
	funcOutput   = cmdFunc.Flag.String("o", "", "output file (default stdout)")
)

func init() {
	cmdFunc.Run = runFunc
}

type funcInfo struct {
	pkg      *covtree.PackageNode
	function *covtree.FunctionNode
}

func runFunc(ctx context.Context, args []string) error {
	if *funcInputDir == "" {
		return fmt.Errorf("must specify input directory with -i flag")
	}

	// Validate directory exists
	if _, err := os.Stat(*funcInputDir); os.IsNotExist(err) {
		return fmt.Errorf("input directory does not exist: %s", *funcInputDir)
	}

	// Load coverage data from nested repository
	tree := covtree.NewCoverageTree()
	if err := tree.LoadFromNestedRepository(*funcInputDir); err != nil {
		return fmt.Errorf("failed to load coverage data from %s: %v", *funcInputDir, err)
	}

	// Prepare output
	if *funcOutput != "" {
		f, err := os.Create(*funcOutput)
		if err != nil {
			return fmt.Errorf("failed to create output file: %w", err)
		}
		writeErr := writeFuncReport(f, tree)
		closeErr := f.Close()
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}

	return writeFuncReport(os.Stdout, tree)
}

func sortFuncInfos(functions []funcInfo) {
	sort.Slice(functions, func(i, j int) bool {
		a, b := functions[i].function, functions[j].function
		if a.File != b.File {
			return a.File < b.File
		}
		var aLine, bLine uint32
		if len(a.Units) > 0 {
			aLine = a.Units[0].StartLine
		}
		if len(b.Units) > 0 {
			bLine = b.Units[0].StartLine
		}
		if aLine != bLine {
			return aLine < bLine
		}
		return a.Name < b.Name
	})
}

func writeFuncReport(w io.Writer, tree *covtree.CoverageTree) error {
	var functions []funcInfo
	for _, pkg := range tree.Packages {
		for _, fn := range pkg.Functions {
			functions = append(functions, funcInfo{pkg: pkg, function: fn})
		}
	}

	sortFuncInfos(functions)

	tw := tabwriter.NewWriter(w, 1, 8, 2, ' ', 0)
	for _, fi := range functions {
		fn := fi.function
		var line uint32
		if len(fn.Units) > 0 {
			line = fn.Units[0].StartLine
		}

		// Format similar to go tool covdata func
		funcName := fn.Name
		if strings.Contains(funcName, "$") {
			// Handle anonymous functions and closures
			funcName = strings.Replace(funcName, "$", ".", -1)
		}

		fmt.Fprintf(tw, "%s:%d:\t%s\t%.1f%%\n",
			fn.File, line, funcName, fn.CoverageRate*100)
	}

	summary := tree.Summary()
	fmt.Fprintf(tw, "total:\t(statements)\t%.1f%%\n", summary.CoverageRate*100)

	return tw.Flush()
}

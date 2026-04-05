// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import "os"

// ANSI escape codes for terminal coloring.
// All color functions respect the NO_COLOR environment variable.
var noColor = os.Getenv("NO_COLOR") != ""

const (
	ansiReset   = "\033[0m"
	ansiGreen   = "\033[32m"
	ansiBoldGreen = "\033[1;32m"
	ansiRed     = "\033[31m"
	ansiBoldRed = "\033[1;31m"
	ansiDim     = "\033[2m"
	ansiYellow  = "\033[33m"
)

func colorize(s, code string) string {
	if noColor {
		return s
	}
	return code + s + ansiReset
}

func green(s string) string      { return colorize(s, ansiGreen) }
func boldGreen(s string) string  { return colorize(s, ansiBoldGreen) }
func red(s string) string        { return colorize(s, ansiRed) }
func boldRed(s string) string    { return colorize(s, ansiBoldRed) }
func dim(s string) string        { return colorize(s, ansiDim) }
func yellow(s string) string     { return colorize(s, ansiYellow) }

// coverageColor returns an ANSI-colored string based on hit count.
// Zero count: red. Low count (1-2): green. Higher: bold green.
func coverageColor(s string, count uint32) string {
	if noColor {
		return s
	}
	switch {
	case count == 0:
		return red(s)
	case count <= 2:
		return green(s)
	default:
		return boldGreen(s)
	}
}

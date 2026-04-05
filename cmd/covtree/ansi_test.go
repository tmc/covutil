// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"testing"
)

func TestColorize(t *testing.T) {
	// Save and restore noColor.
	orig := noColor
	defer func() { noColor = orig }()

	tests := []struct {
		name    string
		noColor bool
		input   string
		code    string
		want    string
	}{
		{"green with color", false, "hello", ansiGreen, "\033[32mhello\033[0m"},
		{"red with color", false, "err", ansiRed, "\033[31merr\033[0m"},
		{"no color", true, "hello", ansiGreen, "hello"},
		{"empty string", false, "", ansiGreen, "\033[32m\033[0m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			noColor = tt.noColor
			got := colorize(tt.input, tt.code)
			if got != tt.want {
				t.Errorf("colorize(%q, %q) = %q, want %q", tt.input, tt.code, got, tt.want)
			}
		})
	}
}

func TestCoverageColor(t *testing.T) {
	orig := noColor
	defer func() { noColor = orig }()

	tests := []struct {
		name  string
		input string
		count uint32
		want  string
	}{
		{"zero count is red", "x", 0, "\033[31mx\033[0m"},
		{"count 1 is green", "x", 1, "\033[32mx\033[0m"},
		{"count 2 is green", "x", 2, "\033[32mx\033[0m"},
		{"count 3 is bold green", "x", 3, "\033[1;32mx\033[0m"},
		{"count 100 is bold green", "x", 100, "\033[1;32mx\033[0m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			noColor = false
			got := coverageColor(tt.input, tt.count)
			if got != tt.want {
				t.Errorf("coverageColor(%q, %d) = %q, want %q", tt.input, tt.count, got, tt.want)
			}
		})
	}
}

func TestCoverageColorNoColor(t *testing.T) {
	orig := noColor
	defer func() { noColor = orig }()
	noColor = true

	got := coverageColor("test", 5)
	if got != "test" {
		t.Errorf("coverageColor with NO_COLOR = %q, want %q", got, "test")
	}
}

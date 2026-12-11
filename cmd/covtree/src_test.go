// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"
)

func TestRenderSrcLine(t *testing.T) {
	orig := noColor
	defer func() { noColor = orig }()
	noColor = true

	tests := []struct {
		name       string
		lineNum    uint32
		text       string
		lineCounts map[uint32]uint32
		wantSubstr string
	}{
		{
			name:       "no coverage data",
			lineNum:    1,
			text:       "package main",
			lineCounts: map[uint32]uint32{},
			wantSubstr: "   1   package main",
		},
		{
			name:       "uncovered line",
			lineNum:    5,
			text:       "func Foo() {",
			lineCounts: map[uint32]uint32{5: 0},
			wantSubstr: "   5 - func Foo() {",
		},
		{
			name:       "covered line",
			lineNum:    10,
			text:       "return nil",
			lineCounts: map[uint32]uint32{10: 3},
			wantSubstr: "  10 + return nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Capture stdout.
			old := os.Stdout
			r, w, _ := os.Pipe()
			os.Stdout = w

			renderSrcLine(tt.lineNum, tt.text, tt.lineCounts)

			w.Close()
			os.Stdout = old

			var buf bytes.Buffer
			io.Copy(&buf, r)
			got := buf.String()

			if !bytes.Contains([]byte(got), []byte(tt.wantSubstr)) {
				t.Errorf("renderSrcLine() output = %q, want substring %q", got, tt.wantSubstr)
			}

			// Verify line number is present.
			lineNumStr := fmt.Sprintf("%d", tt.lineNum)
			if !bytes.Contains([]byte(got), []byte(lineNumStr)) {
				t.Errorf("renderSrcLine() output = %q, missing line number %q", got, lineNumStr)
			}
		})
	}
}

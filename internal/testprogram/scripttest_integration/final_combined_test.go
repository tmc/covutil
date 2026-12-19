package main

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func TestFinalCombinedFixture(t *testing.T) {
	f, err := os.Open("final_combined.cov")
	if err != nil {
		t.Fatalf("open final_combined.cov: %v", err)
	}
	defer f.Close()

	var (
		hasMode      bool
		goBlocks     int
		scriptBlocks int
	)
	sc := bufio.NewScanner(f)
	for lineNum := 1; sc.Scan(); lineNum++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if lineNum == 1 {
			if !strings.HasPrefix(line, "mode: ") {
				t.Fatalf("line 1: want mode header, got %q", line)
			}
			hasMode = true
			continue
		}
		filePart, rest, ok := strings.Cut(line, ":")
		if !ok || rest == "" {
			t.Fatalf("line %d: malformed profile line %q", lineNum, line)
		}
		if strings.HasPrefix(filePart, "/") {
			t.Fatalf("line %d: absolute local path in fixture: %q", lineNum, filePart)
		}
		if !strings.HasPrefix(filePart, "github.com/tmc/covutil/") {
			t.Fatalf("line %d: unexpected path prefix %q", lineNum, filePart)
		}
		if len(strings.Fields(rest)) != 3 {
			t.Fatalf("line %d: expected 3 fields after colon, got %q", lineNum, rest)
		}
		if strings.HasSuffix(filePart, ".go") {
			goBlocks++
		} else if strings.HasSuffix(filePart, ".txt") {
			scriptBlocks++
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan final_combined.cov: %v", err)
	}
	if !hasMode || goBlocks == 0 || scriptBlocks == 0 {
		t.Fatalf("incomplete fixture: hasMode=%v goBlocks=%d scriptBlocks=%d", hasMode, goBlocks, scriptBlocks)
	}
}

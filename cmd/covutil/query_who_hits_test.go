package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tmc/covutil"
)

func writeNamedFixturePod(t *testing.T, parent, name string, p *covutil.Profile) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll(%s): %v", dir, err)
	}
	if err := covutil.WriteProfileToDirectory(dir, p); err != nil {
		t.Fatalf("WriteProfileToDirectory(%s): %v", dir, err)
	}
	return dir
}

func TestParseUnifiedDiff(t *testing.T) {
	diff := strings.Join([]string{
		"diff --git a/example.org/one/f.go b/example.org/one/f.go",
		"index 1111111..2222222 100644",
		"--- a/example.org/one/f.go",
		"+++ b/example.org/one/f.go",
		"@@ -10,0 +11,2 @@ func F() {",
		"+	x := 1",
		"+	y := 2",
		"@@ -15,1 +15,1 @@ func F() {",
		"-	old()",
		"+	new()",
		"@@ -25,2 +25,0 @@ func F() {",
		"-	deleted1()",
		"-	deleted2()",
		"diff --git a/example.org/two/g.go b/example.org/two/g.go",
		"--- a/example.org/two/g.go",
		"+++ b/example.org/two/g.go",
		"@@ -30,3 +30,4 @@ func G() {",
		" 	ctx1()",
		"+	added31()",
		" 	ctx2()",
		"-	removed()",
		"+	replaced33()",
		"diff --git a/deleted.go b/deleted.go",
		"--- a/deleted.go",
		"+++ /dev/null",
		"@@ -1,2 +0,0 @@",
		"-package gone",
		"-func Gone() {}",
		"diff --git a/added.go b/added.go",
		"--- /dev/null",
		"+++ b/added.go",
		"@@ -0,0 +1,2 @@",
		"+package added",
		"+func Added() {}",
		"",
	}, "\n")

	got, err := parseUnifiedDiff(strings.NewReader(diff))
	if err != nil {
		t.Fatalf("parseUnifiedDiff: %v", err)
	}
	want := []diffLine{
		{File: "example.org/one/f.go", Line: 11},
		{File: "example.org/one/f.go", Line: 12},
		{File: "example.org/one/f.go", Line: 15},
		{File: "example.org/two/g.go", Line: 31},
		{File: "example.org/two/g.go", Line: 33},
		{File: "added.go", Line: 1},
		{File: "added.go", Line: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseUnifiedDiff:\n got: %+v\nwant: %+v", got, want)
	}
}

func TestQueryWhoHits(t *testing.T) {
	root := t.TempDir()
	// TestAlpha hits f.go:10-12 (5), f.go:18-20 (4), g.go:30-35 (2).
	dirAlpha := writeNamedFixturePod(t, root, "TestAlpha", fixtureProfile([]uint32{5, 0, 4}, []uint32{2, 0}))
	// TestBeta hits f.go:10-12 (2), f.go:14-16 (3), g.go:40-45 (6).
	dirBeta := writeNamedFixturePod(t, root, "TestBeta", fixtureProfile([]uint32{2, 3, 0}, []uint32{0, 6}))

	t.Run("multiple owners via explicit pod dirs", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:11", dirAlpha, dirBeta}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got whoHitsResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		want := whoHitsResult{
			SchemaVersion: 1,
			Query:         "f.go:11",
			SoleOwner:     false,
			Matches: []whoHitsMatch{
				{Attributor: "TestAlpha", Count: 5, File: "example.org/one/f.go", StartLine: 10, EndLine: 12},
				{Attributor: "TestBeta", Count: 2, File: "example.org/one/f.go", StartLine: 10, EndLine: 12},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("who-hits multi-owner:\n got: %+v\nwant: %+v", got, want)
		}
	})

	t.Run("sole owner via parent dir discovery", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:14-16", root}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got whoHitsResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		if got.SchemaVersion != 1 || !got.SoleOwner {
			t.Fatalf("expected schema_version=1 and sole_owner=true, got %+v", got)
		}
		wantMatches := []whoHitsMatch{
			{Attributor: "TestBeta", Count: 3, File: "example.org/one/f.go", StartLine: 14, EndLine: 16},
		}
		if !reflect.DeepEqual(got.Matches, wantMatches) {
			t.Errorf("sole owner matches:\n got: %+v\nwant: %+v", got.Matches, wantMatches)
		}
	})

	t.Run("uncovered line returns empty array and sole_owner false", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "missing.go:1", root}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), `"matches": []`) {
			t.Errorf("expected empty JSON array for matches, got:\n%s", stdout.String())
		}
		var got whoHitsResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if got.SoleOwner || len(got.Matches) != 0 {
			t.Errorf("expected no matches and sole_owner=false, got %+v", got)
		}
	})

	t.Run("cmd-N manifest.json attributor and absent pod skip", func(t *testing.T) {
		scriptDir := t.TempDir()
		cmd0 := writeNamedFixturePod(t, scriptDir, "cmd-0", fixtureProfile([]uint32{7, 0, 0}, []uint32{0, 0}))
		manifest0 := `{"schema_version":1,"index":0,"cmd":"exec","args":["mytool","--fast"],"exit_code":0,"pod_status":"ok"}`
		if err := os.WriteFile(filepath.Join(cmd0, "manifest.json"), []byte(manifest0), 0o644); err != nil {
			t.Fatal(err)
		}
		// cmd-1 without manifest.json falls back to directory basename.
		writeNamedFixturePod(t, scriptDir, "cmd-1", fixtureProfile([]uint32{1, 0, 0}, []uint32{0, 0}))
		// cmd-2 has manifest.json with absent pod (no coverage files) and should be skipped.
		cmd2 := filepath.Join(scriptDir, "cmd-2")
		if err := os.MkdirAll(cmd2, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest2 := `{"schema_version":1,"index":2,"cmd":"exec","args":["false"],"exit_code":1,"pod_status":"absent"}`
		if err := os.WriteFile(filepath.Join(cmd2, "manifest.json"), []byte(manifest2), 0o644); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:10", scriptDir}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got whoHitsResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		wantMatches := []whoHitsMatch{
			{Attributor: "cmd-0: exec mytool --fast", Count: 7, File: "example.org/one/f.go", StartLine: 10, EndLine: 12},
			{Attributor: "cmd-1", Count: 1, File: "example.org/one/f.go", StartLine: 10, EndLine: 12},
		}
		if !reflect.DeepEqual(got.Matches, wantMatches) {
			t.Errorf("cmd-N matches:\n got: %+v\nwant: %+v", got.Matches, wantMatches)
		}
	})

	t.Run("shared parent covmeta with counter-only seed subdirs", func(t *testing.T) {
		seedRoot := t.TempDir()
		// Write a full pod first to obtain covmeta and covcounters files.
		tmp0 := writeNamedFixturePod(t, t.TempDir(), "s0", fixtureProfile([]uint32{3, 0, 0}, []uint32{0, 0}))
		tmp1 := writeNamedFixturePod(t, t.TempDir(), "s1", fixtureProfile([]uint32{0, 4, 0}, []uint32{0, 0}))

		// Copy covmeta.* to seedRoot only, and covcounters.* to seed-0/ and seed-1/.
		copyMatching := func(srcDir, dstDir, prefix string) {
			t.Helper()
			if err := os.MkdirAll(dstDir, 0o755); err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(srcDir)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), prefix) {
					data, err := os.ReadFile(filepath.Join(srcDir, e.Name()))
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(dstDir, e.Name()), data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		copyMatching(tmp0, seedRoot, "covmeta.")
		copyMatching(tmp0, filepath.Join(seedRoot, "seed-0"), "covcounters.")
		copyMatching(tmp1, filepath.Join(seedRoot, "seed-1"), "covcounters.")

		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:15", seedRoot}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got whoHitsResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		if !got.SoleOwner || len(got.Matches) != 1 || got.Matches[0].Attributor != "seed-1" || got.Matches[0].Count != 4 {
			t.Errorf("shared-meta seed query = %+v, want sole_owner=true seed-1 count=4", got)
		}
	})

	t.Run("text format output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:14", "--format=text", root}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		want := "TestBeta\texample.org/one/f.go:14-16\tcount=3\n"
		if stdout.String() != want {
			t.Errorf("text output = %q, want %q", stdout.String(), want)
		}
	})

	t.Run("json flag overrides text format", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:14", "--format=text", "--json", root}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got whoHitsResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("expected JSON output with --json, unmarshal failed: %v\n%s", err, stdout.String())
		}
		wantMatches := []whoHitsMatch{
			{Attributor: "TestBeta", Count: 3, File: "example.org/one/f.go", StartLine: 14, EndLine: 16},
		}
		if got.SchemaVersion != 1 || !got.SoleOwner || !reflect.DeepEqual(got.Matches, wantMatches) {
			t.Errorf("who-hits --format=text --json = %+v, want sole_owner=true matches=%+v", got, wantMatches)
		}
	})
}

func TestQueryUncoveredDiff(t *testing.T) {
	root := t.TempDir()
	dirA := writeNamedFixturePod(t, root, "TestA", fixtureProfile([]uint32{5, 0, 0}, []uint32{2, 0}))
	dirB := writeNamedFixturePod(t, root, "TestB", fixtureProfile([]uint32{0, 3, 0}, []uint32{0, 0}))

	diffContent := strings.Join([]string{
		"diff --git a/example.org/one/f.go b/example.org/one/f.go",
		"--- a/example.org/one/f.go",
		"+++ b/example.org/one/f.go",
		"@@ -10,0 +11,1 @@",
		"+	coveredByA()",
		"@@ -14,0 +15,1 @@",
		"+	coveredByB()",
		"@@ -18,0 +19,1 @@",
		"+	uncoveredLine()",
		"diff --git a/example.org/two/g.go b/example.org/two/g.go",
		"--- a/example.org/two/g.go",
		"+++ b/example.org/two/g.go",
		"@@ -40,0 +42,1 @@",
		"+	uncoveredInG()",
		"",
	}, "\n")

	t.Run("diff from file across single pod", func(t *testing.T) {
		diffFile := filepath.Join(t.TempDir(), "change.diff")
		if err := os.WriteFile(diffFile, []byte(diffContent), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--uncovered-diff", diffFile, dirA}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got uncoveredDiffResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		want := uncoveredDiffResult{
			SchemaVersion:  1,
			TotalLines:     4,
			CoveredCount:   1,
			UncoveredCount: 3,
			Covered: []diffLineEntry{
				{File: "example.org/one/f.go", Line: 11, HitCount: 5},
			},
			Uncovered: []diffLineEntry{
				{File: "example.org/one/f.go", Line: 15, HitCount: 0},
				{File: "example.org/one/f.go", Line: 19, HitCount: 0},
				{File: "example.org/two/g.go", Line: 42, HitCount: 0},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("uncovered-diff single pod:\n got: %+v\nwant: %+v", got, want)
		}
	})

	t.Run("diff from stdin across multiple pods", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := runQueryWithStdin(
			[]string{"--uncovered-diff", "-", dirA, dirB},
			strings.NewReader(diffContent),
			&stdout,
			&stderr,
		)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got uncoveredDiffResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		if got.SchemaVersion != 1 || got.TotalLines != 4 || got.CoveredCount != 2 || got.UncoveredCount != 2 {
			t.Fatalf("unexpected summary: %+v", got)
		}
		wantCovered := []diffLineEntry{
			{File: "example.org/one/f.go", Line: 11, HitCount: 5},
			{File: "example.org/one/f.go", Line: 15, HitCount: 3},
		}
		wantUncovered := []diffLineEntry{
			{File: "example.org/one/f.go", Line: 19, HitCount: 0},
			{File: "example.org/two/g.go", Line: 42, HitCount: 0},
		}
		if !reflect.DeepEqual(got.Covered, wantCovered) {
			t.Errorf("covered:\n got: %+v\nwant: %+v", got.Covered, wantCovered)
		}
		if !reflect.DeepEqual(got.Uncovered, wantUncovered) {
			t.Errorf("uncovered:\n got: %+v\nwant: %+v", got.Uncovered, wantUncovered)
		}
	})

	t.Run("json flag overrides text format", func(t *testing.T) {
		var textOut, textErr bytes.Buffer
		code := runQueryWithStdin(
			[]string{"--uncovered-diff", "-", "--format=text", dirA},
			strings.NewReader(diffContent),
			&textOut,
			&textErr,
		)
		if code != 0 {
			t.Fatalf("text mode exit %d, stderr: %s", code, textErr.String())
		}
		if !strings.Contains(textOut.String(), "example.org/one/f.go:15 uncovered (hits=0)") {
			t.Errorf("expected text output, got:\n%s", textOut.String())
		}

		var jsonOut, jsonErr bytes.Buffer
		code = runQueryWithStdin(
			[]string{"--uncovered-diff", "-", "--format=text", "--json", dirA},
			strings.NewReader(diffContent),
			&jsonOut,
			&jsonErr,
		)
		if code != 0 {
			t.Fatalf("json override exit %d, stderr: %s", code, jsonErr.String())
		}
		var got uncoveredDiffResult
		if err := json.Unmarshal(jsonOut.Bytes(), &got); err != nil {
			t.Fatalf("expected JSON output with --json, unmarshal failed: %v\n%s", err, jsonOut.String())
		}
		if got.SchemaVersion != 1 || got.TotalLines != 4 || got.CoveredCount != 1 || got.UncoveredCount != 3 {
			t.Errorf("uncovered-diff --format=text --json = %+v, want total=4 covered=1 uncovered=3", got)
		}
	})
}

func TestQueryDO178BObservations(t *testing.T) {
	root := t.TempDir()
	// TestTarget hits f.go:10-12 only; TestUnrelated incidentally hits f.go:14-16.
	writeNamedFixturePod(t, root, "TestTarget", fixtureProfile([]uint32{4, 0, 0}, []uint32{0, 0}))
	writeNamedFixturePod(t, root, "TestUnrelated", fixtureProfile([]uint32{0, 2, 0}, []uint32{0, 6}))

	t.Run("exact JSON schema keys and values", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--format=do178b-observations", root}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}

		// Verify exact JSON keys expected by do178b/cover.Observation.
		var raw []map[string]any
		if err := json.Unmarshal(stdout.Bytes(), &raw); err != nil {
			t.Fatalf("unmarshal raw json: %v\n%s", err, stdout.String())
		}
		if len(raw) != 3 {
			t.Fatalf("got %d observations, want 3:\n%s", len(raw), stdout.String())
		}
		wantObsKeys := map[string]bool{"test": true, "block": true}
		wantBlockKeys := map[string]bool{
			"file": true, "start_line": true, "start_column": true,
			"end_line": true, "end_column": true, "statements": true, "count": true,
		}
		for i, item := range raw {
			if len(item) != len(wantObsKeys) {
				t.Errorf("obs[%d] keys = %v, want %v", i, item, wantObsKeys)
			}
			for k := range item {
				if !wantObsKeys[k] {
					t.Errorf("obs[%d] unexpected key %q", i, k)
				}
			}
			blk, ok := item["block"].(map[string]any)
			if !ok {
				t.Fatalf("obs[%d].block is not an object: %T", i, item["block"])
			}
			if len(blk) != len(wantBlockKeys) {
				t.Errorf("obs[%d].block keys = %v, want %v", i, blk, wantBlockKeys)
			}
			for k := range blk {
				if !wantBlockKeys[k] {
					t.Errorf("obs[%d].block unexpected key %q", i, k)
				}
			}
		}

		// Verify typed values and wrong-test-coverage attribution.
		var got []do178bObservation
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal typed: %v", err)
		}
		want := []do178bObservation{
			{
				Test: "TestTarget",
				Block: do178bBlock{
					File: "example.org/one/f.go", StartLine: 10, StartColumn: 1,
					EndLine: 12, EndColumn: 2, Statements: 1, Count: 4,
				},
			},
			{
				Test: "TestUnrelated",
				Block: do178bBlock{
					File: "example.org/one/f.go", StartLine: 14, StartColumn: 1,
					EndLine: 16, EndColumn: 2, Statements: 2, Count: 2,
				},
			},
			{
				Test: "TestUnrelated",
				Block: do178bBlock{
					File: "example.org/two/g.go", StartLine: 40, StartColumn: 1,
					EndLine: 45, EndColumn: 2, Statements: 2, Count: 6,
				},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("observations:\n got: %+v\nwant: %+v", got, want)
		}
	})

	t.Run("filtered by --who-hits", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := run([]string{"query", "--who-hits", "f.go:14-16", "--format=do178b-observations", root}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got []do178bObservation
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		if len(got) != 1 || got[0].Test != "TestUnrelated" || got[0].Block.StartLine != 14 {
			t.Errorf("filtered observations = %+v, want single TestUnrelated hit at line 14", got)
		}
	})
}

func TestQueryNewExitCodes(t *testing.T) {
	dirA := writeFixturePod(t, fixtureProfile([]uint32{1, 0, 0}, []uint32{0, 0}))
	emptyDir := t.TempDir()

	tests := []struct {
		name     string
		args     []string
		wantExit int
	}{
		{"unknown format", []string{"query", "--format=yaml", dirA}, 2},
		{"mutually exclusive span and who-hits", []string{"query", "--span", "f.go:10", "--who-hits", "f.go:10", dirA}, 2},
		{"mutually exclusive who-hits and uncovered-diff", []string{"query", "--who-hits", "f.go:10", "--uncovered-diff", "-", dirA}, 2},
		{"bad who-hits spec", []string{"query", "--who-hits", "badspec", dirA}, 2},
		{"who-hits missing dir", []string{"query", "--who-hits", "f.go:10"}, 2},
		{"observations missing dir", []string{"query", "--format=do178b-observations"}, 2},
		{"who-hits empty dir", []string{"query", "--who-hits", "f.go:10", emptyDir}, 1},
		{"uncovered-diff missing file", []string{"query", "--uncovered-diff", filepath.Join(t.TempDir(), "nope.diff"), dirA}, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(tc.args, &stdout, &stderr)
			if got != tc.wantExit {
				t.Errorf("run(%v) = %d, want %d\nstdout: %s\nstderr: %s", tc.args, got, tc.wantExit, stdout.String(), stderr.String())
			}
			if stderr.Len() == 0 {
				t.Errorf("run(%v) exited %d with empty stderr", tc.args, got)
			}
		})
	}
}

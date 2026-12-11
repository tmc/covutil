package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/tmc/covutil"
)

func fixtureProfile(countsOne, countsTwo []uint32) *covutil.Profile {
	p := &covutil.Profile{
		Meta: covutil.MetaFile{
			Mode:        covutil.ModeCount,
			Granularity: covutil.GranularityBlock,
			Packages: []covutil.PackageMeta{
				{
					Path:       "example.org/one",
					Name:       "one",
					ModulePath: "example.org",
					Functions: []covutil.FuncDesc{
						{
							PackagePath: "example.org/one",
							FuncName:    "F",
							SrcFile:     "example.org/one/f.go",
							Units: []covutil.CoverableUnit{
								{StartLine: 10, StartCol: 1, EndLine: 12, EndCol: 2, NumStmt: 1},
								{StartLine: 14, StartCol: 1, EndLine: 16, EndCol: 2, NumStmt: 2},
								{StartLine: 18, StartCol: 1, EndLine: 20, EndCol: 2, NumStmt: 1},
							},
						},
					},
				},
				{
					Path:       "example.org/two",
					Name:       "two",
					ModulePath: "example.org",
					Functions: []covutil.FuncDesc{
						{
							PackagePath: "example.org/two",
							FuncName:    "G",
							SrcFile:     "example.org/two/g.go",
							Units: []covutil.CoverableUnit{
								{StartLine: 30, StartCol: 1, EndLine: 35, EndCol: 2, NumStmt: 3},
								{StartLine: 40, StartCol: 1, EndLine: 45, EndCol: 2, NumStmt: 2},
							},
						},
					},
				},
			},
		},
		Counters: make(map[covutil.PkgFuncKey][]uint32),
	}
	if countsOne != nil {
		p.Counters[covutil.PkgFuncKey{PkgPath: "example.org/one", FuncName: "F"}] = countsOne
	}
	if countsTwo != nil {
		p.Counters[covutil.PkgFuncKey{PkgPath: "example.org/two", FuncName: "G"}] = countsTwo
	}
	return p
}

func writeFixturePod(t *testing.T, p *covutil.Profile) string {
	t.Helper()
	dir := t.TempDir()
	if err := covutil.WriteProfileToDirectory(dir, p); err != nil {
		t.Fatalf("WriteProfileToDirectory: %v", err)
	}
	return dir
}

func loadSingleProfile(t *testing.T, dir string) *covutil.Profile {
	t.Helper()
	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatalf("LoadCoverageSet(%s): %v", dir, err)
	}
	if len(set.Pods) != 1 {
		t.Fatalf("LoadCoverageSet(%s): got %d pods, want 1", dir, len(set.Pods))
	}
	return set.Pods[0].Profile
}

func TestParseSpanSpec(t *testing.T) {
	tests := []struct {
		raw     string
		want    spanSpec
		wantErr bool
	}{
		{raw: "foo.go:10-20", want: spanSpec{File: "foo.go", StartLine: 10, EndLine: 20}},
		{raw: "example.org/one/f.go:12-12", want: spanSpec{File: "example.org/one/f.go", StartLine: 12, EndLine: 12}},
		{raw: "foo.go:42", want: spanSpec{File: "foo.go", StartLine: 42, EndLine: 42}},
		{raw: "C:/src/foo.go:1-5", want: spanSpec{File: "C:/src/foo.go", StartLine: 1, EndLine: 5}},
		{raw: "", wantErr: true},
		{raw: "foo.go", wantErr: true},
		{raw: ":1-2", wantErr: true},
		{raw: "foo.go:", wantErr: true},
		{raw: "foo.go:0-5", wantErr: true},
		{raw: "foo.go:10-5", wantErr: true},
		{raw: "foo.go:1-2-3", wantErr: true},
		{raw: "foo.go:a-b", wantErr: true},
	}

	for _, tc := range tests {
		got, err := parseSpanSpec(tc.raw)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseSpanSpec(%q) = %+v, want error", tc.raw, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseSpanSpec(%q) unexpected error: %v", tc.raw, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseSpanSpec(%q) = %+v, want %+v", tc.raw, got, tc.want)
		}
	}
}

func TestMatchSpanFile(t *testing.T) {
	tests := []struct {
		query   string
		pkgPath string
		srcFile string
		want    bool
	}{
		{"example.org/one/f.go", "example.org/one", "example.org/one/f.go", true},
		{"one/f.go", "example.org/one", "example.org/one/f.go", true},
		{"f.go", "example.org/one", "example.org/one/f.go", true},
		{"./one/f.go", "example.org/one", "example.org/one/f.go", true},
		{"ef.go", "example.org/one", "example.org/one/f.go", false},
		{"two/f.go", "example.org/one", "example.org/one/f.go", false},
		{"example.org/one/f.go", "example.org/one", "f.go", true},
		{"one/f.go", "example.org/one", "f.go", true},
	}
	for _, tc := range tests {
		if got := matchSpanFile(tc.query, tc.pkgPath, tc.srcFile); got != tc.want {
			t.Errorf("matchSpanFile(%q, %q, %q) = %v, want %v", tc.query, tc.pkgPath, tc.srcFile, got, tc.want)
		}
	}
}

func TestOpUnionInterSub(t *testing.T) {
	keyOne := covutil.PkgFuncKey{PkgPath: "example.org/one", FuncName: "F"}
	keyTwo := covutil.PkgFuncKey{PkgPath: "example.org/two", FuncName: "G"}

	dirA := writeFixturePod(t, fixtureProfile([]uint32{5, 3, 0}, []uint32{2, 0}))
	dirB := writeFixturePod(t, fixtureProfile([]uint32{2, 0, 4}, []uint32{0, 6}))
	dirC := writeFixturePod(t, fixtureProfile([]uint32{1, 1, 1}, []uint32{1, 1}))

	t.Run("union two dirs", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "union-out")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "union", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		got := loadSingleProfile(t, outDir)
		if !reflect.DeepEqual(got.Counters[keyOne], []uint32{7, 3, 4}) {
			t.Errorf("union keyOne = %v, want [7 3 4]", got.Counters[keyOne])
		}
		if !reflect.DeepEqual(got.Counters[keyTwo], []uint32{2, 6}) {
			t.Errorf("union keyTwo = %v, want [2 6]", got.Counters[keyTwo])
		}
	})

	t.Run("union three dirs", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "union3-out")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "union", "-o", outDir, dirA, dirB, dirC}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		got := loadSingleProfile(t, outDir)
		if !reflect.DeepEqual(got.Counters[keyOne], []uint32{8, 4, 5}) {
			t.Errorf("union3 keyOne = %v, want [8 4 5]", got.Counters[keyOne])
		}
		if !reflect.DeepEqual(got.Counters[keyTwo], []uint32{3, 7}) {
			t.Errorf("union3 keyTwo = %v, want [3 7]", got.Counters[keyTwo])
		}
	})

	t.Run("union stdout without -o", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "union", dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		out := stdout.String()
		if !strings.HasPrefix(out, "mode: count\n") {
			t.Errorf("expected textual profile header, got:\n%s", out)
		}
		if !strings.Contains(out, "example.org/one/f.go:10.1,12.2 1 7") {
			t.Errorf("expected merged count 7 in textual output, got:\n%s", out)
		}
	})

	t.Run("inter two dirs", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "inter-out")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "inter", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		got := loadSingleProfile(t, outDir)
		if !reflect.DeepEqual(got.Counters[keyOne], []uint32{2, 0, 0}) {
			t.Errorf("inter keyOne = %v, want [2 0 0]", got.Counters[keyOne])
		}
		if got.Counters[keyTwo] != nil {
			t.Errorf("inter keyTwo = %v, want nil (no common coverage)", got.Counters[keyTwo])
		}
	})

	t.Run("inter three dirs", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "inter3-out")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "inter", "-o", outDir, dirA, dirB, dirC}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		got := loadSingleProfile(t, outDir)
		if !reflect.DeepEqual(got.Counters[keyOne], []uint32{1, 0, 0}) {
			t.Errorf("inter3 keyOne = %v, want [1 0 0]", got.Counters[keyOne])
		}
	})

	t.Run("sub dirA minus dirB", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "sub-out")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "sub", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		got := loadSingleProfile(t, outDir)
		if !reflect.DeepEqual(got.Counters[keyOne], []uint32{0, 3, 0}) {
			t.Errorf("sub keyOne = %v, want [0 3 0]", got.Counters[keyOne])
		}
		if !reflect.DeepEqual(got.Counters[keyTwo], []uint32{2, 0}) {
			t.Errorf("sub keyTwo = %v, want [2 0]", got.Counters[keyTwo])
		}
	})

	t.Run("sub self yields empty coverage", func(t *testing.T) {
		outDir := filepath.Join(t.TempDir(), "sub-empty")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "sub", "-o", outDir, dirA, dirA}, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		got := loadSingleProfile(t, outDir)
		if len(got.Counters) != 0 {
			t.Errorf("sub self counters = %v, want empty", got.Counters)
		}
	})
}

func TestQuerySpan(t *testing.T) {
	dirA := writeFixturePod(t, fixtureProfile([]uint32{5, 0, 4}, []uint32{2, 0}))
	dirB := writeFixturePod(t, fixtureProfile([]uint32{2, 3, 0}, []uint32{0, 6}))

	t.Run("json covered and uncovered spans", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"query",
			"--span", "example.org/one/f.go:10-12,example.org/one/f.go:14-16,f.go:18-20,g.go:40-45,missing.go:1-5",
			"-json",
			dirA,
		}
		if code := run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}

		// Verify raw JSON has schema_version: 1.
		if !strings.Contains(stdout.String(), `"schema_version": 1`) {
			t.Errorf("expected schema_version: 1 in JSON:\n%s", stdout.String())
		}

		var got spanQueryResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		want := spanQueryResult{
			SchemaVersion: 1,
			Spans: []spanResult{
				{File: "example.org/one/f.go", StartLine: 10, EndLine: 12, Covered: true, HitCount: 5},
				{File: "example.org/one/f.go", StartLine: 14, EndLine: 16, Covered: false, HitCount: 0},
				{File: "f.go", StartLine: 18, EndLine: 20, Covered: true, HitCount: 4},
				{File: "g.go", StartLine: 40, EndLine: 45, Covered: false, HitCount: 0},
				{File: "missing.go", StartLine: 1, EndLine: 5, Covered: false, HitCount: 0},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("query result:\n got: %+v\nwant: %+v", got, want)
		}
	})

	t.Run("text output and repeated --span flags", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"query",
			"--span", "f.go:10-12",
			"--span", "f.go:14-16",
			dirA,
		}
		if code := run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		want := "f.go:10-12 covered (hits=5)\nf.go:14-16 uncovered (hits=0)\n"
		if stdout.String() != want {
			t.Errorf("text output:\n got: %q\nwant: %q", stdout.String(), want)
		}
	})

	t.Run("multi-dir query aggregates hits across pods", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		args := []string{
			"query",
			"--span", "f.go:10-12,f.go:14-16,g.go:40-45",
			"-json",
			dirA, dirB,
		}
		if code := run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("exit %d, stderr: %s", code, stderr.String())
		}
		var got spanQueryResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		want := []spanResult{
			{File: "f.go", StartLine: 10, EndLine: 12, Covered: true, HitCount: 7},
			{File: "f.go", StartLine: 14, EndLine: 16, Covered: true, HitCount: 3},
			{File: "g.go", StartLine: 40, EndLine: 45, Covered: true, HitCount: 6},
		}
		if !reflect.DeepEqual(got.Spans, want) {
			t.Errorf("multi-dir spans:\n got: %+v\nwant: %+v", got.Spans, want)
		}
	})

	t.Run("pipeline op sub into query", func(t *testing.T) {
		subDir := filepath.Join(t.TempDir(), "sub")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "sub", "-o", subDir, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("op sub exit %d: %s", code, stderr.String())
		}
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"query", "--span", "f.go:10-12,f.go:18-20", "-json", subDir}, &stdout, &stderr); code != 0 {
			t.Fatalf("query exit %d: %s", code, stderr.String())
		}
		var got spanQueryResult
		if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		// f.go:10-12 was covered in both A and B -> uncovered in A\B.
		// f.go:18-20 was covered only in A -> covered (hits=4) in A\B.
		want := []spanResult{
			{File: "f.go", StartLine: 10, EndLine: 12, Covered: false, HitCount: 0},
			{File: "f.go", StartLine: 18, EndLine: 20, Covered: true, HitCount: 4},
		}
		if !reflect.DeepEqual(got.Spans, want) {
			t.Errorf("sub+query spans:\n got: %+v\nwant: %+v", got.Spans, want)
		}
	})
}

func TestCLIExitCodes(t *testing.T) {
	dirA := writeFixturePod(t, fixtureProfile([]uint32{1, 0, 0}, []uint32{1, 0}))
	emptyDir := t.TempDir()
	notADir := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(notADir, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Build a pod with different metadata to trigger compatibility error.
	otherProfile := &covutil.Profile{
		Meta: covutil.MetaFile{
			Mode:        covutil.ModeCount,
			Granularity: covutil.GranularityBlock,
			Packages: []covutil.PackageMeta{
				{
					Path:       "example.org/different",
					Name:       "different",
					ModulePath: "example.org",
					Functions: []covutil.FuncDesc{
						{
							PackagePath: "example.org/different",
							FuncName:    "H",
							SrcFile:     "example.org/different/h.go",
							Units: []covutil.CoverableUnit{
								{StartLine: 1, StartCol: 1, EndLine: 2, EndCol: 2, NumStmt: 1},
							},
						},
					},
				},
			},
		},
		Counters: map[covutil.PkgFuncKey][]uint32{
			{PkgPath: "example.org/different", FuncName: "H"}: {1},
		},
	}
	dirOther := writeFixturePod(t, otherProfile)

	tests := []struct {
		name     string
		args     []string
		wantExit int
	}{
		// Help -> 0
		{"op help", []string{"op", "-h"}, 0},
		{"op union help", []string{"op", "union", "-h"}, 0},
		{"op inter help", []string{"op", "inter", "-h"}, 0},
		{"op sub help", []string{"op", "sub", "-h"}, 0},
		{"query help", []string{"query", "-h"}, 0},

		// Usage / flag errors -> 2
		{"op no subcmd", []string{"op"}, 2},
		{"op unknown subcmd", []string{"op", "xor", dirA, dirA}, 2},
		{"op bad flag", []string{"op", "-bad"}, 2},
		{"op union bad flag", []string{"op", "union", "-bad", dirA, dirA}, 2},
		{"op union too few dirs", []string{"op", "union", dirA}, 2},
		{"op inter too few dirs", []string{"op", "inter", dirA}, 2},
		{"op sub too few dirs", []string{"op", "sub", dirA}, 2},
		{"op sub too many dirs", []string{"op", "sub", dirA, dirA, dirA}, 2},
		{"query missing span", []string{"query", dirA}, 2},
		{"query bad span", []string{"query", "--span", "badspec", dirA}, 2},
		{"query missing dir", []string{"query", "--span", "f.go:1-2"}, 2},
		{"query bad flag", []string{"query", "-bad"}, 2},

		// Runtime errors -> 1
		{"op union nonexistent dir", []string{"op", "union", dirA, filepath.Join(t.TempDir(), "nope")}, 1},
		{"op union empty dir", []string{"op", "union", dirA, emptyDir}, 1},
		{"op union not a dir", []string{"op", "union", dirA, notADir}, 1},
		{"op union incompatible", []string{"op", "union", dirA, dirOther}, 1},
		{"op inter incompatible", []string{"op", "inter", dirA, dirOther}, 1},
		{"op sub incompatible", []string{"op", "sub", dirA, dirOther}, 1},
		{"query nonexistent dir", []string{"query", "--span", "f.go:1-2", filepath.Join(t.TempDir(), "nope")}, 1},
		{"query empty dir", []string{"query", "--span", "f.go:1-2", emptyDir}, 1},
		{"query not a dir", []string{"query", "--span", "f.go:1-2", notADir}, 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := run(tc.args, &stdout, &stderr)
			if got != tc.wantExit {
				t.Errorf("run(%v) = %d, want %d\nstdout: %s\nstderr: %s", tc.args, got, tc.wantExit, stdout.String(), stderr.String())
			}
			if tc.wantExit != 0 && stderr.Len() == 0 {
				t.Errorf("run(%v) exited %d with empty stderr", tc.args, got)
			}
		})
	}
}

func TestCLIBinaryIntegration(t *testing.T) {
	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	binPath := filepath.Join(t.TempDir(), "covutil")
	if runtime.GOOS == "windows" {
		binPath += ".exe"
	}

	build := exec.Command(goBin, "build", "-o", binPath, ".")
	build.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	dirA := writeFixturePod(t, fixtureProfile([]uint32{4, 0, 0}, []uint32{0, 0}))
	dirB := writeFixturePod(t, fixtureProfile([]uint32{0, 2, 0}, []uint32{0, 0}))
	outDir := filepath.Join(t.TempDir(), "merged")

	// Union via compiled binary -> exit 0.
	cmd := exec.Command(binPath, "op", "union", "-o", outDir, dirA, dirB)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("covutil op union: %v\n%s", err, out)
	}

	// Query via compiled binary -> exit 0 + valid schema_version 1 JSON.
	cmd = exec.Command(binPath, "query", "--span", "f.go:10-12,f.go:14-16,f.go:18-20", "-json", outDir)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("covutil query: %v", err)
	}
	var res spanQueryResult
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out)
	}
	if res.SchemaVersion != 1 || len(res.Spans) != 3 {
		t.Fatalf("unexpected query result: %+v", res)
	}
	if !res.Spans[0].Covered || res.Spans[0].HitCount != 4 ||
		!res.Spans[1].Covered || res.Spans[1].HitCount != 2 ||
		res.Spans[2].Covered || res.Spans[2].HitCount != 0 {
		t.Errorf("unexpected spans: %+v", res.Spans)
	}

	// Usage error via compiled binary -> exit 2.
	cmd = exec.Command(binPath, "op")
	err = cmd.Run()
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 2 {
		t.Errorf("covutil op (no subcmd): got err=%v, want exit code 2", err)
	}
}

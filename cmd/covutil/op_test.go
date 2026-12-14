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
	"github.com/tmc/covutil/synthetic"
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

func fixtureProfileWithMode(mode covutil.CounterMode, countsOne, countsTwo []uint32) *covutil.Profile {
	p := fixtureProfile(countsOne, countsTwo)
	p.Meta.Mode = mode
	return p
}

func syntheticFixtureProfile(mode covutil.CounterMode, counts []uint32) *covutil.Profile {
	p := &covutil.Profile{
		Meta: covutil.MetaFile{
			Mode:        mode,
			Granularity: covutil.GranularityBlock,
			Packages: []covutil.PackageMeta{
				{
					Path:       "synthetic/e2e/run.sh",
					Name:       "run_sh",
					ModulePath: "synthetic",
					Functions: []covutil.FuncDesc{
						{
							PackagePath: "synthetic/e2e/run.sh",
							FuncName:    "script",
							SrcFile:     "synthetic/e2e/run.sh",
							Units: []covutil.CoverableUnit{
								{StartLine: 2, StartCol: 1, EndLine: 2, EndCol: 20, NumStmt: 1},
								{StartLine: 3, StartCol: 1, EndLine: 3, EndCol: 20, NumStmt: 1},
								{StartLine: 4, StartCol: 1, EndLine: 4, EndCol: 20, NumStmt: 1},
							},
						},
					},
				},
			},
		},
		Counters: make(map[covutil.PkgFuncKey][]uint32),
	}
	if counts != nil {
		p.Counters[covutil.PkgFuncKey{PkgPath: "synthetic/e2e/run.sh", FuncName: "script"}] = counts
	}
	return p
}

func writeFixturePods(t *testing.T, profiles ...*covutil.Profile) string {
	t.Helper()
	dir := t.TempDir()
	for _, p := range profiles {
		if err := covutil.WriteProfileToDirectory(dir, p); err != nil {
			t.Fatalf("WriteProfileToDirectory: %v", err)
		}
	}
	return dir
}

func loadProfilesByPkg(t *testing.T, dir string) map[string]*covutil.Profile {
	t.Helper()
	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatalf("LoadCoverageSet(%s): %v", dir, err)
	}
	byPkg := make(map[string]*covutil.Profile, len(set.Pods))
	for _, pod := range set.Pods {
		if pod.Profile == nil || len(pod.Profile.Meta.Packages) == 0 {
			continue
		}
		byPkg[pod.Profile.Meta.Packages[0].Path] = pod.Profile
	}
	return byPkg
}

func makeRealSyntheticPod(t *testing.T, executedLines []int) *covutil.Profile {
	t.Helper()
	const script = "#!/bin/sh\necho one\necho two\necho three\n"
	tracker := synthetic.NewScriptTracker()
	if err := tracker.ParseAndTrack(script, "deploy.sh", "shell", "e2e"); err != nil {
		t.Fatalf("ParseAndTrack: %v", err)
	}
	for _, line := range executedLines {
		tracker.TrackExecution("deploy.sh", "e2e", line)
	}
	pod, err := tracker.GeneratePod()
	if err != nil {
		t.Fatalf("GeneratePod: %v", err)
	}
	return pod.Profile
}

func TestOpMixedGoAndSyntheticPods(t *testing.T) {
	keyOne := covutil.PkgFuncKey{PkgPath: "example.org/one", FuncName: "F"}
	keyTwo := covutil.PkgFuncKey{PkgPath: "example.org/two", FuncName: "G"}
	keySynth := covutil.PkgFuncKey{PkgPath: "synthetic/e2e/run.sh", FuncName: "script"}

	t.Run("mixed atomic go and set synthetic with -o", func(t *testing.T) {
		dirA := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{5, 3, 0}, []uint32{2, 0}),
			syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 1, 0}),
		)
		dirB := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{2, 0, 4}, []uint32{0, 6}),
			syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 0, 1}),
		)

		t.Run("union", func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), "union-mixed")
			var stdout, stderr bytes.Buffer
			if code := run([]string{"op", "union", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr.String())
			}
			got := loadProfilesByPkg(t, outDir)
			if len(got) != 2 {
				t.Fatalf("got %d pods, want 2", len(got))
			}
			goProf := got["example.org/one"]
			if goProf.Meta.Mode != covutil.ModeAtomic {
				t.Errorf("go mode = %s, want atomic", goProf.Meta.Mode)
			}
			if !reflect.DeepEqual(goProf.Counters[keyOne], []uint32{7, 3, 4}) {
				t.Errorf("union go keyOne = %v, want [7 3 4]", goProf.Counters[keyOne])
			}
			if !reflect.DeepEqual(goProf.Counters[keyTwo], []uint32{2, 6}) {
				t.Errorf("union go keyTwo = %v, want [2 6]", goProf.Counters[keyTwo])
			}
			synthProf := got["synthetic/e2e/run.sh"]
			if synthProf.Meta.Mode != covutil.ModeSet {
				t.Errorf("synth mode = %s, want set", synthProf.Meta.Mode)
			}
			if !reflect.DeepEqual(synthProf.Counters[keySynth], []uint32{1, 1, 1}) {
				t.Errorf("union synth = %v, want [1 1 1]", synthProf.Counters[keySynth])
			}
		})

		t.Run("inter", func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), "inter-mixed")
			var stdout, stderr bytes.Buffer
			if code := run([]string{"op", "inter", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr.String())
			}
			got := loadProfilesByPkg(t, outDir)
			if len(got) != 2 {
				t.Fatalf("got %d pods, want 2", len(got))
			}
			if !reflect.DeepEqual(got["example.org/one"].Counters[keyOne], []uint32{2, 0, 0}) {
				t.Errorf("inter go keyOne = %v, want [2 0 0]", got["example.org/one"].Counters[keyOne])
			}
			if !reflect.DeepEqual(got["synthetic/e2e/run.sh"].Counters[keySynth], []uint32{1, 0, 0}) {
				t.Errorf("inter synth = %v, want [1 0 0]", got["synthetic/e2e/run.sh"].Counters[keySynth])
			}
		})

		t.Run("sub", func(t *testing.T) {
			outDir := filepath.Join(t.TempDir(), "sub-mixed")
			var stdout, stderr bytes.Buffer
			if code := run([]string{"op", "sub", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d, stderr: %s", code, stderr.String())
			}
			got := loadProfilesByPkg(t, outDir)
			if len(got) != 2 {
				t.Fatalf("got %d pods, want 2", len(got))
			}
			if !reflect.DeepEqual(got["example.org/one"].Counters[keyOne], []uint32{0, 3, 0}) {
				t.Errorf("sub go keyOne = %v, want [0 3 0]", got["example.org/one"].Counters[keyOne])
			}
			if !reflect.DeepEqual(got["example.org/one"].Counters[keyTwo], []uint32{2, 0}) {
				t.Errorf("sub go keyTwo = %v, want [2 0]", got["example.org/one"].Counters[keyTwo])
			}
			if !reflect.DeepEqual(got["synthetic/e2e/run.sh"].Counters[keySynth], []uint32{0, 1, 0}) {
				t.Errorf("sub synth = %v, want [0 1 0]", got["synthetic/e2e/run.sh"].Counters[keySynth])
			}

			// Pipe op sub output directly into covutil query --span for both Go and synthetic files.
			stdout.Reset()
			stderr.Reset()
			if code := run([]string{"query", "--span", "f.go:10-12,f.go:14-16,run.sh:2-2,run.sh:3-3", "-json", outDir}, &stdout, &stderr); code != 0 {
				t.Fatalf("query exit %d, stderr: %s", code, stderr.String())
			}
			var qres spanQueryResult
			if err := json.Unmarshal(stdout.Bytes(), &qres); err != nil {
				t.Fatalf("unmarshal query json: %v", err)
			}
			want := []spanResult{
				{File: "f.go", StartLine: 10, EndLine: 12, Covered: false, HitCount: 0},
				{File: "f.go", StartLine: 14, EndLine: 16, Covered: true, HitCount: 3},
				{File: "run.sh", StartLine: 2, EndLine: 2, Covered: false, HitCount: 0},
				{File: "run.sh", StartLine: 3, EndLine: 3, Covered: true, HitCount: 1},
			}
			if !reflect.DeepEqual(qres.Spans, want) {
				t.Errorf("query after sub:\n got: %+v\nwant: %+v", qres.Spans, want)
			}
		})
	})

	t.Run("real synthetic.ScriptTracker pod paired with atomic go pod", func(t *testing.T) {
		dirA := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{4, 1, 0}, []uint32{1, 0}),
			makeRealSyntheticPod(t, []int{2, 3}),
		)
		dirB := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{2, 0, 3}, []uint32{0, 2}),
			makeRealSyntheticPod(t, []int{2, 4}),
		)
		for _, op := range []string{"union", "inter", "sub"} {
			outDir := filepath.Join(t.TempDir(), "real-"+op)
			var stdout, stderr bytes.Buffer
			if code := run([]string{"op", op, "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
				t.Fatalf("op %s exit %d, stderr: %s", op, code, stderr.String())
			}
			got := loadProfilesByPkg(t, outDir)
			if len(got) != 2 {
				t.Fatalf("op %s: got %d pods, want 2", op, len(got))
			}
		}
	})

	t.Run("same mode go and synthetic pods emit unified textual output", func(t *testing.T) {
		dirA := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{5, 3, 0}, []uint32{2, 0}),
			syntheticFixtureProfile(covutil.ModeAtomic, []uint32{2, 1, 0}),
		)
		dirB := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{2, 0, 4}, []uint32{0, 6}),
			syntheticFixtureProfile(covutil.ModeAtomic, []uint32{3, 0, 4}),
		)
		for _, tc := range []struct {
			op         string
			wantGo     string
			wantSynth  string
		}{
			{"union", "example.org/one/f.go:10.1,12.2 1 7", "synthetic/e2e/run.sh:2.1,2.20 1 5"},
			{"inter", "example.org/one/f.go:10.1,12.2 1 2", "synthetic/e2e/run.sh:2.1,2.20 1 2"},
			{"sub", "example.org/one/f.go:14.1,16.2 2 3", "synthetic/e2e/run.sh:3.1,3.20 1 1"},
		} {
			t.Run(tc.op, func(t *testing.T) {
				var stdout, stderr bytes.Buffer
				if code := run([]string{"op", tc.op, dirA, dirB}, &stdout, &stderr); code != 0 {
					t.Fatalf("op %s exit %d, stderr: %s", tc.op, code, stderr.String())
				}
				out := stdout.String()
				if !strings.HasPrefix(out, "mode: atomic\n") {
					t.Errorf("op %s: want mode: atomic header, got:\n%s", tc.op, out)
				}
				if !strings.Contains(out, tc.wantGo) {
					t.Errorf("op %s: missing Go line %q in:\n%s", tc.op, tc.wantGo, out)
				}
				if !strings.Contains(out, tc.wantSynth) {
					t.Errorf("op %s: missing synthetic line %q in:\n%s", tc.op, tc.wantSynth, out)
				}
			})
		}
	})

	t.Run("partial pod overlap across dirs", func(t *testing.T) {
		dirA := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{5, 3, 0}, []uint32{2, 0}),
			syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 1, 0}),
		)
		dirB := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{2, 0, 4}, []uint32{0, 6}),
		)

		// union preserves synthetic from dirA alongside merged Go pod.
		unionOut := filepath.Join(t.TempDir(), "union-partial")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "union", "-o", unionOut, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("union exit %d, stderr: %s", code, stderr.String())
		}
		gotUnion := loadProfilesByPkg(t, unionOut)
		if len(gotUnion) != 2 {
			t.Fatalf("union partial: got %d pods, want 2", len(gotUnion))
		}
		if !reflect.DeepEqual(gotUnion["synthetic/e2e/run.sh"].Counters[keySynth], []uint32{1, 1, 0}) {
			t.Errorf("union partial synth = %v, want [1 1 0]", gotUnion["synthetic/e2e/run.sh"].Counters[keySynth])
		}

		// inter retains only Go pod present in both dirs.
		interOut := filepath.Join(t.TempDir(), "inter-partial")
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"op", "inter", "-o", interOut, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("inter exit %d, stderr: %s", code, stderr.String())
		}
		gotInter := loadProfilesByPkg(t, interOut)
		if len(gotInter) != 1 || gotInter["example.org/one"] == nil {
			t.Fatalf("inter partial: got pods %v, want only example.org/one", gotInter)
		}

		// sub preserves synthetic pod from dirA since dirB did not cover it.
		subOut := filepath.Join(t.TempDir(), "sub-partial")
		stdout.Reset()
		stderr.Reset()
		if code := run([]string{"op", "sub", "-o", subOut, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("sub exit %d, stderr: %s", code, stderr.String())
		}
		gotSub := loadProfilesByPkg(t, subOut)
		if len(gotSub) != 2 {
			t.Fatalf("sub partial: got %d pods, want 2", len(gotSub))
		}
		if !reflect.DeepEqual(gotSub["synthetic/e2e/run.sh"].Counters[keySynth], []uint32{1, 1, 0}) {
			t.Errorf("sub partial synth = %v, want [1 1 0]", gotSub["synthetic/e2e/run.sh"].Counters[keySynth])
		}
	})

	t.Run("nested subdirs with repeated meta hash plus synthetic pod", func(t *testing.T) {
		dirA := t.TempDir()
		if err := covutil.WriteProfileToDirectory(filepath.Join(dirA, "run1"), fixtureProfileWithMode(covutil.ModeAtomic, []uint32{2, 1, 0}, []uint32{1, 0})); err != nil {
			t.Fatal(err)
		}
		if err := covutil.WriteProfileToDirectory(filepath.Join(dirA, "run2"), fixtureProfileWithMode(covutil.ModeAtomic, []uint32{3, 2, 0}, []uint32{1, 0})); err != nil {
			t.Fatal(err)
		}
		if err := covutil.WriteProfileToDirectory(filepath.Join(dirA, "synth"), syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 1, 0})); err != nil {
			t.Fatal(err)
		}
		dirB := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{1, 0, 4}, []uint32{0, 2}),
			syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 0, 1}),
		)

		outDir := filepath.Join(t.TempDir(), "sub-nested")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"op", "sub", "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
			t.Fatalf("sub nested exit %d, stderr: %s", code, stderr.String())
		}
		got := loadProfilesByPkg(t, outDir)
		// dirA merged go counters = [5, 3, 0], dirB = [1, 0, 4] -> sub = [0, 3, 0].
		if !reflect.DeepEqual(got["example.org/one"].Counters[keyOne], []uint32{0, 3, 0}) {
			t.Errorf("sub nested go keyOne = %v, want [0 3 0]", got["example.org/one"].Counters[keyOne])
		}
		if !reflect.DeepEqual(got["synthetic/e2e/run.sh"].Counters[keySynth], []uint32{0, 1, 0}) {
			t.Errorf("sub nested synth = %v, want [0 1 0]", got["synthetic/e2e/run.sh"].Counters[keySynth])
		}
	})
}

func TestOpMixedCounterModes(t *testing.T) {
	t.Run("textual output rejects mixed modes across layers with clear error", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			goMode   covutil.CounterMode
			wantText string
		}{
			{"atomic+set", covutil.ModeAtomic, "atomic, set"},
			{"count+set", covutil.ModeCount, "count, set"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dirA := writeFixturePods(t,
					fixtureProfileWithMode(tc.goMode, []uint32{5, 3, 0}, []uint32{2, 0}),
					syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 1, 0}),
				)
				dirB := writeFixturePods(t,
					fixtureProfileWithMode(tc.goMode, []uint32{2, 0, 4}, []uint32{0, 6}),
					syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 0, 1}),
				)
				for _, op := range []string{"union", "inter", "sub"} {
					// Binary output with -o must succeed.
					outDir := filepath.Join(t.TempDir(), op)
					var stdout, stderr bytes.Buffer
					if code := run([]string{"op", op, "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 0 {
						t.Fatalf("op %s -o (%s): exit %d, stderr: %s", op, tc.name, code, stderr.String())
					}

					// Textual output without -o must fail cleanly with an explicit error.
					stdout.Reset()
					stderr.Reset()
					if code := run([]string{"op", op, dirA, dirB}, &stdout, &stderr); code != 1 {
						t.Fatalf("op %s stdout (%s): exit %d, want 1\nstdout: %s\nstderr: %s", op, tc.name, code, stdout.String(), stderr.String())
					}
					errMsg := stderr.String()
					if !strings.Contains(errMsg, tc.wantText) || !strings.Contains(errMsg, "-o") {
						t.Errorf("op %s stdout (%s): stderr = %q, want mention of %q and -o", op, tc.name, errMsg, tc.wantText)
					}
				}
			})
		}
	})

	t.Run("same package with mismatched modes across dirs fails cleanly", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			modeA    covutil.CounterMode
			modeB    covutil.CounterMode
			wantText string
		}{
			{"atomic vs set", covutil.ModeAtomic, covutil.ModeSet, "atomic, set"},
			{"count vs set", covutil.ModeCount, covutil.ModeSet, "count, set"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				dirA := writeFixturePod(t, fixtureProfileWithMode(tc.modeA, []uint32{3, 0, 1}, []uint32{1, 0}))
				dirB := writeFixturePod(t, fixtureProfileWithMode(tc.modeB, []uint32{1, 1, 0}, []uint32{0, 1}))
				for _, op := range []string{"union", "inter", "sub"} {
					outDir := filepath.Join(t.TempDir(), op)
					var stdout, stderr bytes.Buffer
					if code := run([]string{"op", op, "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 1 {
						t.Fatalf("op %s (%s): exit %d, want 1\nstderr: %s", op, tc.name, code, stderr.String())
					}
					if !strings.Contains(stderr.String(), tc.wantText) {
						t.Errorf("op %s (%s): stderr = %q, want %q", op, tc.name, stderr.String(), tc.wantText)
					}
				}
			})
		}
	})

	t.Run("multi-pod dirs with mode conflict on synthetic layer fail cleanly", func(t *testing.T) {
		dirA := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{5, 0, 0}, []uint32{1, 0}),
			syntheticFixtureProfile(covutil.ModeAtomic, []uint32{2, 0, 0}),
		)
		dirB := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{1, 2, 0}, []uint32{0, 1}),
			syntheticFixtureProfile(covutil.ModeSet, []uint32{1, 1, 0}),
		)
		for _, op := range []string{"union", "inter", "sub"} {
			outDir := filepath.Join(t.TempDir(), op)
			var stdout, stderr bytes.Buffer
			if code := run([]string{"op", op, "-o", outDir, dirA, dirB}, &stdout, &stderr); code != 1 {
				t.Fatalf("op %s: exit %d, want 1\nstderr: %s", op, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "synthetic/e2e/run.sh") || !strings.Contains(stderr.String(), "atomic, set") {
				t.Errorf("op %s: stderr = %q, want package name and mode conflict", op, stderr.String())
			}
		}
	})

	t.Run("single dir containing conflicting modes for same package fails cleanly", func(t *testing.T) {
		dirMixed := writeFixturePods(t,
			fixtureProfileWithMode(covutil.ModeAtomic, []uint32{3, 0, 0}, []uint32{1, 0}),
			fixtureProfileWithMode(covutil.ModeSet, []uint32{1, 1, 0}, []uint32{0, 1}),
		)
		dirOK := writeFixturePod(t, fixtureProfileWithMode(covutil.ModeAtomic, []uint32{1, 0, 0}, []uint32{0, 0}))
		for _, op := range []string{"union", "inter", "sub"} {
			var stdout, stderr bytes.Buffer
			if code := run([]string{"op", op, dirMixed, dirOK}, &stdout, &stderr); code != 1 {
				t.Fatalf("op %s: exit %d, want 1\nstderr: %s", op, code, stderr.String())
			}
			if !strings.Contains(stderr.String(), "atomic, set") {
				t.Errorf("op %s: stderr = %q, want mode conflict", op, stderr.String())
			}
		}
	})
}

func TestOpEmptyInputDirs(t *testing.T) {
	dirA := writeFixturePod(t, fixtureProfile([]uint32{5, 0, 1}, []uint32{2, 0}))
	emptyDir1 := t.TempDir()
	emptyDir2 := t.TempDir()

	// Directory with non-coverage files and an empty subdir only.
	nonCovDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(nonCovDir, "README.txt"), []byte("not coverage"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(nonCovDir, "empty-sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		dirs []string
	}{
		{"valid then empty", []string{dirA, emptyDir1}},
		{"empty then valid", []string{emptyDir1, dirA}},
		{"both empty", []string{emptyDir1, emptyDir2}},
		{"valid then non-coverage dir", []string{dirA, nonCovDir}},
	}

	for _, op := range []string{"union", "inter", "sub"} {
		for _, tc := range cases {
			t.Run(op+"/"+tc.name, func(t *testing.T) {
				outDir := filepath.Join(t.TempDir(), "should-not-exist")
				args := append([]string{"op", op, "-o", outDir}, tc.dirs...)
				var stdout, stderr bytes.Buffer
				if code := run(args, &stdout, &stderr); code != 1 {
					t.Fatalf("run(%v) = %d, want 1\nstdout: %s\nstderr: %s", args, code, stdout.String(), stderr.String())
				}
				if !strings.Contains(stderr.String(), "no coverage data found") {
					t.Errorf("run(%v): stderr = %q, want 'no coverage data found'", args, stderr.String())
				}
				if _, err := os.Stat(outDir); !os.IsNotExist(err) {
					t.Errorf("output directory %s should not be created on error", outDir)
				}
			})
		}
	}
}

package covutil_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/tmc/covutil"
)

func TestToolchainConformance(t *testing.T) {
	t.Logf("toolchain: %s (%s/%s)", runtime.Version(), runtime.GOOS, runtime.GOARCH)

	goBin := filepath.Join(runtime.GOROOT(), "bin", "go")
	modDir := writeConformanceFixture(t)

	cases := []struct {
		name  string
		kind  string // "build" or "test"
		mode  covutil.CounterMode
		mflag string
	}{
		{"build/set", "build", covutil.ModeSet, "set"},
		{"build/atomic", "build", covutil.ModeAtomic, "atomic"},
		{"test/set", "test", covutil.ModeSet, "set"},
		{"test/atomic", "test", covutil.ModeAtomic, "atomic"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var dirA, dirB string
			switch tc.kind {
			case "build":
				dirA, dirB = runCoveredBuild(t, goBin, modDir, tc.mflag)
			case "test":
				dirA, dirB = runCoveredTest(t, goBin, modDir, tc.mflag)
			default:
				t.Fatalf("unknown kind %q", tc.kind)
			}

			verifyRawPodFiles(t, dirA, tc.mode)
			verifyRawPodFiles(t, dirB, tc.mode)

			setA := loadSinglePod(t, dirA)
			setB := loadSinglePod(t, dirB)
			profA := setA.Pods[0].Profile
			profB := setB.Pods[0].Profile

			verifyProfileMetadata(t, profA, tc.mode)
			verifyProfileMetadata(t, profB, tc.mode)

			const pkgPath = "example.com/conformance"
			keyShared := covutil.PkgFuncKey{PkgPath: pkgPath, FuncName: "shared"}
			keyA := covutil.PkgFuncKey{PkgPath: pkgPath, FuncName: "branchA"}
			keyB := covutil.PkgFuncKey{PkgPath: pkgPath, FuncName: "branchB"}

			if !anyCovered(profA.Counters[keyShared]) || !anyCovered(profB.Counters[keyShared]) {
				t.Fatalf("shared not covered in both runs: A=%v B=%v", profA.Counters[keyShared], profB.Counters[keyShared])
			}
			if !anyCovered(profA.Counters[keyA]) || anyCovered(profB.Counters[keyA]) {
				t.Fatalf("branchA coverage mismatch: A=%v B=%v", profA.Counters[keyA], profB.Counters[keyA])
			}
			if anyCovered(profA.Counters[keyB]) || !anyCovered(profB.Counters[keyB]) {
				t.Fatalf("branchB coverage mismatch: A=%v B=%v", profA.Counters[keyB], profB.Counters[keyB])
			}

			verifyProfileOps(t, profA, profB, tc.mode, keyShared, keyA, keyB)
			verifyWriteRoundTrip(t, goBin, dirA, profA)
			verifyTextualParity(t, goBin, dirA, setA.Pods[0])
			verifyMergedTextualParity(t, goBin, dirA, dirB, profA, profB)
		})
	}
}

func writeConformanceFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	files := map[string]string{
		"go.mod": "module example.com/conformance\n\ngo 1.23\n",
		"main.go": `package main

import (
	"fmt"
	"os"
)

var initTrace []string

func init() {
	initTrace = append(initTrace, "init1")
}

func init() {
	initTrace = append(initTrace, "init2")
}

func shared(x int) int {
	fn := func(v int) int {
		if v > 0 {
			return v + 1
		}
		return v
	}
	return fn(x)
}

func branchA(x int) int {
	if x > 0 {
		return shared(x) * 2
	}
	return 0
}

func branchB(x int) int {
	if x > 0 {
		return shared(x) * 3
	}
	return 0
}

func run(mode string) int {
	switch mode {
	case "a":
		return branchA(3)
	case "b":
		return branchB(5)
	default:
		return shared(1)
	}
}

func main() {
	mode := "a"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}
	fmt.Println(len(initTrace), run(mode))
}
`,
		"extra.go": `package main

func init() {
	initTrace = append(initTrace, "init3")
}
`,
		"main_test.go": `package main

import "testing"

func TestBranchA(t *testing.T) {
	if got := run("a"); got != 8 {
		t.Fatalf("run(a) = %d, want 8", got)
	}
}

func TestBranchB(t *testing.T) {
	if got := run("b"); got != 18 {
		t.Fatalf("run(b) = %d, want 18", got)
	}
}
`,
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	return dir
}

func runCoveredBuild(t *testing.T, goBin, modDir, mode string) (dirA, dirB string) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "conformance")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	buildCmd := exec.Command(goBin, "build", "-cover", "-covermode="+mode, "-o", bin, ".")
	buildCmd.Dir = modDir
	buildCmd.Env = localToolchainEnv()
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build -cover -covermode=%s: %v\n%s", mode, err, out)
	}

	dirA = t.TempDir()
	dirB = t.TempDir()
	for _, run := range []struct {
		arg string
		dir string
	}{
		{"a", dirA},
		{"b", dirB},
	} {
		cmd := exec.Command(bin, run.arg)
		cmd.Env = append(localToolchainEnv(), "GOCOVERDIR="+run.dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("run binary %q: %v\n%s", run.arg, err, out)
		}
	}
	return dirA, dirB
}

func runCoveredTest(t *testing.T, goBin, modDir, mode string) (dirA, dirB string) {
	t.Helper()
	dirA = t.TempDir()
	dirB = t.TempDir()
	for _, run := range []struct {
		pattern string
		dir     string
	}{
		{"^TestBranchA$", dirA},
		{"^TestBranchB$", dirB},
	} {
		cmd := exec.Command(goBin, "test", "-count=1", "-cover", "-covermode="+mode, "-run", run.pattern, "-args", "-test.gocoverdir="+run.dir)
		cmd.Dir = modDir
		cmd.Env = localToolchainEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go test -cover -covermode=%s -run %s: %v\n%s", mode, run.pattern, err, out)
		}
	}
	return dirA, dirB
}

func verifyRawPodFiles(t *testing.T, dir string, wantMode covutil.CounterMode) {
	t.Helper()
	metaFiles, err := filepath.Glob(filepath.Join(dir, "covmeta.*"))
	if err != nil || len(metaFiles) != 1 {
		t.Fatalf("covmeta files in %s: %v (err=%v)", dir, metaFiles, err)
	}
	counterFiles, err := filepath.Glob(filepath.Join(dir, "covcounters.*"))
	if err != nil || len(counterFiles) == 0 {
		t.Fatalf("covcounters files in %s: %v (err=%v)", dir, counterFiles, err)
	}

	mf, err := os.Open(metaFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	defer mf.Close()
	meta, err := covutil.LoadMetaFile(mf, filepath.Base(metaFiles[0]))
	if err != nil {
		t.Fatalf("LoadMetaFile: %v", err)
	}
	if meta.Mode != wantMode {
		t.Fatalf("meta.Mode = %v, want %v", meta.Mode, wantMode)
	}
	if meta.Granularity != covutil.GranularityBlock {
		t.Fatalf("meta.Granularity = %v, want %v", meta.Granularity, covutil.GranularityBlock)
	}
	if meta.FileHash == ([16]byte{}) {
		t.Fatal("meta.FileHash is zero")
	}
	if len(meta.Packages) == 0 {
		t.Fatal("meta.Packages is empty")
	}

	for _, cfPath := range counterFiles {
		f, err := os.Open(cfPath)
		if err != nil {
			t.Fatal(err)
		}
		cf, err := covutil.LoadCounterFile(f, filepath.Base(cfPath))
		f.Close()
		if err != nil {
			t.Fatalf("LoadCounterFile(%s): %v", filepath.Base(cfPath), err)
		}
		if cf.MetaFileHash != meta.FileHash {
			t.Fatalf("counter hash %x != meta hash %x", cf.MetaFileHash, meta.FileHash)
		}
		if cf.Goos != runtime.GOOS || cf.Goarch != runtime.GOARCH {
			t.Fatalf("counter platform %s/%s != %s/%s", cf.Goos, cf.Goarch, runtime.GOOS, runtime.GOARCH)
		}
		if len(cf.Segments) == 0 {
			t.Fatalf("counter file %s has no segments", filepath.Base(cfPath))
		}
	}
}

func loadSinglePod(t *testing.T, dir string) *covutil.CoverageSet {
	t.Helper()
	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatalf("LoadCoverageSet: %v", err)
	}
	if len(set.Pods) != 1 {
		t.Fatalf("LoadCoverageSet returned %d pods, want 1", len(set.Pods))
	}
	return set
}

func verifyProfileMetadata(t *testing.T, p *covutil.Profile, wantMode covutil.CounterMode) {
	t.Helper()
	if p.Meta.Mode != wantMode {
		t.Fatalf("profile mode = %v, want %v", p.Meta.Mode, wantMode)
	}
	if err := p.Meta.ValidateCounters(p.Counters); err != nil {
		t.Fatalf("ValidateCounters: %v", err)
	}

	var mainPkg *covutil.PackageMeta
	for i := range p.Meta.Packages {
		if p.Meta.Packages[i].Path == "example.com/conformance" {
			mainPkg = &p.Meta.Packages[i]
			break
		}
	}
	if mainPkg == nil {
		t.Fatal("package example.com/conformance not found in metadata")
	}

	keys := mainPkg.FunctionKeys()
	if len(keys) != len(mainPkg.Functions) {
		t.Fatalf("FunctionKeys len = %d, want %d", len(keys), len(mainPkg.Functions))
	}
	seen := make(map[covutil.PkgFuncKey]bool, len(keys))
	var initInstances []uint32
	for _, k := range keys {
		if seen[k] {
			t.Fatalf("duplicate FunctionKey: %+v", k)
		}
		seen[k] = true
		if k.FuncName == "init" {
			initInstances = append(initInstances, k.Instance)
			if !anyCovered(p.Counters[k]) {
				t.Fatalf("init function %+v was not covered", k)
			}
		}
	}
	slices.Sort(initInstances)
	wantInits := []uint32{0, 1, 2}
	if !slices.Equal(initInstances, wantInits) {
		t.Fatalf("init instances = %v, want %v", initInstances, wantInits)
	}
}

func verifyProfileOps(t *testing.T, profA, profB *covutil.Profile, mode covutil.CounterMode, keyShared, keyA, keyB covutil.PkgFuncKey) {
	t.Helper()

	merged, err := covutil.MergeProfiles(profA, profB)
	if err != nil {
		t.Fatalf("MergeProfiles: %v", err)
	}
	if err := merged.Meta.ValidateCounters(merged.Counters); err != nil {
		t.Fatalf("merged ValidateCounters: %v", err)
	}
	if !anyCovered(merged.Counters[keyA]) || !anyCovered(merged.Counters[keyB]) || !anyCovered(merged.Counters[keyShared]) {
		t.Fatalf("merged missing expected coverage: A=%v B=%v shared=%v",
			merged.Counters[keyA], merged.Counters[keyB], merged.Counters[keyShared])
	}
	if mode == covutil.ModeAtomic {
		for i, got := range merged.Counters[keyShared] {
			want := profA.Counters[keyShared][i] + profB.Counters[keyShared][i]
			if got != want {
				t.Fatalf("atomic merge shared[%d] = %d, want %d", i, got, want)
			}
		}
	} else if mode == covutil.ModeSet {
		for i, got := range merged.Counters[keyShared] {
			if got > 1 {
				t.Fatalf("set merge shared[%d] = %d, want <= 1", i, got)
			}
		}
	}

	inter, err := covutil.IntersectProfiles(profA, profB)
	if err != nil {
		t.Fatalf("IntersectProfiles: %v", err)
	}
	if err := inter.Meta.ValidateCounters(inter.Counters); err != nil {
		t.Fatalf("intersect ValidateCounters: %v", err)
	}
	if !anyCovered(inter.Counters[keyShared]) {
		t.Fatalf("intersect lost shared coverage: %v", inter.Counters[keyShared])
	}
	if anyCovered(inter.Counters[keyA]) || anyCovered(inter.Counters[keyB]) {
		t.Fatalf("intersect kept exclusive branches: A=%v B=%v", inter.Counters[keyA], inter.Counters[keyB])
	}

	sub, err := covutil.SubtractProfile(profA, profB)
	if err != nil {
		t.Fatalf("SubtractProfile: %v", err)
	}
	if err := sub.Meta.ValidateCounters(sub.Counters); err != nil {
		t.Fatalf("subtract ValidateCounters: %v", err)
	}
	if !anyCovered(sub.Counters[keyA]) {
		t.Fatalf("subtract lost branchA coverage: %v", sub.Counters[keyA])
	}
	if anyCovered(sub.Counters[keyB]) || anyCovered(sub.Counters[keyShared]) {
		t.Fatalf("subtract kept B/shared coverage: B=%v shared=%v", sub.Counters[keyB], sub.Counters[keyShared])
	}
}

func verifyWriteRoundTrip(t *testing.T, goBin, origDir string, prof *covutil.Profile) {
	t.Helper()
	rtDir := t.TempDir()
	if err := covutil.WriteProfileToDirectory(rtDir, prof); err != nil {
		t.Fatalf("WriteProfileToDirectory: %v", err)
	}
	rtSet := loadSinglePod(t, rtDir)
	rtProf := rtSet.Pods[0].Profile
	if err := rtProf.Meta.ValidateCounters(rtProf.Counters); err != nil {
		t.Fatalf("round-trip ValidateCounters: %v", err)
	}
	if rtProf.Meta.Mode != prof.Meta.Mode || rtProf.Meta.Granularity != prof.Meta.Granularity {
		t.Fatalf("round-trip header mismatch: got (%v, %v), want (%v, %v)",
			rtProf.Meta.Mode, rtProf.Meta.Granularity, prof.Meta.Mode, prof.Meta.Granularity)
	}
	if len(rtProf.Meta.Packages) != len(prof.Meta.Packages) {
		t.Fatalf("round-trip package count = %d, want %d", len(rtProf.Meta.Packages), len(prof.Meta.Packages))
	}
	for i := range prof.Meta.Packages {
		if !reflect.DeepEqual(rtProf.Meta.Packages[i].Functions, prof.Meta.Packages[i].Functions) {
			t.Fatalf("round-trip package %d functions mismatch", i)
		}
	}
	if !reflect.DeepEqual(rtProf.Counters, prof.Counters) {
		t.Fatalf("round-trip counters mismatch")
	}

	wantText := covdataTextfmt(t, goBin, origDir)
	gotText := covdataTextfmt(t, goBin, rtDir)
	if gotText != wantText {
		t.Fatalf("round-trip covdata textfmt mismatch:\ngot:\n%s\nwant:\n%s", gotText, wantText)
	}
}

func verifyTextualParity(t *testing.T, goBin, dir string, pod *covutil.Pod) {
	t.Helper()
	want := covdataTextfmt(t, goBin, dir)
	got := formatPodTextual(t, pod)
	if got != want {
		t.Fatalf("Formatter.WriteTextualReport != go tool covdata textfmt:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func verifyMergedTextualParity(t *testing.T, goBin, dirA, dirB string, profA, profB *covutil.Profile) {
	t.Helper()
	merged, err := covutil.MergeProfiles(profA, profB)
	if err != nil {
		t.Fatalf("MergeProfiles: %v", err)
	}
	want := covdataTextfmt(t, goBin, dirA+","+dirB)
	got := formatPodTextual(t, &covutil.Pod{ID: "merged", Profile: merged})
	if got != want {
		t.Fatalf("merged Formatter.WriteTextualReport != go tool covdata textfmt:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func formatPodTextual(t *testing.T, pod *covutil.Pod) string {
	t.Helper()
	f := covutil.NewFormatter(pod.Profile.Meta.Mode)
	if err := f.AddPodProfile(pod); err != nil {
		t.Fatalf("AddPodProfile: %v", err)
	}
	var buf bytes.Buffer
	if err := f.WriteTextualReport(&buf, covutil.TextualReportOptions{}); err != nil {
		t.Fatalf("WriteTextualReport: %v", err)
	}
	return buf.String()
}

func covdataTextfmt(t *testing.T, goBin, inDirs string) string {
	t.Helper()
	outFile := filepath.Join(t.TempDir(), "covdata.txt")
	cmd := exec.Command(goBin, "tool", "covdata", "textfmt", "-i="+inDirs, "-o="+outFile)
	cmd.Env = localToolchainEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go tool covdata textfmt -i=%s: %v\n%s", inDirs, err, out)
	}
	data, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func anyCovered(counts []uint32) bool {
	for _, c := range counts {
		if c > 0 {
			return true
		}
	}
	return false
}

func localToolchainEnv() []string {
	env := make([]string, 0, len(os.Environ())+1)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GOCOVERDIR=") || strings.HasPrefix(kv, "GOTOOLCHAIN=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GOTOOLCHAIN=local")
}

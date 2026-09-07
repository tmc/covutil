package covutil

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func binaryTestProfile() *Profile {
	p := &Profile{Meta: MetaFile{Mode: ModeCount, Granularity: GranularityBlock}, Counters: make(map[PkgFuncKey][]uint32)}
	for _, path := range []string{"example.org/one", "example.org/two"} {
		p.Meta.Packages = append(p.Meta.Packages, PackageMeta{Path: path, Name: filepath.Base(path), ModulePath: "example.org", Functions: []FuncDesc{{PackagePath: path, FuncName: "F", SrcFile: path + "/f.go", Units: []CoverableUnit{{StartLine: 2, StartCol: 1, EndLine: 3, EndCol: 2, NumStmt: 1}, {StartLine: 4, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 2}}}}})
		p.Counters[PkgFuncKey{PkgPath: path, FuncName: "F"}] = []uint32{7, 0}
	}
	return p
}

func TestWriteProfileRoundTrip(t *testing.T) {
	p := binaryTestProfile()
	p.Meta.FileHash = [16]byte{99}
	dir := t.TempDir()
	if err := WriteProfileToDirectory(dir, p); err != nil {
		t.Fatal(err)
	}
	if p.Meta.FileHash != [16]byte{99} {
		t.Fatal("writer mutated input hash")
	}
	set, err := LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Pods) != 1 {
		t.Fatalf("got %d pods", len(set.Pods))
	}
	got := set.Pods[0].Profile
	if !reflect.DeepEqual(got.Counters, p.Counters) {
		t.Fatalf("counters got %v, want %v", got.Counters, p.Counters)
	}
	if got.Meta.FileHash == p.Meta.FileHash || got.Meta.Mode != p.Meta.Mode || got.Meta.Granularity != p.Meta.Granularity {
		t.Fatalf("bad metadata: %+v", got.Meta)
	}
	for i, pkg := range got.Meta.Packages {
		if !reflect.DeepEqual(pkg.Functions, p.Meta.Packages[i].Functions) {
			t.Fatalf("functions got %+v, want %+v", pkg.Functions, p.Meta.Packages[i].Functions)
		}
	}
	out := filepath.Join(t.TempDir(), "coverage.txt")
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "tool", "covdata", "textfmt", "-i="+dir, "-o="+out)
	cmd.Env = append(os.Environ(), "GOTOOLCHAIN=local")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go covdata: %v\n%s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "mode: count\nexample.org/one/f.go:2.1,3.2 1 7\nexample.org/one/f.go:4.1,5.2 2 0\nexample.org/two/f.go:2.1,3.2 1 7\nexample.org/two/f.go:4.1,5.2 2 0\n"
	if string(b) != want {
		t.Fatalf("covdata output got %q, want %q", b, want)
	}
}

func TestWriteProfileInvalid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Profile)
		want   string
	}{
		{"mode", func(p *Profile) { p.Meta.Mode = ModeInvalid }, "invalid counter mode"},
		{"granularity", func(p *Profile) { p.Meta.Granularity = GranularityInvalid }, "invalid counter granularity"},
		{"length", func(p *Profile) { p.Counters[PkgFuncKey{PkgPath: "example.org/one", FuncName: "F"}] = []uint32{1} }, "want 2"},
		{"unknown", func(p *Profile) { p.Counters[PkgFuncKey{FuncName: "unknown"}] = []uint32{1} }, "without metadata"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := binaryTestProfile()
			tc.change(p)
			dir := t.TempDir()
			err := WriteProfileToDirectory(dir, p)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
			entries, _ := os.ReadDir(dir)
			if len(entries) != 0 {
				t.Fatal("invalid profile wrote files")
			}
		})
	}
}

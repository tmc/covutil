package covutil

import (
	"bytes"
	"encoding/json"
	"fmt"
	icoverage "github.com/tmc/covutil/internal/coverage"
	"github.com/tmc/covutil/internal/coverage/encodecounter"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFunctionGranularity(t *testing.T) {
	for _, units := range []int{0, 1, 2} {
		t.Run(fmt.Sprint(units), func(t *testing.T) {
			p := binaryTestProfile()
			p.Meta.Granularity = GranularityFunc
			for i := range p.Meta.Packages {
				p.Meta.Packages[i].Functions[0].Units = p.Meta.Packages[i].Functions[0].Units[:units]
				p.Counters[p.Meta.Packages[i].FunctionKeys()[0]] = []uint32{5}
			}
			dir := t.TempDir()
			if err := WriteProfileToDirectory(dir, p); err != nil {
				t.Fatal(err)
			}
			set, err := LoadCoverageSet(os.DirFS(dir))
			if err != nil {
				t.Fatal(err)
			}
			if len(set.Pods) != 1 || !reflect.DeepEqual(set.Pods[0].Profile.Counters, p.Counters) {
				t.Fatalf("lost counters: %+v", set.Pods)
			}
			q, err := copyProfile(p)
			if err != nil {
				t.Fatal(err)
			}
			for key := range q.Counters {
				q.Counters[key] = []uint32{2}
			}
			for _, tc := range []struct {
				name string
				op   func(...*Profile) (*Profile, error)
				want uint32
			}{
				{"merge", MergeProfiles, 7}, {"intersect", IntersectProfiles, 2},
			} {
				t.Run(tc.name, func(t *testing.T) {
					got, err := tc.op(p, q)
					if err != nil {
						t.Fatal(err)
					}
					for key := range p.Counters {
						if !reflect.DeepEqual(got.Counters[key], []uint32{tc.want}) {
							t.Fatalf("%v: %v", key, got.Counters[key])
						}
					}
				})
			}
			for key := range q.Counters {
				q.Counters[key][0] = 0
			}
			got, err := SubtractProfile(p, q)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.Counters, p.Counters) {
				t.Fatalf("subtract: %v", got.Counters)
			}
			f := NewFormatter(p.Meta.Mode)
			if err := f.AddPodProfile(&Pod{Profile: p}); err == nil || !strings.Contains(err.Error(), "per-block") {
				t.Fatalf("block formatter accepted function counters: %v", err)
			}
		})
	}
}

func TestProfileOperationsRejectInvalid(t *testing.T) {
	operations := []struct {
		name string
		op   func(...*Profile) (*Profile, error)
	}{
		{"merge", MergeProfiles}, {"intersect", IntersectProfiles},
		{"subtract", func(p ...*Profile) (*Profile, error) { return SubtractProfile(p[0], p[1]) }},
	}
	for _, tc := range []struct {
		name   string
		change func(*Profile)
	}{
		{"length", func(p *Profile) {
			for k := range p.Counters {
				p.Counters[k] = []uint32{1}
			}
		}},
		{"unknown", func(p *Profile) { p.Counters[PkgFuncKey{FuncName: "missing"}] = []uint32{1} }},
		{"metadata", func(p *Profile) { p.Meta.Packages[0].Functions[0].SrcFile = "different.go" }},
	} {
		for _, op := range operations {
			t.Run(tc.name+"/"+op.name, func(t *testing.T) {
				p, q := binaryTestProfile(), binaryTestProfile()
				tc.change(q)
				if _, err := op.op(p, q); err == nil {
					t.Fatal("invalid profile accepted")
				}
			})
		}
	}
	for _, op := range operations {
		t.Run("nil/"+op.name, func(t *testing.T) {
			if _, err := op.op(binaryTestProfile(), nil); err == nil {
				t.Fatal("nil accepted")
			}
		})
	}
}

func TestRepeatedFunctionNames(t *testing.T) {
	p := binaryTestProfile()
	pkg := &p.Meta.Packages[0]
	pkg.Functions = append(pkg.Functions, pkg.Functions[0])
	pkg.Functions[0].FuncName = "init"
	pkg.Functions[1].FuncName = "init"
	delete(p.Counters, PkgFuncKey{PkgPath: pkg.Path, FuncName: "F"})
	keys := pkg.FunctionKeys()
	p.Counters[keys[0]] = []uint32{1, 0}
	p.Counters[keys[1]] = []uint32{0, 3}
	dir := t.TempDir()
	if err := WriteProfileToDirectory(dir, p); err != nil {
		t.Fatal(err)
	}
	set, err := LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(set.Pods[0].Profile.Counters, p.Counters) {
		t.Fatalf("roundtrip: %v", set.Pods[0].Profile.Counters)
	}
	filtered, err := filterProfileByPath(p, pkg.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		if !reflect.DeepEqual(filtered.Counters[key], p.Counters[key]) {
			t.Fatalf("filter lost %v", key)
		}
	}
	merged, err := MergeProfiles(p, p)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(merged.Counters[keys[0]], []uint32{2, 0}) || !reflect.DeepEqual(merged.Counters[keys[1]], []uint32{0, 6}) {
		t.Fatalf("merged identities: %v", merged.Counters)
	}
	f := NewFormatter(p.Meta.Mode)
	if err := f.AddPodProfile(&Pod{Profile: p}); err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	if err := f.WriteTextualReport(&text, TextualReportOptions{}); err != nil {
		t.Fatal(err)
	}
	// Both init functions have identical regions; the formatter merges these regions.
	if !strings.Contains(text.String(), " 2 3\n") {
		t.Fatalf("formatter lost second init: %s", text.String())
	}
}

func TestMergeSaturates(t *testing.T) {
	p, q := binaryTestProfile(), binaryTestProfile()
	for key := range p.Counters {
		p.Counters[key][0] = math.MaxUint32
	}
	got, err := MergeProfiles(p, q)
	if err != nil {
		t.Fatal(err)
	}
	for key := range p.Counters {
		if got.Counters[key][0] != math.MaxUint32 {
			t.Fatal("counter overflow did not saturate")
		}
	}
}

type invalidCounterVisitor struct {
	pkg, fn uint32
	counts  []uint32
}

func (v invalidCounterVisitor) VisitFuncs(visit encodecounter.CounterVisitorFn) error {
	return visit(v.pkg, v.fn, v.counts)
}

func TestLoadRejectsInvalidCounters(t *testing.T) {
	for _, tc := range []struct {
		name    string
		pkg, fn uint32
		counts  []uint32
		badHash bool
		want    string
	}{
		{"length", 0, 0, []uint32{1}, false, "want 2"},
		{"package", 99, 0, []uint32{1, 2}, false, "package index"},
		{"function", 0, 99, []uint32{1, 2}, false, "function index"},
		{"hash", 0, 0, []uint32{1, 2}, true, "metadata hash"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := WriteProfileToDirectory(dir, binaryTestProfile()); err != nil {
				t.Fatal(err)
			}
			set, err := LoadCoverageSet(os.DirFS(dir))
			if err != nil {
				t.Fatal(err)
			}
			hash := set.Pods[0].Profile.Meta.FileHash
			if tc.badHash {
				hash[0] ^= 1
			}
			var data bytes.Buffer
			visitor := invalidCounterVisitor{tc.pkg, tc.fn, tc.counts}
			if err := encodecounter.NewCoverageDataWriter(&data, icoverage.CtrULeb128).Write(hash, nil, visitor); err != nil {
				t.Fatal(err)
			}
			names, err := filepath.Glob(filepath.Join(dir, "covcounters.*"))
			if err != nil || len(names) != 1 {
				t.Fatalf("files %v: %v", names, err)
			}
			if err := os.WriteFile(names[0], data.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadCoverageSet(os.DirFS(dir)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %s", err, tc.want)
			}
		})
	}
}

func TestFunctionIdentityJSON(t *testing.T) {
	p := binaryTestProfile()
	pkg := &p.Meta.Packages[0]
	fn := pkg.Functions[0]
	pkg.Functions = nil
	for _, name := range []string{"init", "init", "init#1", "init%231"} {
		fn.FuncName = name
		pkg.Functions = append(pkg.Functions, fn)
	}
	p.Counters = make(map[PkgFuncKey][]uint32)
	for i, key := range pkg.FunctionKeys() {
		p.Counters[key] = []uint32{uint32(i + 1), 0}
	}
	pod := &Pod{ID: "p", Profile: p}
	cs := &CoverageSet{Pods: []*Pod{pod}}
	b, err := cs.generateProfileJSON(pod)
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Counters map[string][]uint32 `json:"counters"`
	}
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Counters) != 4 {
		t.Fatalf("colliding JSON keys: %s", b)
	}
	for _, key := range pkg.FunctionKeys() {
		if !reflect.DeepEqual(data.Counters[PkgFuncKeyString(key)], p.Counters[key]) {
			t.Fatalf("JSON lost %v", key)
		}
		name := "functions/" + pkg.Path + "/" + functionFileName(key) + ".json"
		b, err := fs.ReadFile(cs, name)
		if err != nil {
			t.Fatal(err)
		}
		var entry struct {
			Key      PkgFuncKey
			Coverage map[string][]uint32
		}
		if err := json.Unmarshal(b, &entry); err != nil {
			t.Fatal(err)
		}
		if entry.Key != key || !reflect.DeepEqual(entry.Coverage["p"], p.Counters[key]) {
			t.Fatalf("wrong function entry: %s", b)
		}
	}
}

func TestProfileArgsRoundTrip(t *testing.T) {
	p := binaryTestProfile()
	p.Args = map[string]string{"custom": "value", "GOOS": "linux", "GOARCH": "arm64", "argc": "1", "argv0": "probe"}
	dir := t.TempDir()
	if err := WriteProfileToDirectory(dir, p); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Pods[0].Profile.Args, p.Args) {
		t.Fatalf("args got %v, want %v", got.Pods[0].Profile.Args, p.Args)
	}
}

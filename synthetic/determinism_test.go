package synthetic

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/tmc/covutil"
)

func TestBasicTrackerCrossRunAlgebra(t *testing.T) {
	// Run A registers two artifacts and executes a subset of lines.
	runA := NewBasicTracker()
	runA.Track("deploy.sh", "1", true)
	runA.Track("deploy.sh", "2", true)
	runA.Track("deploy.sh", "3", false)
	runA.Track("setup.sh", "10", true)
	runA.Track("setup.sh", "20", false)

	// Run B registers the exact same artifact universe in a different order
	// and executes a different (partially overlapping) subset of lines.
	runB := NewBasicTracker()
	runB.Track("setup.sh", "20", true)
	runB.Track("setup.sh", "10", false)
	runB.Track("deploy.sh", "3", true)
	runB.Track("deploy.sh", "1", false)
	runB.Track("deploy.sh", "2", true)

	podA, err := runA.GeneratePod()
	if err != nil {
		t.Fatalf("runA.GeneratePod: %v", err)
	}
	podB, err := runB.GeneratePod()
	if err != nil {
		t.Fatalf("runB.GeneratePod: %v", err)
	}

	var zeroHash [16]byte
	if podA.Profile.Meta.FileHash == zeroHash {
		t.Fatal("runA MetaFile.FileHash is zero")
	}
	if podA.Profile.Meta.FileHash != podB.Profile.Meta.FileHash {
		t.Fatalf("MetaFile.FileHash mismatch across runs: %x != %x",
			podA.Profile.Meta.FileHash, podB.Profile.Meta.FileHash)
	}
	if !reflect.DeepEqual(podA.Profile.Meta.Packages, podB.Profile.Meta.Packages) {
		t.Fatalf("MetaFile.Packages mismatch across runs:\nA: %+v\nB: %+v",
			podA.Profile.Meta.Packages, podB.Profile.Meta.Packages)
	}

	// Verify deterministic sorted order of packages and functions.
	wantPkgPaths := []string{
		"synthetic/synthetic-test/deploy.sh",
		"synthetic/synthetic-test/setup.sh",
	}
	if len(podA.Profile.Meta.Packages) != len(wantPkgPaths) {
		t.Fatalf("got %d packages, want %d", len(podA.Profile.Meta.Packages), len(wantPkgPaths))
	}
	for i, wantPath := range wantPkgPaths {
		if got := podA.Profile.Meta.Packages[i].Path; got != wantPath {
			t.Errorf("Packages[%d].Path = %q, want %q", i, got, wantPath)
		}
	}
	wantDeployFuncs := []string{"line_1", "line_2", "line_3"}
	deployFuncs := podA.Profile.Meta.Packages[0].Functions
	if len(deployFuncs) != len(wantDeployFuncs) {
		t.Fatalf("deploy.sh got %d functions, want %d", len(deployFuncs), len(wantDeployFuncs))
	}
	for i, wantFn := range wantDeployFuncs {
		if got := deployFuncs[i].FuncName; got != wantFn {
			t.Errorf("deploy.sh Functions[%d].FuncName = %q, want %q", i, got, wantFn)
		}
	}

	deployPkg := "synthetic/synthetic-test/deploy.sh"
	setupPkg := "synthetic/synthetic-test/setup.sh"

	// MergeProfiles(A, B) -> all 5 lines covered.
	merged, err := covutil.MergeProfiles(podA.Profile, podB.Profile)
	if err != nil {
		t.Fatalf("MergeProfiles: %v", err)
	}
	for _, key := range []covutil.PkgFuncKey{
		{PkgPath: deployPkg, FuncName: "line_1"},
		{PkgPath: deployPkg, FuncName: "line_2"},
		{PkgPath: deployPkg, FuncName: "line_3"},
		{PkgPath: setupPkg, FuncName: "line_10"},
		{PkgPath: setupPkg, FuncName: "line_20"},
	} {
		if got := merged.Counters[key]; len(got) != 1 || got[0] != 1 {
			t.Errorf("merged.Counters[%v] = %v, want [1]", key, got)
		}
	}

	// SubtractProfile(A, B) -> only deploy:line_1 and setup:line_10.
	subAB, err := covutil.SubtractProfile(podA.Profile, podB.Profile)
	if err != nil {
		t.Fatalf("SubtractProfile(A, B): %v", err)
	}
	wantSubAB := map[covutil.PkgFuncKey][]uint32{
		{PkgPath: deployPkg, FuncName: "line_1"}:  {1},
		{PkgPath: setupPkg, FuncName: "line_10"}:  {1},
	}
	if !reflect.DeepEqual(subAB.Counters, wantSubAB) {
		t.Errorf("SubtractProfile(A, B) counters = %v, want %v", subAB.Counters, wantSubAB)
	}

	// SubtractProfile(B, A) -> only deploy:line_3 and setup:line_20.
	subBA, err := covutil.SubtractProfile(podB.Profile, podA.Profile)
	if err != nil {
		t.Fatalf("SubtractProfile(B, A): %v", err)
	}
	wantSubBA := map[covutil.PkgFuncKey][]uint32{
		{PkgPath: deployPkg, FuncName: "line_3"}:  {1},
		{PkgPath: setupPkg, FuncName: "line_20"}:  {1},
	}
	if !reflect.DeepEqual(subBA.Counters, wantSubBA) {
		t.Errorf("SubtractProfile(B, A) counters = %v, want %v", subBA.Counters, wantSubBA)
	}

	// IntersectProfiles(A, B) -> only deploy:line_2.
	inter, err := covutil.IntersectProfiles(podA.Profile, podB.Profile)
	if err != nil {
		t.Fatalf("IntersectProfiles(A, B): %v", err)
	}
	wantInter := map[covutil.PkgFuncKey][]uint32{
		{PkgPath: deployPkg, FuncName: "line_2"}: {1},
	}
	if !reflect.DeepEqual(inter.Counters, wantInter) {
		t.Errorf("IntersectProfiles(A, B) counters = %v, want %v", inter.Counters, wantInter)
	}
}

func TestBasicTrackerDeterminismRepeated(t *testing.T) {
	tracker := NewBasicTracker()
	for _, artifact := range []string{"c.sh", "a.sh", "b.sh", "d.sh"} {
		for _, line := range []string{"10", "2", "1", "25", "5"} {
			tracker.Track(artifact, line, line == "1" || line == "10")
		}
	}

	firstPod, err := tracker.GeneratePod()
	if err != nil {
		t.Fatalf("first GeneratePod: %v", err)
	}
	firstText, err := tracker.GenerateProfile("text")
	if err != nil {
		t.Fatalf("first GenerateProfile(text): %v", err)
	}

	for i := 0; i < 20; i++ {
		pod, err := tracker.GeneratePod()
		if err != nil {
			t.Fatalf("iter %d GeneratePod: %v", i, err)
		}
		if pod.Profile.Meta.FileHash != firstPod.Profile.Meta.FileHash {
			t.Fatalf("iter %d FileHash = %x, want %x", i, pod.Profile.Meta.FileHash, firstPod.Profile.Meta.FileHash)
		}
		if !reflect.DeepEqual(pod.Profile.Meta.Packages, firstPod.Profile.Meta.Packages) {
			t.Fatalf("iter %d Packages differ from first run", i)
		}

		text, err := tracker.GenerateProfile("text")
		if err != nil {
			t.Fatalf("iter %d GenerateProfile(text): %v", i, err)
		}
		if !bytes.Equal(text, firstText) {
			t.Fatalf("iter %d text profile differs:\ngot:\n%s\nwant:\n%s", i, text, firstText)
		}
	}
}

func TestBasicTrackerFileHashDriftDetection(t *testing.T) {
	t1 := NewBasicTracker()
	t1.Track("deploy.sh", "1", true)
	t1.Track("deploy.sh", "2", false)

	t2 := NewBasicTracker()
	t2.Track("deploy.sh", "1", true)
	t2.Track("deploy.sh", "2", false)
	t2.Track("deploy.sh", "3", false)

	pod1, err := t1.GeneratePod()
	if err != nil {
		t.Fatalf("t1.GeneratePod: %v", err)
	}
	pod2, err := t2.GeneratePod()
	if err != nil {
		t.Fatalf("t2.GeneratePod: %v", err)
	}

	if pod1.Profile.Meta.FileHash == pod2.Profile.Meta.FileHash {
		t.Fatalf("expected different FileHash when artifact lines change, both got %x", pod1.Profile.Meta.FileHash)
	}
}

func TestScriptTrackerCrossRunAlgebra(t *testing.T) {
	script := `#!/bin/bash
echo "step 1"
echo "step 2"
echo "step 3"
`

	run1 := NewScriptTracker()
	if err := run1.ParseAndTrack(script, "deploy.sh", "bash", "ci"); err != nil {
		t.Fatalf("run1.ParseAndTrack: %v", err)
	}
	run1.TrackExecution("deploy.sh", "ci", 2)

	run2 := NewScriptTracker()
	if err := run2.ParseAndTrack(script, "deploy.sh", "bash", "ci"); err != nil {
		t.Fatalf("run2.ParseAndTrack: %v", err)
	}
	run2.TrackExecution("deploy.sh", "ci", 3)

	pod1, err := run1.GeneratePod()
	if err != nil {
		t.Fatalf("run1.GeneratePod: %v", err)
	}
	pod2, err := run2.GeneratePod()
	if err != nil {
		t.Fatalf("run2.GeneratePod: %v", err)
	}

	if pod1.Profile.Meta.FileHash != pod2.Profile.Meta.FileHash {
		t.Fatalf("ScriptTracker FileHash mismatch: %x != %x",
			pod1.Profile.Meta.FileHash, pod2.Profile.Meta.FileHash)
	}

	merged, err := covutil.MergeProfiles(pod1.Profile, pod2.Profile)
	if err != nil {
		t.Fatalf("MergeProfiles: %v", err)
	}
	pkg := "synthetic/ci/deploy.sh"
	if got := merged.Counters[covutil.PkgFuncKey{PkgPath: pkg, FuncName: "line_2"}]; len(got) != 1 || got[0] != 1 {
		t.Errorf("merged line_2 = %v, want [1]", got)
	}
	if got := merged.Counters[covutil.PkgFuncKey{PkgPath: pkg, FuncName: "line_3"}]; len(got) != 1 || got[0] != 1 {
		t.Errorf("merged line_3 = %v, want [1]", got)
	}
	if got := merged.Counters[covutil.PkgFuncKey{PkgPath: pkg, FuncName: "line_4"}]; len(got) != 1 || got[0] != 0 {
		t.Errorf("merged line_4 = %v, want [0]", got)
	}

	sub, err := covutil.SubtractProfile(pod1.Profile, pod2.Profile)
	if err != nil {
		t.Fatalf("SubtractProfile: %v", err)
	}
	wantSub := map[covutil.PkgFuncKey][]uint32{
		{PkgPath: pkg, FuncName: "line_2"}: {1},
	}
	if !reflect.DeepEqual(sub.Counters, wantSub) {
		t.Errorf("SubtractProfile counters = %v, want %v", sub.Counters, wantSub)
	}
}

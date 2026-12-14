package synthetic

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/tmc/covutil"
	"github.com/tmc/covutil/synthetic/parsers"
	"github.com/tmc/covutil/synthetic/parsers/bash"
)

func TestShellScriptParserColonBuiltin(t *testing.T) {
	p := &ShellScriptParser{}
	tests := []struct {
		line string
		want bool
	}{
		{":", true},
		{`: "${1:?missing}"`, true},
		{": ${FOO:=bar}", true},
		{":; echo hi", true},
		{":foo", false},
	}
	for _, tc := range tests {
		if got := p.IsExecutable(tc.line); got != tc.want {
			t.Errorf("ShellScriptParser.IsExecutable(%q) = %v, want %v", tc.line, got, tc.want)
		}
	}
}

func TestTrackExecutionStrict(t *testing.T) {
	script := `#!/bin/bash
# comment
echo "hello"
`
	st := NewScriptTracker()
	if err := st.ParseAndTrack(script, "hello.sh", "bash", "suite"); err != nil {
		t.Fatalf("ParseAndTrack: %v", err)
	}

	if err := st.TrackExecutionStrict("hello.sh", "suite", 3); err != nil {
		t.Fatalf("TrackExecutionStrict(valid line 3): %v", err)
	}
	if err := st.TrackExecutionStrict("hello.sh", "suite", 2); err == nil {
		t.Fatal("TrackExecutionStrict(comment line 2) = nil, want error")
	}
	if err := st.TrackExecutionStrict("missing.sh", "suite", 3); err == nil {
		t.Fatal("TrackExecutionStrict(unknown script) = nil, want error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := st.TrackExecutionStrictContext(ctx, "hello.sh", "suite", 3); !errors.Is(err, context.Canceled) {
		t.Fatalf("TrackExecutionStrictContext(canceled) = %v, want context.Canceled", err)
	}
}

func TestParseXtrace(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []int
	}{
		{
			name:  "basic and nested",
			input: "+:2: set -euo pipefail\n+:3: : ok\n++:8: basename /tmp/a\n+++:12: echo hi\n",
			want:  []int{2, 3, 8, 12},
		},
		{
			name:  "skips non-xtrace noise",
			input: "warning: something\n+ not-xtrace\n+:abc: nope\n+:0: zero\n+:5: echo ok\n",
			want:  []int{5},
		},
		{
			name:  "no trailing newline",
			input: "+:7: echo end",
			want:  []int{7},
		},
		{
			name:  "empty",
			input: "",
			want:  nil,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseXtrace(strings.NewReader(tc.input))
			if err != nil {
				t.Fatalf("ParseXtrace: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("ParseXtrace = %v, want %v", got, tc.want)
			}
		})
	}

	if _, err := ParseXtrace(nil); err == nil {
		t.Fatal("ParseXtrace(nil) = nil, want error")
	}
}

func TestTrackXtraceTraceableOnlyFullCoverage(t *testing.T) {
	script := `#!/bin/bash
: "${1:?missing}"
if [[ "$1" == "yes" ]]; then
    echo "yes"
else
    echo "no"
fi
`
	reg := parsers.NewRegistry()
	if err := reg.Register(&bash.Parser{TraceableOnly: true}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	st := NewScriptTrackerWithRegistry(reg)
	if err := st.ParseAndTrack(script, "branch.sh", "bash", "const-test"); err != nil {
		t.Fatalf("ParseAndTrack: %v", err)
	}

	// Simulate two runs exercising both branches of if/else.
	traceYes := "+:2: : yes\n+:3: [[ yes == yes ]]\n+:4: echo yes\n"
	traceNo := "+:2: : no\n+:3: [[ no == yes ]]\n+:6: echo no\n"

	if err := st.TrackXtrace("branch.sh", "const-test", strings.NewReader(traceYes)); err != nil {
		t.Fatalf("TrackXtrace(yes): %v", err)
	}
	if err := st.TrackXtrace("branch.sh", "const-test", strings.NewReader(traceNo)); err != nil {
		t.Fatalf("TrackXtrace(no): %v", err)
	}

	report := st.GetReport()
	if !strings.Contains(report, "4/4 commands executed (100.0%)") {
		t.Errorf("expected 100.0%% coverage (4/4), got:\n%s", report)
	}

	// Tracing an unparsed structural line (line 7 = "fi") must fail.
	if err := st.TrackXtrace("branch.sh", "const-test", strings.NewReader("+:7: fi\n")); err == nil {
		t.Fatal("TrackXtrace(unparsed line 7) = nil, want error")
	}

	// Unknown script must fail even when xtrace is empty.
	if err := st.TrackXtrace("unknown.sh", "const-test", strings.NewReader("")); err == nil {
		t.Fatal("TrackXtrace(unknown script, empty) = nil, want error")
	}
}

func TestCounterModePodGeneration(t *testing.T) {
	script := `#!/bin/bash
echo "one"
echo "two"
`
	makeTracker := func(opts ...Option) *ScriptTracker {
		st := NewScriptTracker(opts...)
		if err := st.ParseAndTrack(script, "run.sh", "bash", "shared-test"); err != nil {
			t.Fatalf("ParseAndTrack: %v", err)
		}
		st.TrackExecution("run.sh", "shared-test", 2)
		return st
	}

	defaultPod, err := makeTracker().GeneratePod()
	if err != nil {
		t.Fatalf("default GeneratePod: %v", err)
	}
	explicitSetPod, err := makeTracker(WithCounterMode(covutil.ModeSet)).GeneratePod()
	if err != nil {
		t.Fatalf("ModeSet GeneratePod: %v", err)
	}
	atomicTracker := makeTracker(WithCounterMode(covutil.ModeAtomic))
	atomicPod, err := atomicTracker.GeneratePod()
	if err != nil {
		t.Fatalf("ModeAtomic GeneratePod: %v", err)
	}
	countTracker := makeTracker()
	countTracker.SetCounterMode(covutil.ModeCount)
	countPod, err := countTracker.GeneratePod()
	if err != nil {
		t.Fatalf("ModeCount GeneratePod: %v", err)
	}

	if defaultPod.Profile.Meta.Mode != covutil.ModeSet {
		t.Errorf("default mode = %v, want ModeSet", defaultPod.Profile.Meta.Mode)
	}
	if defaultPod.Profile.Meta.FileHash != explicitSetPod.Profile.Meta.FileHash {
		t.Errorf("default FileHash %x != explicit ModeSet FileHash %x",
			defaultPod.Profile.Meta.FileHash, explicitSetPod.Profile.Meta.FileHash)
	}
	if atomicPod.Profile.Meta.Mode != covutil.ModeAtomic {
		t.Errorf("atomic mode = %v, want ModeAtomic", atomicPod.Profile.Meta.Mode)
	}
	if countPod.Profile.Meta.Mode != covutil.ModeCount {
		t.Errorf("count mode = %v, want ModeCount", countPod.Profile.Meta.Mode)
	}
	if atomicPod.Profile.Meta.FileHash == defaultPod.Profile.Meta.FileHash {
		t.Errorf("ModeAtomic FileHash equals ModeSet FileHash (%x)", atomicPod.Profile.Meta.FileHash)
	}
	if countPod.Profile.Meta.FileHash == defaultPod.Profile.Meta.FileHash {
		t.Errorf("ModeCount FileHash equals ModeSet FileHash (%x)", countPod.Profile.Meta.FileHash)
	}
	if atomicPod.Profile.Meta.FileHash == countPod.Profile.Meta.FileHash {
		t.Errorf("ModeAtomic FileHash equals ModeCount FileHash (%x)", atomicPod.Profile.Meta.FileHash)
	}

	// Verify text profile header reflects the configured mode.
	textProfile, err := atomicTracker.GenerateProfile("text")
	if err != nil {
		t.Fatalf("GenerateProfile(text): %v", err)
	}
	if !strings.HasPrefix(string(textProfile), "mode: atomic\n") {
		t.Errorf("text profile header = %q, want prefix %q", string(textProfile), "mode: atomic\n")
	}

	// Verify written pod on disk preserves ModeAtomic when reloaded.
	dir := t.TempDir()
	if err := covutil.WritePodToDirectory(dir, atomicPod); err != nil {
		t.Fatalf("WritePodToDirectory: %v", err)
	}
	loaded, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		t.Fatalf("LoadCoverageSet: %v", err)
	}
	if len(loaded.Pods) != 1 {
		t.Fatalf("loaded %d pods, want 1", len(loaded.Pods))
	}
	if loaded.Pods[0].Profile.Meta.Mode != covutil.ModeAtomic {
		t.Errorf("loaded pod mode = %v, want ModeAtomic", loaded.Pods[0].Profile.Meta.Mode)
	}

	// Unsupported mode must fail cleanly.
	bad := makeTracker(WithCounterMode(covutil.CounterMode(99)))
	if _, err := bad.GeneratePod(); err == nil {
		t.Fatal("GeneratePod(invalid mode) = nil, want error")
	}
	if _, err := bad.GenerateProfile("text"); err == nil {
		t.Fatal("GenerateProfile(text, invalid mode) = nil, want error")
	}
}

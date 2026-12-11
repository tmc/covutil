package scripttest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/covutil"
	"rsc.io/script"
)

func TestWrapExecCmd(t *testing.T) {
	engine := script.NewEngine()
	if _, ok := engine.Cmds["exec"]; !ok {
		t.Fatal("expected exec command in default engine")
	}

	var mu sync.Mutex
	var calls []struct {
		phase Phase
		cmd   string
	}
	hook := func(_ context.Context, phase Phase, cmd string, _ int) error {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, struct {
			phase Phase
			cmd   string
		}{phase, cmd})
		return nil
	}

	coverDir := t.TempDir()
	var coverages []CommandCoverage
	var covMu sync.Mutex
	loader := func(_ string) (*covutil.Pod, error) {
		return nil, nil
	}

	wrapExecCmd(engine, hook, coverDir, &covMu, &coverages, loader)

	// Verify the command was replaced.
	wrapped := engine.Cmds["exec"]
	if wrapped == nil {
		t.Fatal("exec command should still be registered after wrapping")
	}

	// Verify usage is preserved.
	usage := wrapped.Usage()
	if usage == nil {
		t.Fatal("wrapped exec should have usage")
	}
}

func TestWrapExecCmdLoaderPaths(t *testing.T) {
	engine := script.NewEngine()
	coverDir := t.TempDir()

	var mu sync.Mutex
	var loadedDirs []string
	loader := func(dir string) (*covutil.Pod, error) {
		mu.Lock()
		loadedDirs = append(loadedDirs, dir)
		mu.Unlock()
		return &covutil.Pod{}, nil
	}

	var coverages []CommandCoverage
	var covMu sync.Mutex
	wrapExecCmd(engine, nil, coverDir, &covMu, &coverages, loader)

	// Execute two commands via the wrapped exec.
	ctx := context.Background()
	state, err := script.NewState(ctx, t.TempDir(), []string{
		"PATH=" + "/usr/bin:/bin",
		"GOCOVERDIR=" + coverDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	for i, args := range [][]string{{"echo", "hello"}, {"echo", "world"}} {
		waitFn, err := engine.Cmds["exec"].Run(state, args...)
		if err != nil {
			t.Fatalf("command %d run: %v", i, err)
		}
		if waitFn != nil {
			waitFn(state)
		}
	}

	// Verify loader was called with correct per-command subdir paths.
	if len(loadedDirs) != 2 {
		t.Fatalf("loader called %d times, want 2", len(loadedDirs))
	}
	for i, dir := range loadedDirs {
		want := filepath.Join(coverDir, fmt.Sprintf("cmd-%d", i))
		if dir != want {
			t.Errorf("loader[%d] dir = %q, want %q", i, dir, want)
		}
	}

	// Verify coverages were collected.
	if len(coverages) != 2 {
		t.Fatalf("coverages = %d, want 2", len(coverages))
	}
	if coverages[0].Command != "exec echo hello" {
		t.Errorf("coverages[0].Command = %q", coverages[0].Command)
	}
	if coverages[1].Command != "exec echo world" {
		t.Errorf("coverages[1].Command = %q", coverages[1].Command)
	}
}

func TestWrapExecCmdNilHook(t *testing.T) {
	engine := script.NewEngine()
	coverDir := t.TempDir()

	var coverages []CommandCoverage
	var mu sync.Mutex
	loader := func(_ string) (*covutil.Pod, error) {
		return &covutil.Pod{}, nil
	}

	// nil hook should work — per-command subdirs still created.
	wrapExecCmd(engine, nil, coverDir, &mu, &coverages, loader)

	ctx := context.Background()
	state, err := script.NewState(ctx, t.TempDir(), []string{
		"PATH=/usr/bin:/bin",
		"GOCOVERDIR=" + coverDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFn, err := engine.Cmds["exec"].Run(state, "echo", "test")
	if err != nil {
		t.Fatal(err)
	}
	if waitFn != nil {
		waitFn(state)
	}

	if len(coverages) != 1 {
		t.Fatalf("coverages = %d, want 1", len(coverages))
	}
}

func TestWithPerCommandCoverage(t *testing.T) {
	engine := NewCoverageEngine(WithPerCommandCoverage())
	if !engine.perCommandCoverage {
		t.Error("expected perCommandCoverage to be true")
	}
	if engine.commandHook != nil {
		t.Error("expected commandHook to be nil with WithPerCommandCoverage")
	}
}

func TestWithCommandHookSetsPerCommand(t *testing.T) {
	called := false
	hook := func(_ context.Context, _ Phase, _ string, _ int) error {
		called = true
		return nil
	}

	engine := NewCoverageEngine(WithCommandHook(hook))
	if !engine.perCommandCoverage {
		t.Error("WithCommandHook should set perCommandCoverage")
	}
	if engine.commandHook == nil {
		t.Fatal("commandHook should be set")
	}

	engine.commandHook(context.Background(), PhaseBefore, "test", 0)
	if !called {
		t.Error("expected hook to be called")
	}
}

func TestPhaseConstants(t *testing.T) {
	if PhaseBefore == PhaseAfter {
		t.Error("PhaseBefore and PhaseAfter should be distinct")
	}
}

func readManifest(t *testing.T, dir string) CommandManifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}
	var m CommandManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	return m
}

func TestWrapExecCmdManifestStatuses(t *testing.T) {
	tests := []struct {
		name       string
		loader     func(string) (*covutil.Pod, error)
		wantStatus string
		wantErr    string
		wantPod    bool
	}{
		{
			name: "ok",
			loader: func(_ string) (*covutil.Pod, error) {
				return &covutil.Pod{}, nil
			},
			wantStatus: "ok",
			wantPod:    true,
		},
		{
			name: "absent_nil_pod",
			loader: func(_ string) (*covutil.Pod, error) {
				return nil, nil
			},
			wantStatus: "absent",
		},
		{
			name: "absent_no_files_err",
			loader: func(dir string) (*covutil.Pod, error) {
				return nil, fmt.Errorf("%w in %s", errNoCoverageFiles, dir)
			},
			wantStatus: "absent",
		},
		{
			name: "load_error",
			loader: func(_ string) (*covutil.Pod, error) {
				return nil, errors.New("corrupt covmeta header")
			},
			wantStatus: "load_error",
			wantErr:    "corrupt covmeta header",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			engine := script.NewEngine()
			coverDir := t.TempDir()
			var coverages []CommandCoverage
			var mu sync.Mutex

			wrapExecCmd(engine, nil, coverDir, &mu, &coverages, tt.loader)

			state, err := script.NewState(context.Background(), t.TempDir(), []string{
				"PATH=/usr/bin:/bin",
				"GOCOVERDIR=" + coverDir,
			})
			if err != nil {
				t.Fatal(err)
			}

			waitFn, err := engine.Cmds["exec"].Run(state, "echo", "hi")
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if waitFn != nil {
				if _, _, err := waitFn(state); err != nil {
					t.Fatalf("waitFn: %v", err)
				}
			}

			if len(coverages) != 1 {
				t.Fatalf("coverages = %d, want 1", len(coverages))
			}
			got := coverages[0]
			if got.Index != 0 {
				t.Errorf("Index = %d, want 0", got.Index)
			}
			if got.ExitCode != 0 {
				t.Errorf("ExitCode = %d, want 0", got.ExitCode)
			}
			if got.PodStatus != tt.wantStatus {
				t.Errorf("PodStatus = %q, want %q", got.PodStatus, tt.wantStatus)
			}
			if got.PodError != tt.wantErr {
				t.Errorf("PodError = %q, want %q", got.PodError, tt.wantErr)
			}
			if (got.Coverage != nil) != tt.wantPod {
				t.Errorf("Coverage != nil is %v, want %v", got.Coverage != nil, tt.wantPod)
			}

			m := readManifest(t, filepath.Join(coverDir, "cmd-0"))
			if m.SchemaVersion != CommandManifestSchemaVersion {
				t.Errorf("manifest SchemaVersion = %d, want %d", m.SchemaVersion, CommandManifestSchemaVersion)
			}
			if m.Index != 0 || m.Cmd != "exec" || !reflect.DeepEqual(m.Args, []string{"echo", "hi"}) {
				t.Errorf("manifest identity = %+v", m)
			}
			if m.ExitCode != 0 {
				t.Errorf("manifest ExitCode = %d, want 0", m.ExitCode)
			}
			if m.PodStatus != tt.wantStatus {
				t.Errorf("manifest PodStatus = %q, want %q", m.PodStatus, tt.wantStatus)
			}
			if m.PodError != tt.wantErr {
				t.Errorf("manifest PodError = %q, want %q", m.PodError, tt.wantErr)
			}
		})
	}
}

func TestWrapExecCmdBackgroundGOCOVERDIRRestore(t *testing.T) {
	engine := script.NewEngine()
	coverDir := t.TempDir()
	var coverages []CommandCoverage
	var mu sync.Mutex
	loader := func(_ string) (*covutil.Pod, error) { return nil, nil }

	wrapExecCmd(engine, nil, coverDir, &mu, &coverages, loader)

	state, err := script.NewState(context.Background(), t.TempDir(), []string{
		"PATH=/usr/bin:/bin",
		"GOCOVERDIR=" + coverDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Start first background command without calling waitFn yet.
	wait1, err := engine.Cmds["exec"].Run(state, "sh", "-c", "printf %s \"$GOCOVERDIR\"")
	if err != nil {
		t.Fatalf("cmd 1 Run: %v", err)
	}
	// GOCOVERDIR must already be restored to parent coverDir before wait1 runs.
	if got, _ := state.LookupEnv("GOCOVERDIR"); got != coverDir {
		t.Fatalf("after first background Run, GOCOVERDIR = %q, want %q", got, coverDir)
	}

	// Start second background command while first is still running/unwaited.
	wait2, err := engine.Cmds["exec"].Run(state, "sh", "-c", "printf %s \"$GOCOVERDIR\"")
	if err != nil {
		t.Fatalf("cmd 2 Run: %v", err)
	}
	if got, _ := state.LookupEnv("GOCOVERDIR"); got != coverDir {
		t.Fatalf("after second background Run, GOCOVERDIR = %q, want %q", got, coverDir)
	}

	out1, _, err := wait1(state)
	if err != nil {
		t.Fatalf("wait1: %v", err)
	}
	out2, _, err := wait2(state)
	if err != nil {
		t.Fatalf("wait2: %v", err)
	}

	want0 := filepath.Join(coverDir, "cmd-0")
	want1 := filepath.Join(coverDir, "cmd-1")
	if strings.TrimSpace(out1) != want0 {
		t.Errorf("bg cmd 1 saw GOCOVERDIR=%q, want %q", out1, want0)
	}
	if strings.TrimSpace(out2) != want1 {
		t.Errorf("bg cmd 2 saw GOCOVERDIR=%q, want %q", out2, want1)
	}
	// Still parent coverDir after both waits complete.
	if got, _ := state.LookupEnv("GOCOVERDIR"); got != coverDir {
		t.Errorf("after waits, GOCOVERDIR = %q, want %q", got, coverDir)
	}
}

func TestWrapExecCmdExitCodeCapture(t *testing.T) {
	engine := script.NewEngine()
	coverDir := t.TempDir()
	var coverages []CommandCoverage
	var mu sync.Mutex
	var afterCodes []int
	hook := func(_ context.Context, phase Phase, _ string, exitCode int) error {
		if phase == PhaseAfter {
			afterCodes = append(afterCodes, exitCode)
		}
		return nil
	}
	loader := func(_ string) (*covutil.Pod, error) { return nil, nil }

	wrapExecCmd(engine, hook, coverDir, &mu, &coverages, loader)

	state, err := script.NewState(context.Background(), t.TempDir(), []string{
		"PATH=/usr/bin:/bin",
		"GOCOVERDIR=" + coverDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFn, err := engine.Cmds["exec"].Run(state, "sh", "-c", "exit 42")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	_, _, runErr := waitFn(state)
	if runErr == nil {
		t.Fatal("expected non-nil error for exit 42")
	}

	if len(afterCodes) != 1 || afterCodes[0] != 42 {
		t.Errorf("hook PhaseAfter exitCodes = %v, want [42]", afterCodes)
	}
	if len(coverages) != 1 || coverages[0].ExitCode != 42 {
		t.Errorf("coverages[0].ExitCode = %+v, want 42", coverages)
	}
	m := readManifest(t, filepath.Join(coverDir, "cmd-0"))
	if m.ExitCode != 42 {
		t.Errorf("manifest ExitCode = %d, want 42", m.ExitCode)
	}

	// Non-ExitError fallback should still map to exit code 1.
	if got := exitCodeFromError(errors.New("generic failure")); got != 1 {
		t.Errorf("exitCodeFromError(non-ExitError) = %d, want 1", got)
	}
}

func TestWithCommandCoverageCustomCmd(t *testing.T) {
	// Default WithPerCommandCoverage wraps only "exec".
	defaultEng := NewCoverageEngine(WithPerCommandCoverage())
	if got := defaultEng.wrappedCommandNames(); !reflect.DeepEqual(got, []string{"exec"}) {
		t.Errorf("default wrappedCommandNames = %v, want [exec]", got)
	}

	// WithCommandCoverage("mycmd") configures only "mycmd".
	customEng := NewCoverageEngine(WithCommandCoverage("mycmd"))
	if !customEng.perCommandCoverage {
		t.Error("WithCommandCoverage should enable perCommandCoverage")
	}
	if got := customEng.wrappedCommandNames(); !reflect.DeepEqual(got, []string{"mycmd"}) {
		t.Errorf("custom wrappedCommandNames = %v, want [mycmd]", got)
	}

	// Verify wrapCommands wraps "mycmd" without wrapping built-ins like cmp/grep.
	engine := script.NewEngine()
	origCmp := engine.Cmds["cmp"]
	origGrep := engine.Cmds["grep"]

	var seenCoverDir string
	engine.Cmds["mycmd"] = script.Command(
		script.CmdUsage{Summary: "custom SUT command"},
		func(s *script.State, args ...string) (script.WaitFunc, error) {
			seenCoverDir, _ = s.LookupEnv("GOCOVERDIR")
			return nil, nil
		},
	)

	coverDir := t.TempDir()
	var coverages []CommandCoverage
	var mu sync.Mutex
	loader := func(_ string) (*covutil.Pod, error) {
		return &covutil.Pod{}, nil
	}

	wrapCommands(engine, customEng.wrappedCommandNames(), nil, coverDir, &mu, &coverages, loader)

	if engine.Cmds["cmp"] != origCmp {
		t.Error("cmp built-in should not be wrapped")
	}
	if engine.Cmds["grep"] != origGrep {
		t.Error("grep built-in should not be wrapped")
	}

	state, err := script.NewState(context.Background(), t.TempDir(), []string{
		"GOCOVERDIR=" + coverDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := engine.Cmds["mycmd"].Run(state, "sub", "--flag"); err != nil {
		t.Fatalf("mycmd Run: %v", err)
	}

	wantCmdDir := filepath.Join(coverDir, "cmd-0")
	if seenCoverDir != wantCmdDir {
		t.Errorf("mycmd saw GOCOVERDIR=%q, want %q", seenCoverDir, wantCmdDir)
	}
	if got, _ := state.LookupEnv("GOCOVERDIR"); got != coverDir {
		t.Errorf("after mycmd, GOCOVERDIR=%q, want %q", got, coverDir)
	}
	if len(coverages) != 1 || coverages[0].Command != "mycmd sub --flag" || coverages[0].PodStatus != "ok" {
		t.Errorf("coverages = %+v", coverages)
	}

	m := readManifest(t, wantCmdDir)
	if m.SchemaVersion != 1 || m.Index != 0 || m.Cmd != "mycmd" || !reflect.DeepEqual(m.Args, []string{"sub", "--flag"}) || m.PodStatus != "ok" {
		t.Errorf("manifest = %+v", m)
	}
}

func TestCommandManifestSchemaVersion(t *testing.T) {
	engine := script.NewEngine()
	coverDir := t.TempDir()
	var coverages []CommandCoverage
	var mu sync.Mutex
	loader := func(_ string) (*covutil.Pod, error) { return &covutil.Pod{}, nil }

	wrapExecCmd(engine, nil, coverDir, &mu, &coverages, loader)

	state, err := script.NewState(context.Background(), t.TempDir(), []string{
		"PATH=/usr/bin:/bin",
		"GOCOVERDIR=" + coverDir,
	})
	if err != nil {
		t.Fatal(err)
	}

	waitFn, err := engine.Cmds["exec"].Run(state, "echo", "schema")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if waitFn != nil {
		if _, _, err := waitFn(state); err != nil {
			t.Fatalf("waitFn: %v", err)
		}
	}

	raw, err := os.ReadFile(filepath.Join(coverDir, "cmd-0", "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest.json: %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal manifest.json: %v", err)
	}
	gotVersion, ok := doc["schema_version"]
	if !ok {
		t.Fatalf("manifest.json missing schema_version field:\n%s", raw)
	}
	if gotVersion != float64(1) {
		t.Errorf("schema_version = %v, want 1", gotVersion)
	}
	if !strings.Contains(string(raw), `"schema_version": 1`) {
		t.Errorf("raw manifest.json missing \"schema_version\": 1:\n%s", raw)
	}
}

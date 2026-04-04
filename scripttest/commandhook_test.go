package scripttest

import (
	"context"
	"fmt"
	"path/filepath"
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

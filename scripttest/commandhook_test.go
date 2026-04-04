package scripttest

import (
	"context"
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
	loader := func(_ string) (*covutil.Pod, error) {
		return nil, nil
	}

	wrapExecCmd(engine, hook, coverDir, &coverages, loader)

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

func TestPerCommandCoverageHook(t *testing.T) {
	hook := PerCommandCoverageHook()
	if hook == nil {
		t.Fatal("PerCommandCoverageHook returned nil")
	}

	// Hook should be a no-op.
	err := hook(context.Background(), PhaseBefore, "exec echo hello", 0)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}

	err = hook(context.Background(), PhaseAfter, "exec echo hello", 0)
	if err != nil {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestWithCommandHook(t *testing.T) {
	called := false
	hook := func(_ context.Context, _ Phase, _ string, _ int) error {
		called = true
		return nil
	}

	engine := NewCoverageEngine(WithCommandHook(hook))
	if engine.commandHook == nil {
		t.Fatal("commandHook should be set")
	}

	// Invoke it to verify it's our hook.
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

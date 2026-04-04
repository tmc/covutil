package scripttest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/tmc/covutil"
	"rsc.io/script"
)

// wrapExecCmd wraps the "exec" command in a script.Engine to call a
// CommandHook before and after each invocation. Each command gets its own
// GOCOVERDIR subdirectory under parentCoverDir so coverage is isolated
// per-command without delta math.
//
// The returned coverages slice is populated as commands complete.
func wrapExecCmd(engine *script.Engine, hook CommandHook, parentCoverDir string, coverages *[]CommandCoverage, loader func(string) (*covutil.Pod, error)) {
	orig, ok := engine.Cmds["exec"]
	if !ok {
		return
	}

	var cmdIndex atomic.Int64

	engine.Cmds["exec"] = script.Command(
		*orig.Usage(),
		func(s *script.State, args ...string) (script.WaitFunc, error) {
			cmdText := "exec"
			for _, a := range args {
				cmdText += " " + a
			}

			idx := cmdIndex.Add(1) - 1
			cmdCoverDir := filepath.Join(parentCoverDir, fmt.Sprintf("cmd-%d", idx))
			if err := os.MkdirAll(cmdCoverDir, 0755); err != nil {
				return nil, fmt.Errorf("creating per-command coverage dir: %w", err)
			}

			// Override GOCOVERDIR for this command.
			prevCoverDir, _ := s.LookupEnv("GOCOVERDIR")
			if err := s.Setenv("GOCOVERDIR", cmdCoverDir); err != nil {
				return nil, fmt.Errorf("setting GOCOVERDIR: %w", err)
			}

			ctx := s.Context()
			if err := hook(ctx, PhaseBefore, cmdText, 0); err != nil {
				return nil, fmt.Errorf("command hook before: %w", err)
			}

			waitFn, err := orig.Run(s, args...)
			if err != nil {
				// Restore GOCOVERDIR before returning error.
				s.Setenv("GOCOVERDIR", prevCoverDir)
				return nil, err
			}

			return func(s *script.State) (stdout, stderr string, err error) {
				stdout, stderr, err = waitFn(s)
				exitCode := 0
				if err != nil {
					exitCode = 1
				}

				hookErr := hook(ctx, PhaseAfter, cmdText, exitCode)

				// Restore GOCOVERDIR for subsequent commands.
				s.Setenv("GOCOVERDIR", prevCoverDir)

				// Load coverage from the per-command directory.
				if pod, loadErr := loader(cmdCoverDir); loadErr == nil {
					*coverages = append(*coverages, CommandCoverage{
						Command:  cmdText,
						Coverage: pod,
					})
				}

				if hookErr != nil && err == nil {
					err = fmt.Errorf("command hook after: %w", hookErr)
				}
				return stdout, stderr, err
			}, nil
		},
	)
}

// PerCommandCoverageHook returns a CommandHook that creates per-command
// GOCOVERDIR subdirectories. This is the standard hook for Approach A
// (binary-restart snapshots). The hook itself is a no-op — the actual
// directory creation and coverage loading is handled by wrapExecCmd.
func PerCommandCoverageHook() CommandHook {
	return func(_ context.Context, _ Phase, _ string, _ int) error {
		return nil
	}
}

package scripttest

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/tmc/covutil"
	"rsc.io/script"
)

// wrapExecCmd wraps the "exec" command in a script.Engine to call a
// CommandHook before and after each invocation. Each command gets its own
// GOCOVERDIR subdirectory under parentCoverDir so coverage is isolated
// per-command without delta math.
//
// The coverages slice is populated as commands complete. Appends are
// serialized by mu to be safe if rsc.io/script ever runs wait functions
// concurrently (today they run sequentially).
func wrapExecCmd(engine *script.Engine, hook CommandHook, parentCoverDir string, mu *sync.Mutex, coverages *[]CommandCoverage, loader func(string) (*covutil.Pod, error)) {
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
			if hook != nil {
				if err := hook(ctx, PhaseBefore, cmdText, 0); err != nil {
					return nil, fmt.Errorf("command hook before: %w", err)
				}
			}

			waitFn, err := orig.Run(s, args...)
			if err != nil {
				s.Setenv("GOCOVERDIR", prevCoverDir)
				return nil, err
			}

			return func(s *script.State) (stdout, stderr string, err error) {
				stdout, stderr, err = waitFn(s)
				exitCode := 0
				if err != nil {
					exitCode = 1
				}

				if hook != nil {
					if hookErr := hook(ctx, PhaseAfter, cmdText, exitCode); hookErr != nil && err == nil {
						err = fmt.Errorf("command hook after: %w", hookErr)
					}
				}

				// Restore GOCOVERDIR for subsequent commands.
				s.Setenv("GOCOVERDIR", prevCoverDir)

				// Load coverage from the per-command directory.
				if pod, loadErr := loader(cmdCoverDir); loadErr == nil && pod != nil {
					mu.Lock()
					*coverages = append(*coverages, CommandCoverage{
						Command:  cmdText,
						Coverage: pod,
					})
					mu.Unlock()
				}

				return stdout, stderr, err
			}, nil
		},
	)
}

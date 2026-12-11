package scripttest

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tmc/covutil"
	"rsc.io/script"
)

// CommandManifestSchemaVersion is the current schema_version written to
// cmd-N/manifest.json.
const CommandManifestSchemaVersion = 1

// CommandManifest describes a single wrapped command execution recorded in
// cmd-N/manifest.json.
type CommandManifest struct {
	SchemaVersion int      `json:"schema_version"`
	Index         int      `json:"index"`
	Cmd           string   `json:"cmd"`
	Args          []string `json:"args"`
	ExitCode      int      `json:"exit_code"`
	PodStatus     string   `json:"pod_status"`
	PodError      string   `json:"pod_error,omitempty"`
}

// wrapExecCmd wraps the "exec" command in a script.Engine to collect
// per-command coverage and invoke hook before and after each execution.
func wrapExecCmd(engine *script.Engine, hook CommandHook, parentCoverDir string, mu *sync.Mutex, coverages *[]CommandCoverage, loader func(string) (*covutil.Pod, error)) {
	wrapCommands(engine, []string{"exec"}, hook, parentCoverDir, mu, coverages, loader)
}

// wrapCommands wraps each named command in engine to call hook before and after
// each invocation. Each invocation gets its own GOCOVERDIR subdirectory
// (cmd-0, cmd-1, ...) under parentCoverDir and writes cmd-N/manifest.json on
// completion.
//
// GOCOVERDIR is restored immediately when orig.Run returns (after any child
// process has inherited its environment), so background commands ("exec x &")
// do not leak their per-command GOCOVERDIR to subsequent commands before wait.
//
// The coverages slice is populated as commands complete. Appends are
// serialized by mu to be safe if wait functions run concurrently.
func wrapCommands(engine *script.Engine, names []string, hook CommandHook, parentCoverDir string, mu *sync.Mutex, coverages *[]CommandCoverage, loader func(string) (*covutil.Pod, error)) {
	var cmdIndex atomic.Int64
	seen := make(map[string]bool, len(names))

	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true

		orig, ok := engine.Cmds[name]
		if !ok {
			continue
		}

		cmdName := name
		var usage script.CmdUsage
		if u := orig.Usage(); u != nil {
			usage = *u
		}

		engine.Cmds[cmdName] = script.Command(
			usage,
			func(s *script.State, args ...string) (script.WaitFunc, error) {
				cmdText := formatCommandText(cmdName, args)
				argsCopy := make([]string, len(args))
				copy(argsCopy, args)

				idx := int(cmdIndex.Add(1) - 1)
				cmdCoverDir := filepath.Join(parentCoverDir, fmt.Sprintf("cmd-%d", idx))
				if err := os.MkdirAll(cmdCoverDir, 0o755); err != nil {
					return nil, fmt.Errorf("creating per-command coverage dir: %w", err)
				}

				// Override GOCOVERDIR for this command and restore immediately
				// when Run returns so background commands ("exec x &") do not
				// leak cmd-N's GOCOVERDIR to subsequent commands.
				prevCoverDir, _ := s.LookupEnv("GOCOVERDIR")
				if err := s.Setenv("GOCOVERDIR", cmdCoverDir); err != nil {
					return nil, fmt.Errorf("setting GOCOVERDIR: %w", err)
				}
				defer s.Setenv("GOCOVERDIR", prevCoverDir)

				ctx := s.Context()
				if hook != nil {
					if err := hook(ctx, PhaseBefore, cmdText, 0); err != nil {
						return nil, fmt.Errorf("command hook before: %w", err)
					}
				}

				finalize := func(runErr error) error {
					exitCode := exitCodeFromError(runErr)

					if hook != nil {
						if hookErr := hook(ctx, PhaseAfter, cmdText, exitCode); hookErr != nil && runErr == nil {
							runErr = fmt.Errorf("command hook after: %w", hookErr)
						}
					}

					var pod *covutil.Pod
					var loadErr error
					if loader != nil {
						pod, loadErr = loader(cmdCoverDir)
					}

					podStatus, podError := classifyPodLoad(pod, loadErr)

					manifest := CommandManifest{
						SchemaVersion: CommandManifestSchemaVersion,
						Index:         idx,
						Cmd:           cmdName,
						Args:          argsCopy,
						ExitCode:      exitCode,
						PodStatus:     podStatus,
						PodError:      podError,
					}
					if writeErr := writeCommandManifest(cmdCoverDir, manifest); writeErr != nil && runErr == nil {
						runErr = fmt.Errorf("writing command manifest: %w", writeErr)
					}

					mu.Lock()
					*coverages = append(*coverages, CommandCoverage{
						Index:     idx,
						Command:   cmdText,
						ExitCode:  exitCode,
						PodStatus: podStatus,
						PodError:  podError,
						Coverage:  pod,
					})
					mu.Unlock()

					return runErr
				}

				waitFn, err := orig.Run(s, args...)
				if err != nil || waitFn == nil {
					return nil, finalize(err)
				}

				return func(s *script.State) (stdout, stderr string, err error) {
					stdout, stderr, err = waitFn(s)
					err = finalize(err)
					return stdout, stderr, err
				}, nil
			},
		)
	}
}

func formatCommandText(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + " " + strings.Join(args, " ")
}

func exitCodeFromError(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 1
}

func classifyPodLoad(pod *covutil.Pod, loadErr error) (status, errMsg string) {
	switch {
	case loadErr == nil && pod != nil:
		return "ok", ""
	case loadErr == nil && pod == nil:
		return "absent", ""
	case errors.Is(loadErr, errNoCoverageFiles):
		return "absent", ""
	default:
		return "load_error", loadErr.Error()
	}
}

func writeCommandManifest(dir string, m CommandManifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644)
}

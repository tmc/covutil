package scripttest

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmc/covutil"
	"rsc.io/script"
)

// Phase indicates whether a CommandHook is being called before or after a command.
type Phase int

const (
	PhaseBefore Phase = iota
	PhaseAfter
)

// CommandHook is called before and after each exec command in a script.
// Phase distinguishes before/after. For PhaseAfter, exitCode contains the
// command's exit status; for PhaseBefore it is always 0.
type CommandHook func(ctx context.Context, phase Phase, cmd string, exitCode int) error

// CommandCoverage holds per-command coverage data collected via command hooks.
type CommandCoverage struct {
	Index     int
	Command   string
	ExitCode  int
	PodStatus string
	PodError  string
	Coverage  *covutil.Pod
}

var errNoCoverageFiles = errors.New("no coverage files")

// CollectionMode defines how coverage data is collected during script execution.
type CollectionMode string

const (
	// ModeHarness uses test harness for coverage collection
	ModeHarness CollectionMode = "harness"
	// ModeOverlay uses build overlays for instrumentation
	ModeOverlay CollectionMode = "overlay"
	// ModeBoth combines both harness and overlay approaches
	ModeBoth CollectionMode = "both"
	// ModeAuto automatically selects the best approach
	ModeAuto CollectionMode = "auto"
)

// CoverageEngine provides scripttest execution with integrated coverage collection.
type CoverageEngine struct {
	mode               CollectionMode
	isolation          bool
	timeout            time.Duration
	workDir            string
	coverageDir        string
	environment        map[string]string
	binaries           map[string]string // name -> path to instrumented binary
	commandHook        CommandHook
	perCommandCoverage bool
	commandNames       []string
	mu                 sync.RWMutex
	coverageData       []*covutil.Pod
}

// Result represents the outcome of a script execution.
type Result struct {
	Name             string
	Success          bool
	Output           string
	Error            error
	Duration         time.Duration
	Coverage         *covutil.Pod
	CommandCoverages []CommandCoverage // per-command coverage when hook is set
}

// Option configures a CoverageEngine.
type Option func(*CoverageEngine)

// WithCoverageMode sets the coverage collection mode.
func WithCoverageMode(mode CollectionMode) Option {
	return func(e *CoverageEngine) {
		e.mode = mode
	}
}

// WithIsolation enables or disables coverage isolation between tests.
func WithIsolation(enabled bool) Option {
	return func(e *CoverageEngine) {
		e.isolation = enabled
	}
}

// WithTimeout sets the maximum execution time for scripts.
func WithTimeout(timeout time.Duration) Option {
	return func(e *CoverageEngine) {
		e.timeout = timeout
	}
}

// WithWorkDir sets the working directory for script execution.
func WithWorkDir(dir string) Option {
	return func(e *CoverageEngine) {
		e.workDir = dir
	}
}

// WithEnvironment sets additional environment variables.
func WithEnvironment(env map[string]string) Option {
	return func(e *CoverageEngine) {
		if e.environment == nil {
			e.environment = make(map[string]string)
		}
		for k, v := range env {
			e.environment[k] = v
		}
	}
}

// WithCommandHook sets a hook that is called before and after each exec
// command in a script. This enables per-command coverage collection.
// The hook may be nil — per-command GOCOVERDIR subdirectories are always
// created when this option is used; the hook adds custom before/after logic.
func WithCommandHook(hook CommandHook) Option {
	return func(e *CoverageEngine) {
		e.commandHook = hook
		e.perCommandCoverage = true
	}
}

// WithPerCommandCoverage enables per-command coverage collection using
// per-command GOCOVERDIR subdirectories. Equivalent to WithCommandHook(nil).
func WithPerCommandCoverage() Option {
	return func(e *CoverageEngine) {
		e.perCommandCoverage = true
	}
}

// WithCommandCoverage enables per-command coverage collection for the named
// script commands (e.g. "exec", "mycmd"). Callers can use this to wrap custom
// SUT-invoking script.Cmd implementations without wrapping built-ins like
// cmp or grep. If no names are provided, it defaults to "exec".
func WithCommandCoverage(names ...string) Option {
	return func(e *CoverageEngine) {
		e.perCommandCoverage = true
		if len(names) == 0 {
			e.commandNames = []string{"exec"}
			return
		}
		e.commandNames = append([]string(nil), names...)
	}
}

func (e *CoverageEngine) wrappedCommandNames() []string {
	if len(e.commandNames) == 0 {
		return []string{"exec"}
	}
	return e.commandNames
}

// WithInstrumentedBinaries adds pre-built coverage-instrumented binaries
// to the engine. These binaries will be available on PATH during script execution.
// The map keys are binary names and values are filesystem paths.
func WithInstrumentedBinaries(binaries map[string]string) Option {
	return func(e *CoverageEngine) {
		if e.binaries == nil {
			e.binaries = make(map[string]string)
		}
		for k, v := range binaries {
			e.binaries[k] = v
		}
	}
}

// BuildInstrumented builds a Go package with coverage instrumentation enabled.
// It runs `go build -cover -o output pkg` and returns the path to the
// instrumented binary. The binary will write coverage data to GOCOVERDIR
// when it exits.
func BuildInstrumented(ctx context.Context, pkg, output string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "build", "-cover", "-o", output, pkg)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("go build -cover %s: %w", pkg, err)
	}
	return output, nil
}

// NewCoverageEngine creates a new coverage-enabled scripttest engine.
func NewCoverageEngine(options ...Option) *CoverageEngine {
	engine := &CoverageEngine{
		mode:        ModeAuto,
		isolation:   true,
		timeout:     5 * time.Minute,
		environment: make(map[string]string),
	}

	for _, opt := range options {
		opt(engine)
	}

	// Set up working directory
	if engine.workDir == "" {
		if wd, err := os.Getwd(); err == nil {
			engine.workDir = wd
		} else {
			engine.workDir = os.TempDir()
		}
	}

	// Set up coverage directory
	engine.coverageDir = filepath.Join(engine.workDir, "coverage")
	os.MkdirAll(engine.coverageDir, 0755)

	return engine
}

// RunScript executes a script with coverage collection.
func (e *CoverageEngine) RunScript(name, content string) (*Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	start := time.Now()
	result := &Result{
		Name: name,
	}

	// Create isolated environment if requested
	var coverDir string
	if e.isolation {
		coverDir = filepath.Join(e.coverageDir, fmt.Sprintf("test-%s-%d", name, start.UnixNano()))
		os.MkdirAll(coverDir, 0755)
	} else {
		coverDir = e.coverageDir
	}

	// Set up script environment
	scriptEnv := make([]string, 0, len(e.environment)+4)
	for k, v := range e.environment {
		scriptEnv = append(scriptEnv, fmt.Sprintf("%s=%s", k, v))
	}
	scriptEnv = append(scriptEnv, fmt.Sprintf("GOCOVERDIR=%s", coverDir))
	scriptEnv = append(scriptEnv, "GO_INTEGRATION_COVERAGE=1")

	// Create a bin directory with instrumented binaries and prepend to PATH.
	if len(e.binaries) > 0 {
		binDir := filepath.Join(coverDir, "bin")
		os.MkdirAll(binDir, 0755)
		for name, srcPath := range e.binaries {
			dst := filepath.Join(binDir, name)
			// Copy or symlink the instrumented binary.
			if err := os.Symlink(srcPath, dst); err != nil {
				// Fall back to copying if symlink fails (e.g. cross-device).
				data, readErr := os.ReadFile(srcPath)
				if readErr != nil {
					return nil, fmt.Errorf("reading instrumented binary %s: %w", srcPath, readErr)
				}
				if writeErr := os.WriteFile(dst, data, 0755); writeErr != nil {
					return nil, fmt.Errorf("copying instrumented binary to %s: %w", dst, writeErr)
				}
			}
		}
		scriptEnv = append(scriptEnv, fmt.Sprintf("PATH=%s:%s", binDir, os.Getenv("PATH")))
	}

	// Create script engine
	engine := script.NewEngine()

	// Install per-command coverage hook if configured.
	var cmdCoverages []CommandCoverage
	var cmdMu sync.Mutex
	if e.perCommandCoverage {
		wrapCommands(engine, e.wrappedCommandNames(), e.commandHook, coverDir, &cmdMu, &cmdCoverages, func(dir string) (*covutil.Pod, error) {
			return e.loadCoverageFromDir(dir)
		})
	}

	// Configure timeout
	ctx := context.Background()
	if e.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.timeout)
		defer cancel()
	}

	// Execute script
	state, err := script.NewState(ctx, e.workDir, scriptEnv)
	if err != nil {
		result.Error = fmt.Errorf("failed to create script state: %w", err)
		result.Duration = time.Since(start)
		return result, result.Error
	}

	// Run the script
	var output bytes.Buffer
	contentReader := bufio.NewReader(strings.NewReader(content))
	err = engine.Execute(state, name, contentReader, &output)
	result.Output = output.String()
	result.Duration = time.Since(start)

	if err != nil {
		result.Error = err
		result.Success = false
	} else {
		result.Success = true
	}

	// Collect coverage data
	if coverage, err := e.loadCoverageFromDir(coverDir); err == nil {
		result.Coverage = coverage
		e.coverageData = append(e.coverageData, coverage)
	}
	result.CommandCoverages = cmdCoverages

	return result, nil
}

// RunTest executes a test using the Go testing framework integration.
func (e *CoverageEngine) RunTest(t *testing.T, name, content string) *Result {
	result, err := e.RunScript(name, content)
	if err != nil {
		t.Errorf("Script %s failed: %v", name, err)
	}
	return result
}

// CollectCoverage aggregates all collected coverage data.
func (e *CoverageEngine) CollectCoverage() (*covutil.CoverageSet, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if len(e.coverageData) == 0 {
		return &covutil.CoverageSet{}, nil
	}

	// Create coverage set with all collected pods
	coverageSet := &covutil.CoverageSet{
		Pods: make([]*covutil.Pod, len(e.coverageData)),
	}
	copy(coverageSet.Pods, e.coverageData)

	return coverageSet, nil
}

// Reset clears all collected coverage data.
func (e *CoverageEngine) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.coverageData = nil
}

// loadCoverageFromDir loads coverage data from a GOCOVERDIR directory.
// It reads covmeta.* and covcounters.* files written by coverage-instrumented
// binaries and returns the first Pod found, or an error if the directory
// contains no valid coverage data.
func (e *CoverageEngine) loadCoverageFromDir(dir string) (*covutil.Pod, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading coverage dir: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w in %s", errNoCoverageFiles, dir)
	}

	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("loading coverage set from %s: %w", dir, err)
	}
	if len(set.Pods) == 0 {
		return nil, fmt.Errorf("%w in %s", errNoCoverageFiles, dir)
	}

	// Return the first pod, enriched with engine labels.
	pod := set.Pods[0]
	if pod.Labels == nil {
		pod.Labels = make(map[string]string)
	}
	pod.Labels["source"] = "scripttest"
	pod.Labels["coverage_dir"] = dir
	// Derive script name from the coverage directory name when using isolation.
	// The directory is named "test-<scriptName>-<timestamp>".
	if base := filepath.Base(dir); strings.HasPrefix(base, "test-") {
		parts := strings.SplitN(base, "-", 3)
		if len(parts) >= 2 {
			pod.Labels["script_name"] = parts[1]
		}
	}
	for k, v := range e.environment {
		if label, ok := strings.CutPrefix(k, "COVUTIL_LABEL_"); ok {
			pod.Labels[label] = v
		}
	}

	// If multiple pods exist, merge remaining into sub-pods.
	if len(set.Pods) > 1 {
		pod.SubPods = set.Pods[1:]
	}

	return pod, nil
}

// GetStats returns statistics about the coverage engine.
func (e *CoverageEngine) GetStats() map[string]any {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return map[string]any{
		"mode":         string(e.mode),
		"isolation":    e.isolation,
		"timeout":      e.timeout.String(),
		"tests_run":    len(e.coverageData),
		"coverage_dir": e.coverageDir,
		"work_dir":     e.workDir,
	}
}

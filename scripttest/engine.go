package scripttest

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tmc/covutil"
	"rsc.io/script"
)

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
	mode         CollectionMode
	isolation    bool
	timeout      time.Duration
	workDir      string
	coverageDir  string
	environment  map[string]string
	mu           sync.RWMutex
	coverageData []*covutil.Pod
}

// Result represents the outcome of a script execution.
type Result struct {
	Name     string
	Success  bool
	Output   string
	Error    error
	Duration time.Duration
	Coverage *covutil.Pod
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
	scriptEnv := make([]string, 0, len(e.environment)+2)
	for k, v := range e.environment {
		scriptEnv = append(scriptEnv, fmt.Sprintf("%s=%s", k, v))
	}
	scriptEnv = append(scriptEnv, fmt.Sprintf("GOCOVERDIR=%s", coverDir))
	scriptEnv = append(scriptEnv, "GO_INTEGRATION_COVERAGE=1")

	// Create script engine
	engine := script.NewEngine()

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

// loadCoverageFromDir loads coverage data from a directory.
func (e *CoverageEngine) loadCoverageFromDir(dir string) (*covutil.Pod, error) {
	// This would typically use covutil's coverage loading functionality
	// For now, return a placeholder implementation
	return &covutil.Pod{}, nil
}

// GetStats returns statistics about the coverage engine.
func (e *CoverageEngine) GetStats() map[string]interface{} {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return map[string]interface{}{
		"mode":          string(e.mode),
		"isolation":     e.isolation,
		"timeout":       e.timeout.String(),
		"tests_run":     len(e.coverageData),
		"coverage_dir":  e.coverageDir,
		"work_dir":      e.workDir,
	}
}
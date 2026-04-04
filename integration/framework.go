package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"

	"github.com/tmc/covutil"
)

// CollectionMode defines how coverage data is collected during integration tests.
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

// TestType defines the type of integration test.
type TestType string

const (
	// TypeUnit represents unit tests
	TypeUnit TestType = "unit"
	// TypeIntegration represents integration tests
	TypeIntegration TestType = "integration"
	// TypeE2E represents end-to-end tests
	TypeE2E TestType = "e2e"
	// TypeService represents service/daemon tests
	TypeService TestType = "service"
	// TypePerformance represents performance/load tests
	TypePerformance TestType = "performance"
)

// TestSpec defines the specification for an integration test.
type TestSpec struct {
	Name         string
	Type         TestType
	Binary       string
	Args         []string
	Script       string
	Environment  map[string]string
	WorkDir      string
	Timeout      time.Duration
	Port         int
	Dependencies []string
	Resources    ResourceLimits
}

// ResourceLimits defines resource constraints for test execution.
type ResourceLimits struct {
	Memory string // e.g., "512M"
	CPU    string // e.g., "0.5"
	Disk   string // e.g., "1G"
}

// TestResult represents the outcome of an integration test.
type TestResult struct {
	Name      string
	Type      TestType
	Success   bool
	Output    string
	Error     error
	Duration  time.Duration
	Coverage  *covutil.Pod
	Metrics   map[string]interface{}
	Resources ResourceUsage
}

// ResourceUsage tracks actual resource usage during test execution.
type ResourceUsage struct {
	PeakMemory string
	CPUTime    time.Duration
	DiskUsage  string
}

// Service represents a running service in the integration environment.
type Service struct {
	Name    string
	Binary  string
	Process *os.Process
	Port    int
	PID     int
	Started time.Time
}

// Framework provides multi-level coverage collection for integration tests.
type Framework struct {
	mode        CollectionMode
	workDir     string
	coverageDir string
	services    map[string]*Service
	coverage    []*covutil.Pod
	environment map[string]string
	mu          sync.RWMutex
}

// Option configures a Framework.
type Option func(*Framework)

// WithMode sets the coverage collection mode.
func WithMode(mode CollectionMode) Option {
	return func(f *Framework) {
		f.mode = mode
	}
}

// WithWorkDir sets the working directory for tests.
func WithWorkDir(dir string) Option {
	return func(f *Framework) {
		f.workDir = dir
	}
}

// WithEnvironment sets global environment variables.
func WithEnvironment(env map[string]string) Option {
	return func(f *Framework) {
		if f.environment == nil {
			f.environment = make(map[string]string)
		}
		for k, v := range env {
			f.environment[k] = v
		}
	}
}

// NewFramework creates a new integration testing framework.
func NewFramework(mode CollectionMode, options ...Option) *Framework {
	framework := &Framework{
		mode:     mode,
		services: make(map[string]*Service),
		coverage: make([]*covutil.Pod, 0),
	}

	for _, opt := range options {
		opt(framework)
	}

	// Set up working directory
	if framework.workDir == "" {
		if wd, err := os.Getwd(); err == nil {
			framework.workDir = wd
		} else {
			framework.workDir = os.TempDir()
		}
	}

	// Set up coverage directory
	framework.coverageDir = filepath.Join(framework.workDir, "integration-coverage")
	os.MkdirAll(framework.coverageDir, 0755)

	return framework
}

// RunTest executes a single integration test.
func (f *Framework) RunTest(spec TestSpec) (*TestResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	start := time.Now()
	result := &TestResult{
		Name:    spec.Name,
		Type:    spec.Type,
		Metrics: make(map[string]interface{}),
	}

	// Create test-specific coverage directory
	testCoverDir := filepath.Join(f.coverageDir, fmt.Sprintf("%s-%d", spec.Name, start.UnixNano()))
	os.MkdirAll(testCoverDir, 0755)

	// Set up environment
	env := f.buildEnvironment(spec, testCoverDir)

	// Execute based on test type
	var err error
	switch spec.Type {
	case TypeUnit:
		err = f.runUnitTest(spec, env, result)
	case TypeIntegration:
		err = f.runIntegrationTest(spec, env, result)
	case TypeE2E:
		err = f.runE2ETest(spec, env, result)
	case TypeService:
		err = f.runServiceTest(spec, env, result)
	case TypePerformance:
		err = f.runPerformanceTest(spec, env, result)
	default:
		err = fmt.Errorf("unknown test type: %s", spec.Type)
	}

	result.Duration = time.Since(start)
	result.Success = (err == nil)
	result.Error = err

	// Collect coverage
	if coverage, err := f.loadCoverageFromDir(testCoverDir); err == nil {
		result.Coverage = coverage
		f.coverage = append(f.coverage, coverage)
	}

	return result, err
}

// StartService starts a long-running service for integration testing.
func (f *Framework) StartService(spec TestSpec) (*TestResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, exists := f.services[spec.Name]; exists {
		return nil, fmt.Errorf("service %s is already running", spec.Name)
	}

	// Check dependencies
	for _, dep := range spec.Dependencies {
		if _, exists := f.services[dep]; !exists {
			return nil, fmt.Errorf("dependency %s is not running", dep)
		}
	}

	start := time.Now()
	result := &TestResult{
		Name: spec.Name,
		Type: spec.Type,
	}

	// Create service-specific coverage directory
	serviceCoverDir := filepath.Join(f.coverageDir, spec.Name)
	os.MkdirAll(serviceCoverDir, 0755)

	// Set up environment
	env := f.buildEnvironment(spec, serviceCoverDir)

	// Start the service
	cmd := exec.Command(spec.Binary, spec.Args...)
	cmd.Env = env
	if spec.WorkDir != "" {
		cmd.Dir = spec.WorkDir
	} else {
		cmd.Dir = f.workDir
	}

	if err := cmd.Start(); err != nil {
		result.Error = fmt.Errorf("failed to start service %s: %w", spec.Name, err)
		result.Duration = time.Since(start)
		return result, result.Error
	}

	// Create service record
	service := &Service{
		Name:    spec.Name,
		Binary:  spec.Binary,
		Process: cmd.Process,
		Port:    spec.Port,
		PID:     cmd.Process.Pid,
		Started: start,
	}

	f.services[spec.Name] = service
	result.Success = true
	result.Duration = time.Since(start)

	return result, nil
}

// StopService stops a running service.
func (f *Framework) StopService(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	service, exists := f.services[name]
	if !exists {
		return fmt.Errorf("service %s is not running", name)
	}

	// Terminate the process
	if err := service.Process.Kill(); err != nil {
		return fmt.Errorf("failed to stop service %s: %w", name, err)
	}

	// Wait for process to exit
	service.Process.Wait()

	// Collect final coverage
	serviceCoverDir := filepath.Join(f.coverageDir, name)
	if coverage, err := f.loadCoverageFromDir(serviceCoverDir); err == nil {
		f.coverage = append(f.coverage, coverage)
	}

	delete(f.services, name)
	return nil
}

// GetCoverage returns the aggregated coverage data.
func (f *Framework) GetCoverage() *covutil.CoverageSet {
	f.mu.RLock()
	defer f.mu.RUnlock()

	coverageSet := &covutil.CoverageSet{
		Pods: make([]*covutil.Pod, len(f.coverage)),
	}
	copy(coverageSet.Pods, f.coverage)

	return coverageSet
}

// Cleanup stops all services and cleans up resources.
func (f *Framework) Cleanup() error {
	f.mu.Lock()
	defer f.mu.Unlock()

	var errors []error

	// Stop all running services
	for name := range f.services {
		if err := f.StopService(name); err != nil {
			errors = append(errors, err)
		}
	}

	// Clean up coverage directory if requested
	// (Implementation could include cleanup options)

	if len(errors) > 0 {
		return fmt.Errorf("cleanup errors: %v", errors)
	}

	return nil
}

// buildEnvironment creates the environment for test execution.
func (f *Framework) buildEnvironment(spec TestSpec, coverDir string) []string {
	env := os.Environ()

	// Add global environment
	for k, v := range f.environment {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	// Add test-specific environment
	for k, v := range spec.Environment {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}

	// Add coverage environment
	env = append(env, fmt.Sprintf("GOCOVERDIR=%s", coverDir))
	env = append(env, "GO_INTEGRATION_COVERAGE=1")

	return env
}

// Helper methods for different test types
func (f *Framework) runUnitTest(spec TestSpec, env []string, result *TestResult) error {
	// Implementation for unit test execution
	return fmt.Errorf("unit test execution not implemented")
}

func (f *Framework) runIntegrationTest(spec TestSpec, env []string, result *TestResult) error {
	// Implementation for integration test execution
	return fmt.Errorf("integration test execution not implemented")
}

func (f *Framework) runE2ETest(spec TestSpec, env []string, result *TestResult) error {
	// Implementation for E2E test execution using the script
	return fmt.Errorf("E2E test execution not implemented")
}

func (f *Framework) runServiceTest(spec TestSpec, env []string, result *TestResult) error {
	// Implementation for service test execution
	return fmt.Errorf("service test execution not implemented")
}

func (f *Framework) runPerformanceTest(spec TestSpec, env []string, result *TestResult) error {
	// Implementation for performance test execution
	return fmt.Errorf("performance test execution not implemented")
}

func (f *Framework) loadCoverageFromDir(dir string) (*covutil.Pod, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("reading coverage dir: %w", err)
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no coverage files in %s", dir)
	}

	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("loading coverage set from %s: %w", dir, err)
	}
	if len(set.Pods) == 0 {
		return nil, fmt.Errorf("no coverage pods found in %s", dir)
	}

	pod := set.Pods[0]
	if pod.Labels == nil {
		pod.Labels = make(map[string]string)
	}
	pod.Labels["source"] = "integration"
	pod.Labels["coverage_dir"] = dir

	if len(set.Pods) > 1 {
		pod.SubPods = set.Pods[1:]
	}

	return pod, nil
}
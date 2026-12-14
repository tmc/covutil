// Package synthetic provides comprehensive functionality for generating synthetic coverage data
// for non-Go artifacts such as scripts, configuration files, templates, and other resources.
//
// The package uses a modular architecture with separate subpackages for different script parsers,
// making it highly extensible and maintainable.
//
// # Architecture Overview
//
// The package offers different types of trackers for various artifact types:
//
//   - BasicTracker: Generic tracker for any type of artifact
//   - ScriptTracker: Specialized tracker with access to registered parsers from subpackages
//
// # Parser Subpackages
//
// Script parsers are organized in subpackages under synthetic/parsers/:
//
//   - parsers/bash: Advanced bash syntax with functions, arrays, here docs
//   - parsers/shell: POSIX shell compatibility
//   - parsers/golang: Go source syntax including functions, control flow, assignments, and calls
//   - parsers/ecmascript: JavaScript and TypeScript syntax for static line coverage
//   - parsers/python: Python 3 syntax including classes, decorators, imports
//   - parsers/gotemplate: Go template directives and functions
//   - parsers/scripttest: Go's scripttest format for integration tests (300+ commands)
//   - parsers/defaults: Provides all built-in parsers
//
// # Supported Script Types
//
// The ScriptTracker automatically detects and uses appropriate parsers for:
//
//   - Bash scripts (.bash, bash): Advanced bash syntax with functions, arrays, here docs
//   - Shell scripts (.sh, shell): POSIX shell compatibility
//   - Go source (.go, go): Go functions, control flow, assignments, and calls
//   - JavaScript files (.js, .jsx, javascript): imports, exports, functions, classes, assignments, and calls
//   - TypeScript files (.ts, .tsx, typescript): imports, exports, types, awaits, classes, and calls
//   - Python scripts (.py, python): Python 3 syntax including classes, decorators, imports
//   - Go templates (.tmpl, gotemplate): Go template directives and functions
//   - Scripttest files (.txt, .txtar, scripttest): Go's scripttest format for integration tests
//
// # Basic Usage
//
//	// Create a basic tracker
//	tracker := synthetic.NewBasicTracker(
//		synthetic.WithLabels(map[string]string{"test": "my-test"}),
//	)
//
//	// Track execution of artifact locations
//	tracker.Track("my-script.sh", "5", true)  // Line 5 executed
//	tracker.Track("my-script.sh", "10", false) // Line 10 not executed
//
//	// Generate coverage data
//	pod, err := tracker.GeneratePod()
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Write coverage data
//	err = covutil.WritePodToDirectory("coverage", pod)
//
// # Script Tracking
//
//	// Create a script tracker
//	tracker := synthetic.NewScriptTracker(
//		synthetic.WithTestName("integration-test"),
//	)
//
//	// Parse and set up tracking for a script
//	err := tracker.ParseAndTrack(scriptContent, "test.sh", "bash", "my-test")
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Track execution of specific lines
//	tracker.TrackExecution("test.sh", "my-test", 5)
//	tracker.TrackExecution("test.sh", "my-test", 10)
//
//	// Generate report
//	report := tracker.GetReport()
//	fmt.Println(report)
//
// # Bash Script Example
//
//	bashScript := `#!/bin/bash
//	# Setup script
//	export PATH=/usr/local/bin:$PATH
//	LOGFILE=/tmp/test.log
//
//	function cleanup() {
//	    rm -f "$LOGFILE"
//	}
//	trap cleanup EXIT
//
//	if [[ ! -f "$LOGFILE" ]]; then
//	    touch "$LOGFILE"
//	fi
//
//	echo "Starting test" >> "$LOGFILE"
//	./run-tests.sh 2>&1 | tee -a "$LOGFILE"`
//
//	tracker := synthetic.NewScriptTracker()
//	err := tracker.ParseAndTrack(bashScript, "setup.bash", "bash", "integration-test")
//
//	// Simulate execution tracking
//	tracker.TrackExecution("setup.bash", "integration-test", 3) // export PATH
//	tracker.TrackExecution("setup.bash", "integration-test", 4) // LOGFILE assignment
//	tracker.TrackExecution("setup.bash", "integration-test", 9) // if statement
//	tracker.TrackExecution("setup.bash", "integration-test", 13) // echo command
//
// # Python Script Example
//
//	pythonScript := `#!/usr/bin/env python3
//	import sys
//	import json
//	from pathlib import Path
//
//	class TestRunner:
//	    def __init__(self, config_path):
//	        self.config = self.load_config(config_path)
//
//	    def load_config(self, path):
//	        with open(path) as f:
//	            return json.load(f)
//
//	    def run_tests(self):
//	        for test in self.config["tests"]:
//	            print(f"Running {test}")
//	            if not self.execute_test(test):
//	                return False
//	        return True
//
//	if __name__ == "__main__":
//	    runner = TestRunner(sys.argv[1])
//	    success = runner.run_tests()
//	    sys.exit(0 if success else 1)`
//
//	tracker := synthetic.NewScriptTracker()
//	err := tracker.ParseAndTrack(pythonScript, "test_runner.py", "python", "python-test")
//
//	// Track execution
//	tracker.TrackExecution("test_runner.py", "python-test", 2) // import sys
//	tracker.TrackExecution("test_runner.py", "python-test", 7) // class definition
//	tracker.TrackExecution("test_runner.py", "python-test", 20) // if __name__
//
// # Go Template Example
//
//	goTemplate := `{{/* Configuration template */}}
//	apiVersion: v1
//	kind: ConfigMap
//	metadata:
//	  name: {{.Name}}
//	  namespace: {{.Namespace | default "default"}}
//	data:
//	  config.yaml: |
//	    {{if .Debug}}
//	    log_level: debug
//	    {{else}}
//	    log_level: info
//	    {{end}}
//
//	    servers:
//	    {{range .Servers}}
//	    - name: {{.Name}}
//	      url: {{.URL}}
//	      {{if .TLS}}
//	      tls: true
//	      {{end}}
//	    {{end}}`
//
//	tracker := synthetic.NewScriptTracker()
//	err := tracker.ParseAndTrack(goTemplate, "config.tmpl", "gotemplate", "template-test")
//
//	// Track template execution
//	tracker.TrackExecution("config.tmpl", "template-test", 5) // .Name
//	tracker.TrackExecution("config.tmpl", "template-test", 8) // if .Debug
//	tracker.TrackExecution("config.tmpl", "template-test", 15) // range .Servers
//
// # Scripttest Example
//
//	scripttestContent := `# Integration test for go build
//	exec go version
//	stdout 'go version'
//
//	# Test building the project
//	go build -o test-binary .
//	exists test-binary
//
//	# Run the binary
//	exec ./test-binary --help
//	stdout 'Usage:'
//
//	# Test with invalid flag
//	! exec ./test-binary --invalid-flag
//	stderr 'unknown flag'
//
//	# Cleanup
//	rm test-binary`
//
//	tracker := synthetic.NewScriptTracker()
//	err := tracker.ParseAndTrack(scripttestContent, "build_test.txt", "scripttest", "build-test")
//
//	// Track scripttest execution
//	tracker.TrackExecution("build_test.txt", "build-test", 2) // exec go version
//	tracker.TrackExecution("build_test.txt", "build-test", 5) // go build
//	tracker.TrackExecution("build_test.txt", "build-test", 6) // exists test-binary
//
// # Advanced Features
//
// ## Multi-Language Support
//
// The ScriptTracker automatically detects and parses different script types:
//
//	tracker := synthetic.NewScriptTracker()
//
//	// Each script type is parsed with its specific parser
//	tracker.ParseAndTrack(bashContent, "deploy.bash", "bash", "deploy-test")
//	tracker.ParseAndTrack(pythonContent, "analyze.py", "python", "analysis-test")
//	tracker.ParseAndTrack(templateContent, "config.tmpl", "gotemplate", "config-test")
//	tracker.ParseAndTrack(scripttestContent, "integration.txt", "scripttest", "integration-test")
//
//	// Generate unified coverage report
//	report := tracker.GetReport()
//	pod, _ := tracker.GeneratePod()
//
// ## Real-World Integration Patterns
//
// ### CI/CD Pipeline Coverage
//
//	func TestCIPipeline(t *testing.T) {
//		tracker := synthetic.NewScriptTracker(
//			synthetic.WithTestName("ci-pipeline"),
//			synthetic.WithLabels(map[string]string{
//				"stage":       "integration",
//				"environment": "ci",
//			}),
//		)
//
//		// Track deployment script
//		deployScript := `#!/bin/bash
//		set -euo pipefail
//		echo "Starting deployment..."
//		kubectl apply -f manifests/
//		kubectl rollout status deployment/myapp
//		./scripts/run-smoke-tests.sh`
//
//		err := tracker.ParseAndTrack(deployScript, "deploy.sh", "bash", "ci-pipeline")
//		require.NoError(t, err)
//
//		// Track configuration template
//		configTemplate := `apiVersion: v1
//		kind: ConfigMap
//		metadata:
//		  name: {{.AppName}}-config
//		data:
//		  config.yaml: |
//		    {{if .Production}}
//		    log_level: info
//		    {{else}}
//		    log_level: debug
//		    {{end}}
//		    database:
//		      host: {{.Database.Host}}`
//
//		err = tracker.ParseAndTrack(configTemplate, "config.tmpl", "gotemplate", "ci-pipeline")
//		require.NoError(t, err)
//
//		// Execute pipeline and track coverage
//		executePipelineWithCoverage(t, tracker)
//
//		// Generate comprehensive report
//		coverage := tracker.GetReport()
//		assert.Contains(t, coverage, "deploy.sh")
//		assert.Contains(t, coverage, "config.tmpl")
//	}
//
// ### Integration with Go Coverage
//
//	func TestCompleteIntegration(t *testing.T) {
//		// Collect Go coverage
//		goCoverage, err := covutil.LoadCoverageSet(os.DirFS(os.Getenv("GOCOVERDIR")))
//		require.NoError(t, err)
//
//		// Collect synthetic coverage
//		tracker := synthetic.NewScriptTracker(
//			synthetic.WithTestName("integration"),
//		)
//		err = tracker.ParseAndTrack(deploymentScript, "deploy.sh", "bash", "integration")
//		require.NoError(t, err)
//
//		// Track execution
//		tracker.TrackExecution("deploy.sh", "integration", 3)
//		tracker.TrackExecution("deploy.sh", "integration", 4)
//
//		// Generate synthetic pod
//		syntheticPod, err := tracker.GeneratePod()
//		require.NoError(t, err)
//
//		// Combine coverage sets
//		combinedSet := &covutil.CoverageSet{
//			Pods: append(goCoverage.Pods, syntheticPod),
//		}
//
//		// Generate unified HTML report
//		htmlReport, err := covutil.GenerateHTMLReport(combinedSet)
//		require.NoError(t, err)
//		err = os.WriteFile("coverage-report.html", htmlReport, 0644)
//	}
//
// ### Performance and Load Testing Coverage
//
//	func TestLoadTestCoverage(t *testing.T) {
//		tracker := synthetic.NewScriptTracker(
//			synthetic.WithTestName("load-test"),
//			synthetic.WithLabels(map[string]string{
//				"test_type": "performance",
//				"target":    "api",
//			}),
//		)
//
//		loadTestScript := `#!/bin/bash
//		# Performance test script
//		ab -n 1000 -c 10 http://localhost:8080/api/users > results.txt
//		if grep -q "failed: 0" results.txt; then
//		    echo "Load test passed"
//		else
//		    echo "Load test failed"
//		    exit 1
//		fi
//		wrk -t4 -c10 -d30s http://localhost:8080/api/metrics
//		./scripts/analyze-performance.py results.txt`
//
//		err := tracker.ParseAndTrack(loadTestScript, "load-test.sh", "bash", "load-test")
//		require.NoError(t, err)
//
//		// Simulate load test execution
//		tracker.TrackExecution("load-test.sh", "load-test", 3) // ab command
//		tracker.TrackExecution("load-test.sh", "load-test", 4) // grep check
//		tracker.TrackExecution("load-test.sh", "load-test", 5) // echo success
//		tracker.TrackExecution("load-test.sh", "load-test", 9) // wrk command
//
//		coverage := tracker.GetReport()
//		t.Logf("Load test coverage: %s", coverage)
//	}
//
// ## Parser-Specific Features
//
// ### Bash Parser Features:
//   - Function definitions and calls
//   - Here documents (<<EOF)
//   - Advanced test constructs ([[ ]] vs [ ])
//   - Bash-specific builtins (declare, local, shopt)
//   - Process substitution and command substitution
//   - Arrays and associative arrays
//   - Conditional execution (&& ||)
//   - Pipeline commands (cmd1 | cmd2)
//
// ### Python Parser Features:
//   - Import statements and from-imports
//   - Class and function definitions
//   - Decorators (@property, @staticmethod)
//   - Context managers (with statements)
//   - Exception handling (try/except/finally)
//   - Comprehensions and generators
//   - Multiline string handling
//   - Async/await patterns
//
// ### Go Template Parser Features:
//   - Template directives (if, range, with)
//   - Template functions (printf, len, index)
//   - Variable assignments ({{$var := .Value}})
//   - Template inclusion (template, block, define)
//   - Pipeline operations ({{.Value | function}})
//   - Comparison functions (eq, ne, lt, gt)
//   - Sprig function library support
//
// ### Scripttest Parser Features:
//   - All Go scripttest commands (exec, go, exists, cmp)
//   - Negation support (! exec, ! exists)
//   - Environment manipulation (env, unenv, setenv)
//   - File operations (mkdir, rm, cp, mv)
//   - Text processing (grep, sed, awk)
//   - Process control (skip, stop, wait)
//   - Condition testing (cmpenv, cond)
//   - Archive operations (unquote, quote)
//
// # Integration with covutil
//
// The synthetic package seamlessly integrates with the main covutil package:
//
//	// Load real Go coverage data
//	realSet, err := covutil.LoadCoverageSetFromDirectory("real-coverage")
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Generate synthetic coverage for scripts
//	scriptTracker := synthetic.NewScriptTracker()
//	err = scriptTracker.ParseAndTrack(deployScript, "deploy.sh", "bash", "deployment")
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Simulate script execution tracking
//	scriptTracker.TrackExecution("deploy.sh", "deployment", 5)
//	scriptTracker.TrackExecution("deploy.sh", "deployment", 10)
//
//	syntheticPod, err := scriptTracker.GeneratePod()
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Combine real and synthetic coverage
//	combinedSet := &covutil.CoverageSet{
//		Pods: append(realSet.Pods, syntheticPod),
//	}
//
//	// Generate unified HTML report
//	htmlReport, err := covutil.GenerateHTMLReport(combinedSet)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	// Write to file
//	err = os.WriteFile("coverage-report.html", htmlReport, 0644)
//
// # Custom Parsers and Extensibility
//
// The package uses a modular parser architecture with explicit registries.
// Parsers are organized in subpackages and can be easily extended.
//
// ## Parser Registry System
//
// The parsers.Registry manages parser registration and lookup:
//
//	import "github.com/tmc/covutil/synthetic/parsers"
//
//	registry := parsers.NewRegistry()
//	err := registry.Register(myParser)
//	parser, exists := registry.Get("mytype")
//	allParsers := registry.List()
//	tracker := synthetic.NewScriptTrackerWithRegistry(registry)
//
// ## Implementing Custom Parsers
//
// Implement custom parsers by implementing the parsers.Parser interface:
//
//	import "github.com/tmc/covutil/synthetic/parsers"
//
//	// Example: YAML parser for tracking configuration changes
//	type YAMLParser struct{}
//
//	func (p *YAMLParser) Name() string {
//		return "yaml"
//	}
//
//	func (p *YAMLParser) Extensions() []string {
//		return []string{".yaml", ".yml", "yaml"}
//	}
//
//	func (p *YAMLParser) Description() string {
//		return "YAML configuration files"
//	}
//
//	func (p *YAMLParser) ParseScript(content string) map[int]string {
//		lines := strings.Split(content, "\n")
//		commands := make(map[int]string)
//
//		for i, line := range lines {
//			lineNum := i + 1
//			trimmed := strings.TrimSpace(line)
//
//			if p.IsExecutable(trimmed) {
//				commands[lineNum] = trimmed
//			}
//		}
//
//		return commands
//	}
//
//	func (p *YAMLParser) IsExecutable(line string) bool {
//		// Skip comments and empty lines
//		if line == "" || strings.HasPrefix(line, "#") {
//			return false
//		}
//
//		// Track key-value pairs and list items
//		patterns := []string{
//			`^[a-zA-Z_][a-zA-Z0-9_]*\s*:`,  // YAML key
//			`^\s*-\s+`,                      // YAML list item
//		}
//
//		for _, pattern := range patterns {
//			if matched, _ := regexp.MatchString(pattern, line); matched {
//				return true
//			}
//		}
//
//		return false
//	}
//
//	registry := parsers.NewRegistry()
//	err := registry.Register(&YAMLParser{})
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	tracker := synthetic.NewScriptTrackerWithRegistry(registry)
//
//	err = tracker.ParseAndTrack(yamlContent, "config.yaml", "yaml", "config-test")
//	if err != nil {
//		log.Fatal(err)
//	}
//
// # Output Formats and Integration
//
// The package supports multiple output formats for maximum compatibility:
//
// ## Coverage Formats
//
//	// Binary pod format (preferred for covutil ecosystem)
//	pod, err := tracker.GeneratePod()
//
//	// Text profile format (compatible with go tool cover)
//	profile, err := tracker.GenerateProfile("text")
//
//	// Human-readable report
//	report := tracker.GetReport()
//
// ## Integration with Testing Frameworks
//
// ### Testify Integration
//
//	func TestWithSyntheticCoverage(t *testing.T) {
//		require := require.New(t)
//		assert := assert.New(t)
//
//		tracker := synthetic.NewScriptTracker(
//			synthetic.WithTestName(t.Name()),
//		)
//
//		script := `#!/bin/bash
//		echo "Testing with testify"
//		go test ./...`
//
//		require.NoError(tracker.ParseAndTrack(script, "test.sh", "bash", t.Name()))
//		tracker.TrackExecution("test.sh", t.Name(), 2)
//		tracker.TrackExecution("test.sh", t.Name(), 3)
//
//		report := tracker.GetReport()
//		assert.Contains(report, "100.0%")
//	}
//
// ### Ginkgo Integration
//
//	var _ = Describe("Deployment", func() {
//		var tracker *synthetic.ScriptTracker
//
//		BeforeEach(func() {
//			tracker = synthetic.NewScriptTracker(
//				synthetic.WithTestName("ginkgo-deployment"),
//				synthetic.WithLabels(map[string]string{
//					"suite": "deployment",
//				}),
//			)
//		})
//
//		It("should track deployment script coverage", func() {
//			deployScript := `#!/bin/bash
//			kubectl apply -f deployment.yaml
//			kubectl wait --for=condition=available deployment/myapp`
//
//			Expect(tracker.ParseAndTrack(deployScript, "deploy.sh", "bash", "ginkgo-deployment")).To(Succeed())
//			tracker.TrackExecution("deploy.sh", "ginkgo-deployment", 2)
//
//			report := tracker.GetReport()
//			Expect(report).To(ContainSubstring("deploy.sh"))
//		})
//	})
//
// ## Advanced Instrumentation Patterns
//
// ### Log-Based Execution Tracking
//
//	func TrackExecutionFromLogs(tracker *synthetic.ScriptTracker, logContent string, scriptFile, testName string) {
//		lines := strings.Split(logContent, "\n")
//		for _, line := range lines {
//			// Parse log entries to determine executed script lines
//			if matches := regexp.MustCompile(`Executing line (\d+)`).FindStringSubmatch(line); len(matches) > 1 {
//				lineNum, _ := strconv.Atoi(matches[1])
//				tracker.TrackExecution(scriptFile, testName, lineNum)
//			}
//		}
//	}
//
// ### Webhook-Based Tracking
//
//	func SetupWebhookTracker(tracker *synthetic.ScriptTracker) *http.ServeMux {
//		mux := http.NewServeMux()
//		mux.HandleFunc("/coverage", func(w http.ResponseWriter, r *http.Request) {
//			var event struct {
//				Script   string `json:"script"`
//				TestName string `json:"test_name"`
//				Line     int    `json:"line"`
//			}
//			json.NewDecoder(r.Body).Decode(&event)
//			tracker.TrackExecution(event.Script, event.TestName, event.Line)
//			w.WriteHeader(http.StatusOK)
//		})
//		return mux
//	}
//
// ### Distributed Execution Tracking
//
//	func TestDistributedCoverage(t *testing.T) {
//		// Central coverage aggregator
//		aggregator := synthetic.NewScriptTracker(
//			synthetic.WithTestName("distributed-test"),
//		)
//
//		// Worker functions that report coverage
//		workers := []func(){
//			func() {
//				// Worker 1: Database setup
//				setupScript := `#!/bin/bash
//				docker run -d postgres:13
//				sleep 5
//				psql -c "CREATE DATABASE testdb"`
//				aggregator.ParseAndTrack(setupScript, "db-setup.sh", "bash", "distributed-test")
//				aggregator.TrackExecution("db-setup.sh", "distributed-test", 2)
//				aggregator.TrackExecution("db-setup.sh", "distributed-test", 3)
//			},
//			func() {
//				// Worker 2: Application deployment
//				deployScript := `#!/bin/bash
//				docker build -t myapp .
//				docker run -d myapp`
//				aggregator.ParseAndTrack(deployScript, "app-deploy.sh", "bash", "distributed-test")
//				aggregator.TrackExecution("app-deploy.sh", "distributed-test", 2)
//			},
//		}
//
//		// Execute workers in parallel
//		var wg sync.WaitGroup
//		for _, worker := range workers {
//			wg.Add(1)
//			go func(w func()) {
//				defer wg.Done()
//				w()
//			}(worker)
//		}
//		wg.Wait()
//
//		// Generate comprehensive coverage report
//		report := aggregator.GetReport()
//		t.Logf("Distributed coverage: %s", report)
//	}
//
// # Meta Hash Stability
//
// Each synthetic artifact is emitted under the package path
// "synthetic/<testName>/<artifactName>", and the generated MetaFile.FileHash is
// computed over that testName, artifactName, the parsed command lines, and the
// counter mode (when non-default). Multi-seed or multi-run collectors that want
// synthetic pods to share metadata and merge cleanly should pass a constant
// testName across seeds rather than embedding per-seed identifiers in testName.
//
// When combining synthetic pods with Go coverage pods collected under -race
// (covutil.ModeAtomic), configure the tracker with
// synthetic.WithCounterMode(covutil.ModeAtomic) or tracker.SetCounterMode so
// the emitted pod mode and meta hash match the Go pods.
//
// # Best Practices
//
// ## Test Organization
//
//   - Use descriptive test names that reflect the coverage scenario
//   - Organize scripts by functionality (deployment, testing, monitoring)
//   - Use labels to categorize and filter coverage data
//   - Implement consistent naming conventions for artifacts
//
// ## Performance Considerations
//
//   - Parse scripts once and reuse trackers for multiple execution runs
//   - Use BasicTracker for simple scenarios without parsing overhead
//   - Batch execution tracking calls when possible
//   - Generate pods/profiles only when needed for reporting
//
// ## Coverage Quality
//
//   - Track both successful and failed execution paths
//   - Include error handling and cleanup scripts in coverage
//   - Test edge cases and failure scenarios
//   - Validate coverage reports against actual execution logs
//
// ## Integration Architecture
//
//   - Separate coverage collection from test execution logic
//   - Use dependency injection for tracker instances in test frameworks
//   - Implement coverage aggregation at the test suite level
//   - Export coverage data in multiple formats for different consumers
//
// The synthetic coverage data can be consumed by any tool that works with
// Go coverage data, including the go tool cover command and various coverage
// visualization tools.
package synthetic

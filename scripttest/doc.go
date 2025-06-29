// Package scripttest provides enhanced scripttest integration with built-in coverage support.
//
// This package extends the standard script testing framework with comprehensive coverage
// collection capabilities, allowing for coverage-aware integration testing.
//
// # Key Features
//
//   - Parallel execution control with coverage isolation
//   - Per-test coverage collection and aggregation
//   - Automatic coverage data management
//   - Integration with Go's scripttest framework
//   - Support for multiple collection strategies
//
// # Basic Usage
//
//	engine := scripttest.NewCoverageEngine(
//		scripttest.WithCoverageMode(scripttest.ModeHarness),
//		scripttest.WithIsolation(true),
//	)
//
//	result, err := engine.RunScript("test-script", scriptContent)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	coverage, err := engine.CollectCoverage()
//	if err != nil {
//		log.Fatal(err)
//	}
//
// # Integration Testing
//
// The package is designed for integration testing scenarios where you need to:
//   - Execute complex test scripts with coverage tracking
//   - Isolate coverage data between different test runs
//   - Aggregate coverage across multiple test scenarios
//   - Maintain compatibility with existing Go coverage toolchain
//
// # Coverage Collection Modes
//
//   - ModeHarness: Use test harness for coverage collection
//   - ModeOverlay: Use build overlays for instrumentation
//   - ModeBoth: Combine both harness and overlay approaches
//   - ModeAuto: Automatically select the best approach
//
// # Example Integration Test
//
//	func TestDeploymentWorkflow(t *testing.T) {
//		engine := scripttest.NewCoverageEngine()
//
//		deployScript := `# Deploy application
//	go build -o app .
//	./app &
//	APP_PID=$!
//
//	# Test endpoints
//	curl -f http://localhost:8080/health
//	curl -f http://localhost:8080/ready
//
//	# Cleanup
//	kill $APP_PID`
//
//		result, err := engine.RunScript("deployment", deployScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		// Collect and verify coverage
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//		assert.Greater(t, coverage.TotalCoverage(), 0.8)
//	}
package scripttest
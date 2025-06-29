// Package integration provides a comprehensive integration testing framework with
// multi-level coverage collection capabilities.
//
// This package enables sophisticated integration testing scenarios with comprehensive
// coverage tracking across different levels of the application stack.
//
// # Key Features
//
//   - Multiple coverage collection strategies (harness, overlay, hybrid)
//   - Binary instrumentation and execution tracking
//   - Coverage aggregation across test levels (unit, integration, e2e)
//   - Environment isolation and parallel execution support
//   - Integration with CI/CD pipelines
//
// # Collection Strategies
//
//   - Harness Mode: Uses test harnesses to instrument and collect coverage
//   - Overlay Mode: Uses build overlays to inject coverage instrumentation
//   - Both Mode: Combines harness and overlay for comprehensive coverage
//   - Auto Mode: Intelligently selects the best strategy based on context
//
// # Basic Usage
//
//	framework := integration.NewFramework(integration.ModeAuto)
//
//	test := integration.TestSpec{
//		Name:        "api-integration",
//		Type:        integration.TypeIntegration,
//		Binary:      "./api-server",
//		Args:        []string{"--config", "test.yaml"},
//		Environment: map[string]string{"ENV": "test"},
//		Timeout:     30 * time.Second,
//	}
//
//	result, err := framework.RunTest(test)
//	if err != nil {
//		log.Fatal(err)
//	}
//
//	coverage := framework.GetCoverage()
//
// # Multi-Level Testing
//
// The framework supports different types of tests with appropriate coverage collection:
//
//   - Unit Tests: Traditional Go unit tests with coverage
//   - Integration Tests: Service-level integration with instrumented binaries
//   - End-to-End Tests: Full system tests with comprehensive coverage tracking
//   - Performance Tests: Load testing with coverage profiling
//
// # Example Complex Integration Test
//
//	func TestMicroservicesWorkflow(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeBoth)
//
//		// Start database service
//		dbTest := integration.TestSpec{
//			Name:   "database",
//			Type:   integration.TypeService,
//			Binary: "./db-service",
//			Port:   5432,
//		}
//		dbResult, err := framework.StartService(dbTest)
//		require.NoError(t, err)
//		defer framework.StopService("database")
//
//		// Start API service
//		apiTest := integration.TestSpec{
//			Name:   "api",
//			Type:   integration.TypeService,
//			Binary: "./api-service",
//			Port:   8080,
//			Dependencies: []string{"database"},
//		}
//		apiResult, err := framework.StartService(apiTest)
//		require.NoError(t, err)
//		defer framework.StopService("api")
//
//		// Run end-to-end tests
//		e2eTest := integration.TestSpec{
//			Name: "e2e-workflow",
//			Type: integration.TypeE2E,
//			Script: `
//				curl -f http://localhost:8080/users
//				curl -f -X POST http://localhost:8080/users -d '{"name":"test"}'
//				curl -f http://localhost:8080/users/1
//			`,
//		}
//		e2eResult, err := framework.RunTest(e2eTest)
//		require.NoError(t, err)
//		require.True(t, e2eResult.Success)
//
//		// Aggregate coverage from all levels
//		coverage := framework.GetCoverage()
//		assert.Greater(t, coverage.TotalCoverage(), 0.8)
//	}
//
// # Environment Management
//
// The framework provides sophisticated environment management:
//   - Isolated test environments with cleanup
//   - Service dependency management
//   - Port allocation and management
//   - Environment variable injection
//   - Resource monitoring and limits
//
// # Coverage Aggregation
//
// Coverage data is automatically collected and aggregated:
//   - Per-service coverage tracking
//   - Cross-service coverage correlation
//   - Integration-specific coverage metrics
//   - Coverage delta analysis between test runs
package integration
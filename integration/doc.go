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
//
// # Advanced Integration Patterns
//
// ## Microservices Testing with Coverage
//
//	func TestMicroservicesArchitecture(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeBoth)
//
//		// Define service topology
//		services := []integration.TestSpec{
//			{
//				Name:         "user-service",
//				Type:         integration.TypeService,
//				Binary:       "./bin/user-service",
//				Port:         8080,
//				Environment:  map[string]string{"DB_HOST": "localhost:5432"},
//				HealthCheck:  "http://localhost:8080/health",
//				Dependencies: []string{"database"},
//			},
//			{
//				Name:        "order-service",
//				Type:        integration.TypeService,
//				Binary:      "./bin/order-service",
//				Port:        8081,
//				Environment: map[string]string{"USER_SERVICE": "http://localhost:8080"},
//				Dependencies: []string{"user-service"},
//			},
//			{
//				Name:    "api-gateway",
//				Type:    integration.TypeService,
//				Binary:  "./bin/api-gateway",
//				Port:    8000,
//				Environment: map[string]string{
//					"USER_SERVICE":  "http://localhost:8080",
//					"ORDER_SERVICE": "http://localhost:8081",
//				},
//				Dependencies: []string{"user-service", "order-service"},
//			},
//		}
//
//		// Start services with dependency resolution
//		for _, service := range services {
//			result, err := framework.StartService(service)
//			require.NoError(t, err)
//			require.True(t, result.Success)
//			defer framework.StopService(service.Name)
//		}
//
//		// Run comprehensive integration tests
//		e2eTests := []integration.TestSpec{
//			{
//				Name: "user-registration-flow",
//				Type: integration.TypeE2E,
//				Script: `
//					# Test user registration through API gateway
//					curl -X POST http://localhost:8000/api/users -d '{"name":"john","email":"john@example.com"}'
//					curl -X GET http://localhost:8000/api/users/1
//				`,
//			},
//			{
//				Name: "order-creation-flow",
//				Type: integration.TypeE2E,
//				Script: `
//					# Test order creation with user validation
//					curl -X POST http://localhost:8000/api/orders -d '{"user_id":1,"product":"laptop","amount":999.99}'
//					curl -X GET http://localhost:8000/api/orders/1
//				`,
//			},
//		}
//
//		for _, test := range e2eTests {
//			result, err := framework.RunTest(test)
//			require.NoError(t, err)
//			require.True(t, result.Success)
//		}
//
//		// Aggregate coverage across all services
//		coverage := framework.GetCoverage()
//		assert.Greater(t, coverage.TotalCoverage(), 0.8)
//
//		// Generate per-service coverage reports
//		serviceCoverage := framework.GetServiceCoverage()
//		for serviceName, cov := range serviceCoverage {
//			t.Logf("Service %s coverage: %.2f%%", serviceName, cov*100)
//		}
//	}
//
// ## Database Integration Testing
//
//	func TestDatabaseIntegration(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeHarness)
//
//		// Database setup with migrations
//		dbSpec := integration.TestSpec{
//			Name: "database",
//			Type: integration.TypeDatabase,
//			Script: `
//				# Start PostgreSQL container
//				docker run -d --name test-postgres -p 5432:5432 -e POSTGRES_PASSWORD=test postgres:13
//				sleep 10
//
//				# Run database migrations
//				migrate -path ./migrations -database "postgres://postgres:test@localhost/postgres?sslmode=disable" up
//
//				# Seed test data
//				psql "postgres://postgres:test@localhost/postgres?sslmode=disable" -f ./testdata/seed.sql
//			`,
//			Environment: map[string]string{
//				"POSTGRES_HOST": "localhost",
//				"POSTGRES_PORT": "5432",
//				"POSTGRES_USER": "postgres",
//				"POSTGRES_PASS": "test",
//			},
//		}
//
//		result, err := framework.RunTest(dbSpec)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//		defer func() {
//			// Cleanup
//			framework.RunTest(integration.TestSpec{
//				Name: "db-cleanup",
//				Type: integration.TypeCleanup,
//				Script: "docker stop test-postgres && docker rm test-postgres",
//			})
//		}()
//
//		// Application with database dependency
//		appSpec := integration.TestSpec{
//			Name:         "app-with-db",
//			Type:         integration.TypeService,
//			Binary:       "./bin/app",
//			Port:         8080,
//			Dependencies: []string{"database"},
//			Environment: map[string]string{
//				"DATABASE_URL": "postgres://postgres:test@localhost/postgres?sslmode=disable",
//			},
//		}
//
//		appResult, err := framework.StartService(appSpec)
//		require.NoError(t, err)
//		defer framework.StopService("app-with-db")
//
//		// Database interaction tests
//		dbTests := []integration.TestSpec{
//			{
//				Name: "crud-operations",
//				Type: integration.TypeIntegration,
//				Script: `
//					# Test CRUD operations
//					curl -X POST http://localhost:8080/users -d '{"name":"test"}'
//					curl -X GET http://localhost:8080/users/1
//					curl -X PUT http://localhost:8080/users/1 -d '{"name":"updated"}'
//					curl -X DELETE http://localhost:8080/users/1
//				`,
//			},
//			{
//				Name: "transaction-handling",
//				Type: integration.TypeIntegration,
//				Script: `
//					# Test transaction rollback
//					curl -X POST http://localhost:8080/users/batch -d '[{"name":"user1"},{"invalid":true}]'
//					curl -X GET http://localhost:8080/users | grep -v "user1"
//				`,
//			},
//		}
//
//		for _, test := range dbTests {
//			testResult, err := framework.RunTest(test)
//			require.NoError(t, err)
//			require.True(t, testResult.Success)
//		}
//
//		// Verify database coverage includes migration and CRUD operations
//		coverage := framework.GetCoverage()
//		assert.Contains(t, coverage.Details, "database")
//		assert.Contains(t, coverage.Details, "app-with-db")
//	}
//
// ## Container Orchestration Testing
//
//	func TestContainerOrchestration(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeBoth)
//
//		// Docker Compose based testing
//		composeSpec := integration.TestSpec{
//			Name: "docker-compose-stack",
//			Type: integration.TypeOrchestration,
//			Script: `
//				# Start the complete stack
//				docker-compose -f docker-compose.test.yml up -d
//
//				# Wait for services to be ready
//				docker-compose -f docker-compose.test.yml exec -T web curl -f http://localhost:8080/health
//				docker-compose -f docker-compose.test.yml exec -T api curl -f http://localhost:3000/health
//
//				# Check service connectivity
//				docker-compose -f docker-compose.test.yml exec -T web curl -f http://api:3000/status
//			`,
//			Environment: map[string]string{
//				"COMPOSE_PROJECT_NAME": "integration-test",
//			},
//			Timeout: 60 * time.Second,
//		}
//
//		result, err := framework.RunTest(composeSpec)
//		require.NoError(t, err)
//		defer func() {
//			framework.RunTest(integration.TestSpec{
//				Name: "compose-cleanup",
//				Type: integration.TypeCleanup,
//				Script: "docker-compose -f docker-compose.test.yml down -v",
//			})
//		}()
//
//		// Kubernetes testing
//		k8sSpec := integration.TestSpec{
//			Name: "kubernetes-deployment",
//			Type: integration.TypeOrchestration,
//			Script: `
//				# Apply Kubernetes manifests
//				kubectl apply -f k8s/namespace.yaml
//				kubectl apply -f k8s/configmap.yaml
//				kubectl apply -f k8s/deployment.yaml
//				kubectl apply -f k8s/service.yaml
//
//				# Wait for deployment
//				kubectl rollout status deployment/myapp -n test-namespace
//
//				# Test service endpoint
//				kubectl port-forward svc/myapp 8080:80 -n test-namespace &
//				sleep 5
//				curl -f http://localhost:8080/health
//			`,
//			Environment: map[string]string{
//				"KUBECONFIG": "./testdata/kubeconfig",
//			},
//		}
//
//		k8sResult, err := framework.RunTest(k8sSpec)
//		require.NoError(t, err)
//		defer func() {
//			framework.RunTest(integration.TestSpec{
//				Name: "k8s-cleanup",
//				Type: integration.TypeCleanup,
//				Script: "kubectl delete namespace test-namespace",
//			})
//		}()
//
//		// Aggregate coverage from container orchestration
//		coverage := framework.GetCoverage()
//		assert.Greater(t, coverage.OrchestrationCoverage(), 0.7)
//		assert.Contains(t, coverage.Details, "docker-compose-stack")
//		assert.Contains(t, coverage.Details, "kubernetes-deployment")
//	}
//
// ## Performance and Load Testing Integration
//
//	func TestPerformanceIntegration(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeAuto)
//
//		// Setup application under test
//		appSpec := integration.TestSpec{
//			Name:   "performance-app",
//			Type:   integration.TypeService,
//			Binary: "./bin/app",
//			Port:   8080,
//			Environment: map[string]string{
//				"GOMAXPROCS": "4",
//				"GOMEMLIMIT": "1GB",
//			},
//		}
//
//		appResult, err := framework.StartService(appSpec)
//		require.NoError(t, err)
//		defer framework.StopService("performance-app")
//
//		// Performance tests with coverage tracking
//		perfTests := []integration.TestSpec{
//			{
//				Name: "load-test-baseline",
//				Type: integration.TypePerformance,
//				Script: `
//					# Baseline load test
//					ab -n 1000 -c 10 http://localhost:8080/api/users
//					echo "Baseline test completed"
//				`,
//				Metrics: integration.PerformanceMetrics{
//					MaxResponseTime: 100 * time.Millisecond,
//					MinThroughput:   100, // requests per second
//				},
//			},
//			{
//				Name: "stress-test",
//				Type: integration.TypePerformance,
//				Script: `
//					# Stress test with gradual ramp-up
//					wrk -t4 -c10 -d30s --script stress.lua http://localhost:8080/
//					echo "Stress test completed"
//				`,
//				Metrics: integration.PerformanceMetrics{
//					MaxResponseTime: 500 * time.Millisecond,
//					MinThroughput:   50,
//				},
//			},
//			{
//				Name: "memory-pressure-test",
//				Type: integration.TypePerformance,
//				Script: `
//					# Memory pressure test
//					ab -n 10000 -c 50 http://localhost:8080/api/large-response
//					ps -o pid,rss,vsz,comm -p $(pgrep app)
//				`,
//			},
//		}
//
//		for _, test := range perfTests {
//			result, err := framework.RunTest(test)
//			require.NoError(t, err)
//			if !result.Success {
//				t.Logf("Performance test %s failed: %v", test.Name, result.Error)
//			}
//		}
//
//		// Generate performance coverage report
//		coverage := framework.GetCoverage()
//		perfCoverage := coverage.PerformanceCoverage()
//		t.Logf("Performance coverage: %.2f%%", perfCoverage*100)
//
//		// Verify performance metrics are within acceptable ranges
//		metrics := framework.GetPerformanceMetrics()
//		assert.NotEmpty(t, metrics)
//		for testName, metric := range metrics {
//			t.Logf("Test %s: avg response time: %v, throughput: %.2f req/s",
//				testName, metric.AvgResponseTime, metric.Throughput)
//		}
//	}
//
// ## Security Testing Integration
//
//	func TestSecurityIntegration(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeBoth)
//
//		// Application with security features
//		secureAppSpec := integration.TestSpec{
//			Name:   "secure-app",
//			Type:   integration.TypeService,
//			Binary: "./bin/secure-app",
//			Port:   8443,
//			Environment: map[string]string{
//				"TLS_CERT": "./testdata/cert.pem",
//				"TLS_KEY":  "./testdata/key.pem",
//				"JWT_SECRET": "test-secret",
//			},
//		}
//
//		appResult, err := framework.StartService(secureAppSpec)
//		require.NoError(t, err)
//		defer framework.StopService("secure-app")
//
//		// Security tests
//		securityTests := []integration.TestSpec{
//			{
//				Name: "authentication-test",
//				Type: integration.TypeSecurity,
//				Script: `
//					# Test authentication endpoints
//					curl -k https://localhost:8443/login -d '{"username":"admin","password":"password"}'
//					JWT=$(curl -k -s https://localhost:8443/login -d '{"username":"admin","password":"password"}' | jq -r .token)
//					curl -k -H "Authorization: Bearer $JWT" https://localhost:8443/protected
//				`,
//			},
//			{
//				Name: "authorization-test",
//				Type: integration.TypeSecurity,
//				Script: `
//					# Test role-based access control
//					USER_TOKEN=$(curl -k -s https://localhost:8443/login -d '{"username":"user","password":"password"}' | jq -r .token)
//					! curl -k -H "Authorization: Bearer $USER_TOKEN" https://localhost:8443/admin
//				`,
//			},
//			{
//				Name: "vulnerability-scan",
//				Type: integration.TypeSecurity,
//				Script: `
//					# Basic vulnerability scanning
//					nmap -sV -p 8443 localhost
//					testssl.sh https://localhost:8443
//				`,
//			},
//		}
//
//		for _, test := range securityTests {
//			result, err := framework.RunTest(test)
//			require.NoError(t, err)
//			if !result.Success {
//				t.Logf("Security test %s failed: %v", test.Name, result.Error)
//			}
//		}
//
//		// Security coverage analysis
//		coverage := framework.GetCoverage()
//		securityCoverage := coverage.SecurityCoverage()
//		assert.Greater(t, securityCoverage, 0.8)
//		t.Logf("Security coverage: %.2f%%", securityCoverage*100)
//	}
//
// ## Advanced Coverage Analysis
//
//	func TestCoverageAnalysis(t *testing.T) {
//		framework := integration.NewFramework(integration.ModeBoth)
//
//		// Run comprehensive test suite
//		testSuite := []integration.TestSpec{
//			// Unit test coverage
//			{
//				Name: "unit-tests",
//				Type: integration.TypeUnit,
//				Script: "go test -cover ./...",
//			},
//			// Integration test coverage
//			{
//				Name: "integration-tests",
//				Type: integration.TypeIntegration,
//				Script: "go test -tags=integration -cover ./tests/integration/...",
//			},
//			// End-to-end test coverage
//			{
//				Name: "e2e-tests",
//				Type: integration.TypeE2E,
//				Script: "./scripts/e2e-tests.sh",
//			},
//		}
//
//		var coverageResults []integration.CoverageResult
//		for _, test := range testSuite {
//			result, err := framework.RunTest(test)
//			require.NoError(t, err)
//			coverageResults = append(coverageResults, result.Coverage)
//		}
//
//		// Comprehensive coverage analysis
//		analysis := framework.AnalyzeCoverage(coverageResults)
//
//		// Coverage metrics
//		assert.Greater(t, analysis.OverallCoverage, 0.8)
//		assert.Greater(t, analysis.UnitTestCoverage, 0.9)
//		assert.Greater(t, analysis.IntegrationCoverage, 0.7)
//		assert.Greater(t, analysis.E2ECoverage, 0.6)
//
//		// Coverage gaps analysis
//		gaps := analysis.CoverageGaps
//		if len(gaps) > 0 {
//			t.Logf("Coverage gaps found in: %v", gaps)
//		}
//
//		// Generate comprehensive report
//		report := framework.GenerateCoverageReport(analysis)
//		err := os.WriteFile("integration-coverage-report.html", []byte(report), 0644)
//		require.NoError(t, err)
//
//		t.Logf("Coverage analysis complete: %.2f%% overall", analysis.OverallCoverage*100)
//	}
//
// # Framework Configuration
//
// ## Custom Collection Strategies
//
//	func TestCustomCollectionStrategy(t *testing.T) {
//		// Custom strategy combining harness and overlay
//		strategy := integration.CustomStrategy{
//			HarnessConfig: integration.HarnessConfig{
//				InstrumentBinaries: true,
//				CollectOnExit:      true,
//				CoverageDir:        "./coverage/harness",
//			},
//			OverlayConfig: integration.OverlayConfig{
//				SourceDirs:     []string{"./cmd", "./pkg"},
//				BuildTags:      []string{"integration"},
//				CoverageOutput: "./coverage/overlay",
//			},
//		}
//
//		framework := integration.NewFrameworkWithStrategy(strategy)
//
//		// Test with custom strategy
//		result, err := framework.RunTest(integration.TestSpec{
//			Name:   "custom-strategy-test",
//			Type:   integration.TypeIntegration,
//			Script: "go test -tags=integration ./...",
//		})
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		// Verify both collection methods were used
//		coverage := framework.GetCoverage()
//		assert.Contains(t, coverage.CollectionMethods, "harness")
//		assert.Contains(t, coverage.CollectionMethods, "overlay")
//	}
//
// ## Environment Isolation
//
//	func TestEnvironmentIsolation(t *testing.T) {
//		framework := integration.NewFramework(
//			integration.ModeAuto,
//			integration.WithIsolation(true),
//			integration.WithCleanup(true),
//		)
//
//		// Test with isolated environments
//		tests := []integration.TestSpec{
//			{
//				Name: "test-env-1",
//				Type: integration.TypeIsolated,
//				Environment: map[string]string{
//					"APP_ENV":  "test1",
//					"DB_NAME":  "test1_db",
//					"LOG_LEVEL": "debug",
//				},
//				Script: "./test-app --config=test1.yaml",
//			},
//			{
//				Name: "test-env-2", 
//				Type: integration.TypeIsolated,
//				Environment: map[string]string{
//					"APP_ENV":  "test2",
//					"DB_NAME":  "test2_db",
//					"LOG_LEVEL": "info",
//				},
//				Script: "./test-app --config=test2.yaml",
//			},
//		}
//
//		// Run tests in parallel with isolation
//		var wg sync.WaitGroup
//		results := make(chan integration.TestResult, len(tests))
//
//		for _, test := range tests {
//			wg.Add(1)
//			go func(spec integration.TestSpec) {
//				defer wg.Done()
//				result, err := framework.RunTest(spec)
//				require.NoError(t, err)
//				results <- result
//			}(test)
//		}
//
//		wg.Wait()
//		close(results)
//
//		// Verify isolated execution
//		for result := range results {
//			assert.True(t, result.Success)
//			assert.True(t, result.Isolated)
//		}
//
//		// Coverage should be aggregated despite isolation
//		coverage := framework.GetCoverage()
//		assert.Greater(t, coverage.TotalCoverage(), 0.5)
//	}
package integration
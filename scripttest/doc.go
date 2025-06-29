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
//
// # Real-World Integration Examples
//
// ## CI/CD Pipeline Testing
//
//	func TestCIPipeline(t *testing.T) {
//		engine := scripttest.NewCoverageEngine(
//			scripttest.WithCoverageMode(scripttest.ModeBoth),
//			scripttest.WithLabels(map[string]string{
//				"pipeline": "ci-cd",
//				"stage":    "integration",
//			}),
//		)
//
//		pipelineScript := `# Complete CI/CD pipeline test
//	# Environment setup
//	env GO111MODULE=on
//	env GOPROXY=direct
//
//	# Code quality checks
//	go fmt ./...
//	go vet ./...
//	golangci-lint run
//
//	# Unit tests with coverage
//	go test -cover -race ./...
//	stdout 'coverage:'
//
//	# Build application
//	go build -o myapp .
//	exists myapp
//
//	# Security scanning
//	gosec ./...
//	! stderr 'HIGH'
//
//	# Integration tests
//	go test -tags=integration ./tests/...
//	stdout 'PASS'
//
//	# Build Docker image
//	exec docker build -t myapp:test .
//	stdout 'Successfully built'
//
//	# Container security scan
//	exec trivy image myapp:test
//	! stderr 'CRITICAL'
//
//	# Deploy to staging
//	exec kubectl apply -f k8s/staging/ --dry-run=client
//	stdout 'configured'
//
//	# Performance baseline
//	exec ab -n 100 -c 10 http://staging.example.com/health
//	stdout 'Requests per second'
//
//	# Cleanup
//	rm myapp
//	exec docker rmi myapp:test`
//
//		result, err := engine.RunScript("ci-pipeline", pipelineScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		// Comprehensive coverage analysis
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//
//		// Verify different test phases are covered
//		assert.Greater(t, coverage.QualityCoverage(), 0.9)   // Code quality checks
//		assert.Greater(t, coverage.SecurityCoverage(), 0.8)  // Security scans
//		assert.Greater(t, coverage.IntegrationCoverage(), 0.7) // Integration tests
//	}
//
// ## Database Migration Testing
//
//	func TestDatabaseMigrations(t *testing.T) {
//		engine := scripttest.NewCoverageEngine(
//			scripttest.WithCoverageMode(scripttest.ModeHarness),
//			scripttest.WithIsolation(true),
//		)
//
//		migrationScript := `# Database migration and validation
//	# Start test database
//	exec docker run -d --name test-db -p 5432:5432 -e POSTGRES_PASSWORD=test postgres:13
//	
//	# Wait for database to be ready
//	exec sleep 10
//	exec pg_isready -h localhost -p 5432
//
//	# Run migrations up
//	exec migrate -path ./migrations -database "postgres://postgres:test@localhost:5432/postgres?sslmode=disable" up
//	stdout 'Applying'
//
//	# Verify table structure
//	exec psql "postgres://postgres:test@localhost:5432/postgres?sslmode=disable" -c "\dt"
//	stdout 'users'
//	stdout 'orders'
//	stdout 'products'
//
//	# Test migration rollback
//	exec migrate -path ./migrations -database "postgres://postgres:test@localhost:5432/postgres?sslmode=disable" down 1
//	stdout 'Reverting'
//
//	# Test data consistency
//	exec psql "postgres://postgres:test@localhost:5432/postgres?sslmode=disable" -f ./testdata/verify.sql
//	stdout 'Data integrity check passed'
//
//	# Performance test on large dataset
//	exec psql "postgres://postgres:test@localhost:5432/postgres?sslmode=disable" -f ./testdata/performance.sql
//	stdout 'Performance test completed'
//
//	# Cleanup
//	exec docker stop test-db
//	exec docker rm test-db`
//
//		result, err := engine.RunScript("db-migrations", migrationScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//		assert.Greater(t, coverage.DatabaseCoverage(), 0.8)
//	}
//
// ## Microservices Integration Testing
//
//	func TestMicroservicesIntegration(t *testing.T) {
//		engine := scripttest.NewCoverageEngine(
//			scripttest.WithCoverageMode(scripttest.ModeBoth),
//			scripttest.WithTimeout(5*time.Minute),
//		)
//
//		microservicesScript := `# Microservices integration test
//	# Start service dependencies with Docker Compose
//	exec docker-compose -f docker-compose.test.yml up -d redis postgres
//	
//	# Wait for dependencies
//	exec sleep 15
//	exec redis-cli -h localhost ping
//	stdout 'PONG'
//	exec pg_isready -h localhost -p 5432
//
//	# Start user service
//	env DATABASE_URL=postgres://test:test@localhost:5432/testdb
//	env REDIS_URL=redis://localhost:6379
//	go build -o user-service ./cmd/user-service
//	exec ./user-service &
//	exec sleep 5
//
//	# Test user service health
//	exec curl -f http://localhost:8080/health
//	stdout 'healthy'
//
//	# Start order service
//	env USER_SERVICE_URL=http://localhost:8080
//	go build -o order-service ./cmd/order-service
//	exec ./order-service &
//	exec sleep 5
//
//	# Test service integration
//	exec curl -X POST http://localhost:8081/orders -d '{"user_id":1,"product":"laptop"}'
//	stdout 'order_id'
//
//	# Test cross-service communication
//	exec curl http://localhost:8080/users/1/orders
//	stdout 'laptop'
//
//	# Test API gateway
//	env USER_SERVICE=http://localhost:8080
//	env ORDER_SERVICE=http://localhost:8081
//	go build -o api-gateway ./cmd/api-gateway
//	exec ./api-gateway &
//	exec sleep 5
//
//	# End-to-end workflow test
//	exec curl -X POST http://localhost:8000/api/users -d '{"name":"John","email":"john@example.com"}'
//	exec curl -X POST http://localhost:8000/api/orders -d '{"user_id":1,"product":"smartphone"}'
//	exec curl http://localhost:8000/api/orders/1
//	stdout 'smartphone'
//
//	# Load testing
//	exec ab -n 500 -c 25 http://localhost:8000/api/health
//	stdout 'Requests per second'
//
//	# Service discovery test
//	exec curl http://localhost:8000/api/services
//	stdout 'user-service'
//	stdout 'order-service'
//
//	# Cleanup
//	exec docker-compose -f docker-compose.test.yml down
//	rm user-service order-service api-gateway`
//
//		result, err := engine.RunScript("microservices", microservicesScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//		
//		// Verify microservices coverage
//		serviceCoverage := coverage.ServiceCoverage()
//		assert.Greater(t, serviceCoverage["user-service"], 0.8)
//		assert.Greater(t, serviceCoverage["order-service"], 0.8)
//		assert.Greater(t, serviceCoverage["api-gateway"], 0.7)
//	}
//
// ## Infrastructure as Code Testing
//
//	func TestInfrastructureAsCode(t *testing.T) {
//		engine := scripttest.NewCoverageEngine(
//			scripttest.WithCoverageMode(scripttest.ModeOverlay),
//		)
//
//		infrastructureScript := `# Infrastructure as Code testing
//	# Terraform validation
//	exec terraform init
//	stdout 'Terraform has been successfully initialized'
//
//	exec terraform validate
//	stdout 'Success'
//
//	exec terraform plan -out=tfplan
//	stdout 'Plan:'
//
//	# Ansible playbook validation
//	exec ansible-playbook --syntax-check site.yml
//	stdout 'playbook: site.yml'
//
//	exec ansible-lint site.yml
//	! stderr 'ERROR'
//
//	# Kubernetes manifest validation
//	exec kubectl apply --dry-run=client -f k8s/
//	stdout 'configured'
//
//	exec kubeval k8s/*.yaml
//	stdout 'PASS'
//
//	# Helm chart testing
//	exec helm template myapp ./charts/myapp
//	stdout 'apiVersion'
//
//	exec helm lint ./charts/myapp
//	stdout '1 chart(s) linted, 0 chart(s) failed'
//
//	# Docker Compose validation
//	exec docker-compose -f docker-compose.yml config
//	stdout 'services:'
//
//	# Security policy testing
//	exec conftest verify --policy opa-policies/ k8s/
//	stdout 'PASS'
//
//	# Infrastructure provisioning (dry run)
//	exec terraform apply -auto-approve tfplan
//	stdout 'Apply complete'
//
//	# Infrastructure testing
//	exec inspec exec tests/infrastructure/ -t ssh://user@test-server
//	stdout 'Test Summary'
//
//	# Cleanup
//	exec terraform destroy -auto-approve
//	rm tfplan`
//
//		result, err := engine.RunScript("infrastructure", infrastructureScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//		assert.Greater(t, coverage.InfrastructureCoverage(), 0.8)
//	}
//
// ## Performance and Chaos Testing
//
//	func TestPerformanceAndChaos(t *testing.T) {
//		engine := scripttest.NewCoverageEngine(
//			scripttest.WithCoverageMode(scripttest.ModeAuto),
//			scripttest.WithLabels(map[string]string{
//				"test_type": "performance",
//				"category":  "chaos",
//			}),
//		)
//
//		chaosScript := `# Performance and chaos engineering test
//	# Start application cluster
//	exec docker-compose -f docker-compose.cluster.yml up -d
//	exec sleep 30
//
//	# Baseline performance test
//	exec wrk -t4 -c50 -d60s --latency http://localhost:8080/api/products
//	stdout 'Requests/sec'
//	stdout 'Latency'
//
//	# Memory pressure test
//	exec stress-ng --vm 2 --vm-bytes 1G --timeout 60s &
//	exec wrk -t2 -c20 -d30s http://localhost:8080/api/search
//	stdout 'Requests/sec'
//
//	# Network latency simulation
//	exec tc qdisc add dev eth0 root netem delay 100ms 20ms
//	exec curl -w "@curl-format.txt" http://localhost:8080/health
//	stdout 'time_total'
//	exec tc qdisc del dev eth0 root netem
//
//	# Container failure simulation
//	exec docker stop cluster_app_2
//	exec sleep 10
//	exec curl -f http://localhost:8080/health
//	stdout 'healthy'
//	exec docker start cluster_app_2
//
//	# Database connection failure
//	exec docker pause cluster_postgres_1
//	exec sleep 5
//	! exec curl -f http://localhost:8080/api/users
//	exec docker unpause cluster_postgres_1
//	exec sleep 10
//	exec curl -f http://localhost:8080/api/users
//
//	# CPU throttling test
//	exec docker update --cpus=".5" cluster_app_1
//	exec ab -n 1000 -c 50 http://localhost:8080/api/compute
//	stdout 'Requests per second'
//	exec docker update --cpus="2" cluster_app_1
//
//	# Disk I/O stress test
//	exec stress-ng --io 4 --timeout 60s &
//	exec curl -X POST http://localhost:8080/api/upload -F "file=@large-file.dat"
//	stdout 'upload_id'
//
//	# Recovery validation
//	exec curl http://localhost:8080/metrics
//	stdout 'http_requests_total'
//	stdout 'system_load'
//
//	# Cleanup
//	exec docker-compose -f docker-compose.cluster.yml down
//	rm large-file.dat`
//
//		result, err := engine.RunScript("chaos", chaosScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//		
//		// Verify chaos engineering coverage
//		chaosCoverage := coverage.ChaosCoverage()
//		assert.Greater(t, chaosCoverage.FailureRecovery, 0.8)
//		assert.Greater(t, chaosCoverage.PerformanceDegradation, 0.7)
//		assert.Greater(t, chaosCoverage.NetworkPartition, 0.6)
//	}
//
// # Advanced Coverage Features
//
// ## Coverage Aggregation Across Test Suites
//
//	func TestCoverageAggregation(t *testing.T) {
//		aggregator := scripttest.NewCoverageAggregator()
//
//		// Run multiple test suites
//		testSuites := []struct {
//			name   string
//			script string
//		}{
//			{"unit-tests", "go test -cover ./..."},
//			{"integration-tests", "go test -tags=integration -cover ./tests/..."},
//			{"e2e-tests", "./scripts/e2e.sh"},
//		}
//
//		for _, suite := range testSuites {
//			engine := scripttest.NewCoverageEngine(
//				scripttest.WithTestSuite(suite.name),
//			)
//
//			result, err := engine.RunScript(suite.name, suite.script)
//			require.NoError(t, err)
//
//			coverage, err := engine.CollectCoverage()
//			require.NoError(t, err)
//
//			aggregator.Add(suite.name, coverage)
//		}
//
//		// Generate comprehensive report
//		report := aggregator.GenerateReport()
//		assert.Greater(t, report.OverallCoverage, 0.8)
//		assert.Contains(t, report.SuiteCoverage, "unit-tests")
//		assert.Contains(t, report.SuiteCoverage, "integration-tests")
//		assert.Contains(t, report.SuiteCoverage, "e2e-tests")
//
//		// Export to covutil format
//		coverageSet, err := aggregator.ToCoverageSet()
//		require.NoError(t, err)
//		
//		err = covutil.WriteCoverageSetToDirectory("./coverage-output", coverageSet)
//		require.NoError(t, err)
//	}
//
// ## Custom Coverage Collectors
//
//	func TestCustomCoverageCollector(t *testing.T) {
//		// Custom collector for log-based coverage
//		logCollector := scripttest.NewLogCoverageCollector(
//			scripttest.WithLogPattern(`Executed: (.+):(\d+)`),
//			scripttest.WithArtifactMapping(map[string]string{
//				"deploy.sh":   "bash",
//				"config.yaml": "yaml",
//			}),
//		)
//
//		engine := scripttest.NewCoverageEngine(
//			scripttest.WithCustomCollector(logCollector),
//		)
//
//		deployScript := `# Deployment with logging
//	echo "Executed: deploy.sh:1"
//	kubectl apply -f manifests/
//	echo "Executed: deploy.sh:3"
//	./scripts/wait-for-rollout.sh
//	echo "Executed: deploy.sh:5"`
//
//		result, err := engine.RunScript("logged-deploy", deployScript)
//		require.NoError(t, err)
//		require.True(t, result.Success)
//
//		// Verify log-based coverage collection
//		coverage, err := engine.CollectCoverage()
//		require.NoError(t, err)
//		
//		logCoverage := coverage.LogBasedCoverage()
//		assert.Contains(t, logCoverage.ExecutedLines, "deploy.sh:1")
//		assert.Contains(t, logCoverage.ExecutedLines, "deploy.sh:3")
//		assert.Contains(t, logCoverage.ExecutedLines, "deploy.sh:5")
//	}
//
// ## Parallel Test Execution with Coverage
//
//	func TestParallelExecution(t *testing.T) {
//		manager := scripttest.NewParallelManager(
//			scripttest.WithMaxConcurrency(4),
//			scripttest.WithCoverageAggregation(true),
//		)
//
//		// Define parallel test scenarios
//		scenarios := []scripttest.TestScenario{
//			{
//				Name: "api-tests",
//				Script: `go test -tags=api ./tests/api/...`,
//				Labels: map[string]string{"type": "api"},
//			},
//			{
//				Name: "database-tests", 
//				Script: `go test -tags=database ./tests/db/...`,
//				Labels: map[string]string{"type": "database"},
//			},
//			{
//				Name: "integration-tests",
//				Script: `go test -tags=integration ./tests/integration/...`,
//				Labels: map[string]string{"type": "integration"},
//			},
//			{
//				Name: "performance-tests",
//				Script: `go test -tags=performance ./tests/perf/...`,
//				Labels: map[string]string{"type": "performance"},
//			},
//		}
//
//		// Execute scenarios in parallel
//		results, err := manager.RunScenarios(scenarios)
//		require.NoError(t, err)
//
//		// Verify all scenarios passed
//		for _, result := range results {
//			assert.True(t, result.Success, "Scenario %s failed", result.Name)
//		}
//
//		// Aggregate coverage from parallel execution
//		coverage := manager.AggregateCoverage()
//		assert.Greater(t, coverage.TotalCoverage(), 0.8)
//		
//		// Verify coverage by test type
//		typeCoverage := coverage.CoverageByLabel("type")
//		assert.Greater(t, typeCoverage["api"], 0.9)
//		assert.Greater(t, typeCoverage["database"], 0.8)
//		assert.Greater(t, typeCoverage["integration"], 0.7)
//		assert.Greater(t, typeCoverage["performance"], 0.6)
//	}
package scripttest
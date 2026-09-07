# covutil

[![Go Reference](https://pkg.go.dev/badge/github.com/tmc/covutil.svg)](https://pkg.go.dev/github.com/tmc/covutil)
[![Go Report Card](https://goreportcard.com/badge/github.com/tmc/covutil)](https://goreportcard.com/report/github.com/tmc/covutil)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)

Advanced coverage utilities for Go projects, featuring comprehensive tools for analyzing, tracking, and reporting code coverage across multiple languages and artifact types.

## Overview

`covutil` extends Go's coverage capabilities with advanced analysis tools and synthetic coverage tracking for non-Go artifacts. It enables comprehensive testing coverage measurement across your entire project ecosystem.

**Key capabilities:**
- Advanced Go coverage analysis and visualization
- Coverage tracking for scripts, templates, and configuration files
- Multi-language coverage integration
- Interactive web-based coverage exploration
- Coverage forest management across test runs

## Installation

```bash
go get github.com/tmc/covutil
```

### Command Line Tools

```bash
# Core analysis tools
go install github.com/tmc/covutil/cmd/covtree@latest
go install github.com/tmc/covutil/cmd/covforest@latest
go install github.com/tmc/covutil/cmd/covtree-web@latest

# Additional tools
go install github.com/tmc/covutil/cmd/covanalyze@latest
go install github.com/tmc/covutil/cmd/covcompare@latest
go install github.com/tmc/covutil/cmd/covdiff@latest
```

## Runtime snapshots and test overlays

For a program built with `go build -cover -covermode=atomic`, use
`WriteMetaFileContent`, `WriteCounterFileContent`, and `ClearCoverageCounters`
to capture coverage and reset counters between measurement intervals. These
functions use the running Go toolchain's `runtime/coverage` implementation.
Errors from unavailable instrumentation or unsupported modes are returned.
Counters are process-wide; serialize intervals when attributing a workload.

Ordinary `go test -cover` may not initialize metadata early enough for these
APIs. [covoverlay](cmd/covoverlay/README.md) generates a toolchain-specific overlay
for runtime snapshots inside tests and collection of separate child-process pods.
It retains Go's exit hooks and does not modify the Go installation. Child pods
remain separate from the percentage printed by `go test`.

Covutil retains Go's vendored binary-format code for reading, merging, formatting,
and writing arbitrary profiles, including synthetic coverage. Use
`WriteProfileToDirectory` to write a complete metadata/counter pair; do not sum
repeated cumulative snapshots as if they represented independent executions.

Profile counter keys distinguish repeated function names with an `Instance`
number. Use `pkg.FunctionKeys()` to obtain keys in metadata order, including
multiple `init` functions. Keys are relative to that metadata; preserve function
order when transforming a package. Profile operations reject incompatible
metadata or invalid counter lengths. Missing counter entries represent zero
executions, and additions saturate at the maximum `uint32` value.

Function-level profiles retain one counter per function when loaded, written,
merged, intersected, or subtracted. Block reports and coverage trees require
block-level profiles; function counters cannot establish which branches ran.

## Quick Start

### 1. Install covutil

```bash
# Install the latest version
go install github.com/tmc/covutil/cmd/covtree@latest
go install github.com/tmc/covutil/cmd/covforest@latest  
go install github.com/tmc/covutil/cmd/covtree-web@latest

# Or install all tools at once
go install github.com/tmc/covutil/cmd/...@latest
```

### 2. Basic Go Coverage Analysis

```bash
# Generate Go coverage data
go test -coverprofile=coverage.out ./...

# Interactive coverage exploration
covtree coverage.out

# Web-based coverage viewer (opens browser automatically)
covtree-web coverage.out

# Generate HTML report
go tool cover -html=coverage.out -o coverage.html
```

### 3. Advanced Coverage Management

```bash
# Initialize coverage forest for multiple test runs
covforest init

# Add coverage from different test phases
covforest add --name="unit-tests" coverage-unit.out
covforest add --name="integration-tests" coverage-integration.out  
covforest add --name="e2e-tests" coverage-e2e.out

# View comprehensive summary
covforest summary

# Generate combined report
covforest export --format=html --output=complete-coverage.html
```

### 4. Getting Started with Synthetic Coverage

Create a simple program to track script coverage:

```go
// main.go
package main

import (
    "fmt"
    "log"
    
    "github.com/tmc/covutil/synthetic"
)

func main() {
    // Create tracker for deployment scripts
    tracker := synthetic.NewScriptTracker(
        synthetic.WithTestName("deployment-test"),
        synthetic.WithLabels(map[string]string{
            "environment": "staging",
            "team":        "platform",
        }),
    )
    
    // Example deployment script
    deployScript := `#!/bin/bash
set -euo pipefail

echo "Starting deployment..."
kubectl apply -f k8s/namespace.yaml
kubectl apply -f k8s/configmap.yaml  
kubectl apply -f k8s/deployment.yaml
kubectl rollout status deployment/myapp

echo "Running smoke tests..."
curl -f http://myapp/health
echo "Deployment successful!"`
    
    // Parse and set up tracking
    err := tracker.ParseAndTrack(deployScript, "deploy.sh", "bash", "deployment-test")
    if err != nil {
        log.Fatal(err)
    }
    
    // Simulate execution tracking (in real usage, this comes from logs or instrumentation)
    tracker.TrackExecution("deploy.sh", "deployment-test", 3)  // echo "Starting..."
    tracker.TrackExecution("deploy.sh", "deployment-test", 4)  // kubectl namespace
    tracker.TrackExecution("deploy.sh", "deployment-test", 5)  // kubectl configmap
    tracker.TrackExecution("deploy.sh", "deployment-test", 6)  // kubectl deployment
    tracker.TrackExecution("deploy.sh", "deployment-test", 7)  // kubectl rollout
    tracker.TrackExecution("deploy.sh", "deployment-test", 9)  // echo "Running..."
    tracker.TrackExecution("deploy.sh", "deployment-test", 10) // curl health check
    tracker.TrackExecution("deploy.sh", "deployment-test", 11) // echo "Deployment..."
    
    // Generate and display coverage report
    report := tracker.GetReport()
    fmt.Println("=== Deployment Script Coverage ===")
    fmt.Println(report)
    
    // Generate coverage pod for integration with other tools
    pod, err := tracker.GeneratePod()
    if err != nil {
        log.Fatal(err)
    }
    
    fmt.Printf("\nGenerated pod with ID: %s\n", pod.ID)
    fmt.Printf("Coverage labels: %v\n", pod.Labels)
}
```

Run the example:

```bash
go mod init coverage-example
go get github.com/tmc/covutil
go run main.go
```

Expected output:
```
=== Deployment Script Coverage ===

=== Synthetic Coverage Report ===

Artifact: deploy.sh (Test: deployment-test)  
  Commands: 8 total, 8 executed (100.0%)

Overall: 8/8 commands executed (100.0%)

Generated pod with ID: a1b2c3d4...
Coverage labels: map[environment:staging team:platform test_name:deployment-test]
```

### 5. Integration Testing Example

Create a comprehensive integration test with coverage:

```go
// integration_test.go
package main

import (
    "os"
    "testing"
    
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
    "github.com/tmc/covutil"
    "github.com/tmc/covutil/integration"
    "github.com/tmc/covutil/synthetic"
)

func TestCompleteDeploymentWorkflow(t *testing.T) {
    // Set up integration test framework
    framework := integration.NewFramework(integration.ModeBoth)
    
    // Create synthetic coverage tracker
    tracker := synthetic.NewScriptTracker(
        synthetic.WithTestName("integration-deployment"),
        synthetic.WithLabels(map[string]string{
            "test_type": "integration",
            "component": "deployment",
        }),
    )
    
    // Database setup script
    dbScript := `#!/bin/bash
docker run -d --name test-postgres -p 5432:5432 -e POSTGRES_PASSWORD=test postgres:13
sleep 10
psql "postgres://postgres:test@localhost:5432/postgres" -c "CREATE DATABASE myapp;"`
    
    err := tracker.ParseAndTrack(dbScript, "setup-db.sh", "bash", "integration-deployment")
    require.NoError(t, err)
    
    // Application configuration template
    configTemplate := `apiVersion: v1
kind: ConfigMap
metadata:
  name: {{.AppName}}-config
  namespace: {{.Namespace | default "default"}}
data:
  config.yaml: |
    database:
      host: {{.Database.Host}}
      port: {{.Database.Port}}
      name: {{.Database.Name}}
    {{if .Debug}}
    log_level: debug
    {{else}}
    log_level: info
    {{end}}`
    
    err = tracker.ParseAndTrack(configTemplate, "app-config.tmpl", "gotemplate", "integration-deployment")
    require.NoError(t, err)
    
    // Application deployment script
    deployScript := `#!/bin/bash
echo "Building application..."
go build -o myapp .

echo "Creating Docker image..."
docker build -t myapp:test .

echo "Deploying to Kubernetes..."
kubectl apply -f k8s/

echo "Waiting for deployment..."
kubectl rollout status deployment/myapp

echo "Running health checks..."
kubectl port-forward svc/myapp 8080:80 &
sleep 5
curl -f http://localhost:8080/health`
    
    err = tracker.ParseAndTrack(deployScript, "deploy-app.sh", "bash", "integration-deployment")
    require.NoError(t, err)
    
    // Simulate test execution and track coverage
    // Database setup
    tracker.TrackExecution("setup-db.sh", "integration-deployment", 2) // docker run
    tracker.TrackExecution("setup-db.sh", "integration-deployment", 3) // sleep
    tracker.TrackExecution("setup-db.sh", "integration-deployment", 4) // psql
    
    // Configuration rendering
    tracker.TrackExecution("app-config.tmpl", "integration-deployment", 4)  // .AppName
    tracker.TrackExecution("app-config.tmpl", "integration-deployment", 8)  // .Database.Host
    tracker.TrackExecution("app-config.tmpl", "integration-deployment", 9)  // .Database.Port
    tracker.TrackExecution("app-config.tmpl", "integration-deployment", 10) // .Database.Name
    tracker.TrackExecution("app-config.tmpl", "integration-deployment", 12) // if .Debug (false)
    tracker.TrackExecution("app-config.tmpl", "integration-deployment", 14) // log_level: info
    
    // Application deployment  
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 2)  // echo "Building..."
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 3)  // go build
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 5)  // echo "Creating..."
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 6)  // docker build
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 8)  // echo "Deploying..."
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 9)  // kubectl apply
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 11) // echo "Waiting..."
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 12) // kubectl rollout
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 14) // echo "Running..."
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 15) // kubectl port-forward
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 16) // sleep
    tracker.TrackExecution("deploy-app.sh", "integration-deployment", 17) // curl health
    
    // Generate synthetic coverage pod
    syntheticPod, err := tracker.GeneratePod()
    require.NoError(t, err)
    
    // Load Go coverage data (if GOCOVERDIR is set)
    var goCoverage *covutil.CoverageSet
    if coverDir := os.Getenv("GOCOVERDIR"); coverDir != "" {
        goCoverage, err = covutil.LoadCoverageSet(os.DirFS(coverDir))
        require.NoError(t, err)
    } else {
        goCoverage = &covutil.CoverageSet{}
    }
    
    // Combine Go and synthetic coverage
    combinedSet := &covutil.CoverageSet{
        Pods: append(goCoverage.Pods, syntheticPod),
    }
    
    // Generate comprehensive coverage report
    report := tracker.GetReport()
    t.Logf("Integration test coverage:\n%s", report)
    
    // Verify coverage meets requirements
    assert.Contains(t, report, "setup-db.sh")
    assert.Contains(t, report, "app-config.tmpl")
    assert.Contains(t, report, "deploy-app.sh")
    
    // Export combined coverage
    err = covutil.WriteCoverageSetToDirectory("./coverage-output", combinedSet)
    require.NoError(t, err)
    
    t.Log("Integration test completed successfully")
    t.Logf("Combined coverage data exported to ./coverage-output")
    t.Logf("Synthetic pod ID: %s", syntheticPod.ID)
}
```

Run the integration test:

```bash
go mod tidy
go test -v ./...
```

## Features

### Coverage Analysis Tools

| Tool | Description |
|------|-------------|
| `covtree` | Interactive coverage tree visualization |
| `covforest` | Manage coverage data across multiple test runs |
| `covtree-web` | Web-based coverage explorer |
| `covanalyze` | Advanced coverage analysis and metrics |
| `covcompare` | Compare coverage between runs |
| `covdiff` | Show coverage differences and deltas |

### Multi-language CLI analysis

The CLI tools operate on Go coverage profile syntax even when the files describe
synthetic language surfaces. This makes the output easy for humans and agents to
inspect without parsing language-specific coverage formats.

```bash
# Headless package summary for Go plus synthetic surfaces.
covanalyze -go -analyze -profile cmd/testdata/multilang/current.cov -format json

# Compare two multi-language profiles.
covcompare \
  -legacy cmd/testdata/multilang/base.cov \
  -scripttest cmd/testdata/multilang/current.cov \
  -diff-dir /tmp/covutil-multilang-diff

# Show package/file coverage lost between profiles.
covdiff cmd/testdata/multilang/base.cov cmd/testdata/multilang/current.cov
```

Expected package surfaces include:

- `github.com/tmc/covutil/sample/go`
- `synthetic/javascript`
- `synthetic/typescript`
- `synthetic/python`
- `synthetic/bash`
- `synthetic/scripttest`
- `synthetic/scripttest/smoke.txtar/embed` for source files embedded inside
  a `.txtar` script, such as `embed/deploy.sh` or `embed/generate.py`

The JSON output includes source ranges for each covered artifact block:
`file`, `start_line`, `start_col`, `end_line`, and `end_col`. Non-scripttest
synthetic languages are reported as first-class artifact types with ranges;
scripttest can still orchestrate them separately. Embedded files inside a
scripttest archive are reported as their own source-range artifacts, not just
as the surrounding command lines.

### Synthetic Coverage

Track coverage for non-Go artifacts with built-in parsers:

| Language | Extensions | Features |
|----------|------------|----------|
| **Bash** | `.bash`, `bash` | Functions, arrays, here docs, test constructs |
| **Shell** | `.sh`, `shell` | POSIX shell compatibility |
| **Python** | `.py`, `python` | Classes, decorators, imports, context managers |
| **Go Templates** | `.tmpl`, `gotemplate` | Directives, functions, pipelines |
| **Scripttest** | `.txt`, `.txtar` | Complete scripttest command set (300+ patterns) |
| **JavaScript/CSS** | `.js`, `.css`, etc. | Runtime coverage via Chrome DevTools Protocol |

## Usage

### Coverage Forest Management

```bash
# Initialize coverage forest
covforest init

# Add coverage from different test runs
covforest add --name="unit-tests" coverage-unit.out
covforest add --name="integration-tests" coverage-integration.out

# View summary across all runs
covforest summary

# List all stored coverage data
covforest list
```

### Integration Testing with Coverage

```go
func TestDeploymentWorkflow(t *testing.T) {
    tracker := synthetic.NewScriptTracker(
        synthetic.WithTestName("deployment"),
        synthetic.WithLabels(map[string]string{
            "environment": "staging",
            "version":     "v1.2.3",
        }),
    )
    
    // Parse deployment artifacts
    err := tracker.ParseAndTrack(deployScript, "deploy.sh", "bash", "deployment")
    require.NoError(t, err)
    
    err = tracker.ParseAndTrack(configTemplate, "app.tmpl", "gotemplate", "deployment")
    require.NoError(t, err)
    
    // Execute deployment
    output := runDeployment()
    
    // Track execution based on logs
    executedLines := parseExecutionLogs(output)
    for _, line := range executedLines {
        tracker.TrackExecution("deploy.sh", "deployment", line)
    }
    
    // Generate coverage pod
    deploymentPod, err := tracker.GeneratePod()
    require.NoError(t, err)
    
    // Combine with Go coverage
    goCoverage, err := covutil.LoadCoverageSetFromDirectory(os.Getenv("GOCOVERDIR"))
    require.NoError(t, err)
    
    combinedCoverage := &covutil.CoverageSet{
        Pods: append(goCoverage.Pods, deploymentPod),
    }
    
    // Assert coverage thresholds
    coverage := calculateOverallCoverage(combinedCoverage)
    assert.Greater(t, coverage, 0.8, "Overall coverage should be >80%")
}
```

### Custom Parser Development

Extend coverage tracking to new file types:

```go
import "github.com/tmc/covutil/synthetic/parsers"

type DockerfileParser struct{}

func (p *DockerfileParser) Name() string {
    return "dockerfile"
}

func (p *DockerfileParser) Extensions() []string {
    return []string{".dockerfile", "Dockerfile"}
}

func (p *DockerfileParser) Description() string {
    return "Docker build files"
}

func (p *DockerfileParser) ParseScript(content string) map[int]string {
    // Implementation for parsing Dockerfile instructions
    // Return map of line numbers to executable instructions
}

func (p *DockerfileParser) IsExecutable(line string) bool {
    // Determine if line is executable (FROM, RUN, COPY, etc.)
}

registry := parsers.NewRegistry()
err := registry.Register(&DockerfileParser{})
```

## API Reference

### Core Types

```go
// Load coverage data
coverageSet, err := covutil.LoadCoverageSetFromDirectory("coverage-dir")

// Basic tracking
tracker := synthetic.NewBasicTracker(
    synthetic.WithLabels(map[string]string{"test": "my-test"}),
)
tracker.Track("artifact", "location", true)

// Script tracking with auto-parsing
scriptTracker := synthetic.NewScriptTracker()
err := scriptTracker.ParseAndTrack(content, "file.sh", "bash", "test-name")
scriptTracker.TrackExecution("file.sh", "test-name", lineNumber)

// Generate outputs
pod, err := tracker.GeneratePod()           // Binary pod format
profile, err := tracker.GenerateProfile("text") // Text profile format
report := tracker.GetReport()               // Human-readable report
```

### Supported Output Formats

- **Binary Pod**: Compatible with Go coverage tools and covutil ecosystem
- **Text Profile**: Compatible with `go tool cover` and standard Go toolchain
- **JSON**: Machine-readable format for custom tooling (planned)
- **HTML**: Rich interactive coverage reports

## Architecture

```
covutil/
├── cmd/                    # Command-line tools
│   ├── covtree/           # Interactive coverage explorer
│   ├── covforest/         # Coverage forest management
│   └── covtree-web/       # Web-based coverage viewer
├── synthetic/             # Synthetic coverage engine
│   └── parsers/           # Modular parser architecture
│       ├── bash/          # Bash script parser
│       ├── python/        # Python script parser
│       ├── scripttest/    # Scripttest format parser
│       └── defaults/      # Auto-registration
├── internal/              # Core coverage infrastructure
│   └── coverage/          # Adapted from Go's internal package
└── exp/                   # Experimental tools and features
```

## Documentation

- **[Synthetic Coverage Guide](./synthetic/README.md)** - Comprehensive guide for script coverage
- **[API Documentation](https://pkg.go.dev/github.com/tmc/covutil)** - Full Go package documentation
- **[Examples](./synthetic/examples_test.go)** - Working examples and integration patterns

## Requirements

- Go 1.21 or later
- For web interface: Modern browser with JavaScript enabled

## Contributing

We welcome contributions! Please see our guidelines:

1. **Bug Reports**: Use GitHub issues with detailed reproduction steps
2. **Feature Requests**: Describe use case and proposed API
3. **Pull Requests**: Include tests and update documentation
4. **Parser Development**: Follow the `parsers.Parser` interface

For synthetic coverage parsers:
- Implement comprehensive command/syntax recognition  
- Include real-world test cases
- Handle edge cases and error conditions
- Update documentation with usage examples

### Development Setup

```bash
git clone https://github.com/tmc/covutil.git
cd covutil
go mod download
go test ./...
```

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.

The `internal/coverage` package is adapted from the Go standard library and retains its original BSD-style license.

## Credits

- Core coverage infrastructure adapted from [golang/go](https://github.com/golang/go/tree/master/src/internal/coverage)
- Scripttest integration inspired by Go's testing infrastructure
- Web interface built with modern web standards

---

For questions, issues, or contributions, please visit the [GitHub repository](https://github.com/tmc/covutil).

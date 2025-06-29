# Migration Guide

This guide helps you migrate from experimental tools and internal APIs to the stable, promoted APIs in covutil.

## Table of Contents

- [Overview](#overview)
- [Tool Migration](#tool-migration)
- [API Migration](#api-migration)
- [Breaking Changes](#breaking-changes)
- [Migration Examples](#migration-examples)
- [Troubleshooting](#troubleshooting)

## Overview

The covutil project has evolved from experimental tools (`exp/cmd/*`) to stable, production-ready APIs. This migration guide covers:

1. **Tool Migration**: Moving from experimental command-line tools to promoted versions
2. **API Migration**: Updating code from internal/experimental APIs to public APIs  
3. **Testing Pattern Migration**: Adopting new testing patterns and frameworks
4. **Configuration Changes**: Updating configuration and usage patterns

## Tool Migration

### From Experimental Tools to Core Tools

The experimental tools in `exp/cmd/` have been refined and promoted to `cmd/`. Here's the migration path:

#### Command Mapping

| Experimental Tool | New Tool | Status | Migration Required |
|------------------|----------|--------|-------------------|
| `exp/cmd/covanalyze` | `cmd/covanalyze` | **Promoted** | Minor changes |
| `exp/cmd/covcompare` | `cmd/covcompare` | **Promoted** | Minor changes |
| `exp/cmd/covdiff` | `cmd/covdiff` | **Promoted** | Minor changes |
| `exp/cmd/covdup` | Deprecated | **Removed** | Use `covanalyze --duplicates` |
| `exp/cmd/covered` | `covtree --annotate` | **Integrated** | Use new flags |
| `exp/cmd/covshow` | `covtree --function` | **Integrated** | Use new flags |
| `exp/cmd/covzero` | `covanalyze --zero-coverage` | **Integrated** | Use new flags |
| `exp/cmd/uncover` | `covanalyze --uncovered` | **Integrated** | Use new flags |

#### Installation Updates

**Before (Experimental):**
```bash
go install github.com/tmc/covutil/exp/cmd/covanalyze@latest
go install github.com/tmc/covutil/exp/cmd/covcompare@latest
```

**After (Promoted):**
```bash
go install github.com/tmc/covutil/cmd/covanalyze@latest
go install github.com/tmc/covutil/cmd/covcompare@latest
go install github.com/tmc/covutil/cmd/covtree@latest
```

### Command-Line Interface Changes

#### covanalyze Migration

**Before:**
```bash
# Experimental usage
exp-covanalyze -compare -legacy legacy.out -scripttest scripttest.out
exp-covanalyze -pattern crypto -verbose
```

**After:**
```bash
# New unified interface
covanalyze --compare --profiles legacy.out,scripttest.out
covanalyze --pattern crypto --verbose
covanalyze --duplicates  # Replaces covdup
covanalyze --zero-coverage  # Replaces covzero
covanalyze --uncovered  # Replaces uncover
```

#### covcompare Migration

**Before:**
```bash
exp-covcompare -legacy legacy.out -scripttest scripttest.out -output report.json
```

**After:**
```bash
covcompare --baseline legacy.out --target scripttest.out --format json > report.json
```

#### Integrated Tool Replacements

**covdup → covanalyze:**
```bash
# Before
exp-covdup -delta-dir coverage/delta -verbose

# After  
covanalyze --duplicates --delta-dir coverage/delta --verbose
```

**covered → covtree:**
```bash
# Before
exp-covered -func MyFunction -color

# After
covtree --annotate --function MyFunction --color
```

**covshow → covtree:**
```bash
# Before
exp-covshow -func=MyFunction coverage.out

# After
covtree --function MyFunction coverage.out
```

## API Migration

### Package Structure Changes

The package structure has been reorganized for better modularity and public API stability:

#### Import Path Changes

**Before:**
```go
import (
    // Experimental internal APIs
    "github.com/tmc/covutil/internal/coverage"
    "github.com/tmc/covutil/exp/synthetic"
)
```

**After:**
```go
import (
    // Public stable APIs
    "github.com/tmc/covutil"
    "github.com/tmc/covutil/synthetic"
    "github.com/tmc/covutil/scripttest"
    "github.com/tmc/covutil/integration"
)
```

### Core API Migration

#### Loading Coverage Data

**Before (Internal API):**
```go
// Using internal types
import "github.com/tmc/covutil/internal/coverage/pods"

pods := pods.CollectPodsFromFiles(files, false)
// Manual processing required...
```

**After (Public API):**
```go
// Clean public API
import "github.com/tmc/covutil"

set, err := covutil.LoadCoverageSet(os.DirFS("coverage-dir"))
if err != nil {
    log.Fatal(err)
}

// Rich filtering and operations available
filtered, err := set.FilterByPath("github.com/myorg/myproject")
merged, err := set.Merge()
```

#### Profile Operations

**Before:**
```go
// Manual profile merging
var profiles []*internal.Profile
// Complex merging logic...
```

**After:**
```go
// Built-in profile operations
merged, err := covutil.MergeProfiles(profiles...)
intersection, err := covutil.IntersectProfiles(profiles...)
difference, err := covutil.SubtractProfile(profileA, profileB)
```

### Synthetic Coverage Migration

#### Basic Usage Migration

**Before (Experimental):**
```go
// Basic experimental synthetic coverage
tracker := experimental.NewTracker()
tracker.Track("file.sh", "line5", true)
```

**After:**
```go
// Enhanced synthetic coverage with parsers
tracker := synthetic.NewScriptTracker(
    synthetic.WithTestName("integration-test"),
    synthetic.WithLabels(map[string]string{
        "environment": "staging",
        "version":     "v1.2.3",
    }),
)

err := tracker.ParseAndTrack(scriptContent, "deploy.sh", "bash", "deployment")
tracker.TrackExecution("deploy.sh", "deployment", 5)
```

#### Parser Registration Migration

**Before:**
```go
// Manual parser registration
tracker.RegisterCustomParser("yaml", &YAMLParser{})
```

**After:**
```go
// Global parser registration system
import "github.com/tmc/covutil/synthetic/parsers"

func init() {
    parsers.Register(&YAMLParser{})
}

// Automatic detection and usage
tracker := synthetic.NewScriptTracker()
err := tracker.ParseAndTrack(yamlContent, "config.yaml", "yaml", "test-name")
```

### Testing Framework Migration

#### From Basic Script Testing

**Before:**
```go
// Manual script execution and coverage
cmd := exec.Command("./test-script.sh")
output, err := cmd.Output()
// Manual coverage tracking...
```

**After:**
```go
// Integrated testing framework
func TestDeploymentWorkflow(t *testing.T) {
    engine := scripttest.NewCoverageEngine(
        scripttest.WithCoverageMode(scripttest.ModeHarness),
        scripttest.WithIsolation(true),
    )

    result, err := engine.RunScript("deployment", deployScript)
    require.NoError(t, err)
    require.True(t, result.Success)

    coverage, err := engine.CollectCoverage()
    require.NoError(t, err)
    assert.Greater(t, coverage.TotalCoverage(), 0.8)
}
```

#### Integration Testing Migration

**Before:**
```go
// Manual service orchestration
db := startDatabase()
api := startAPI()
defer cleanup()
// Manual testing...
```

**After:**
```go
// Framework-managed integration testing
func TestMicroservicesWorkflow(t *testing.T) {
    framework := integration.NewFramework(integration.ModeBoth)

    // Framework manages service lifecycle
    dbTest := integration.TestSpec{
        Name:   "database",
        Type:   integration.TypeService,
        Binary: "./db-service",
        Port:   5432,
    }
    _, err := framework.StartService(dbTest)
    require.NoError(t, err)
    defer framework.StopService("database")

    // Automatic coverage aggregation
    coverage := framework.GetCoverage()
    assert.Greater(t, coverage.TotalCoverage(), 0.8)
}
```

## Breaking Changes

### API Breaking Changes

#### 1. Package Reorganization

- **Removed**: `exp/` experimental packages
- **Moved**: Internal APIs to public packages
- **Renamed**: Some function signatures for consistency

#### 2. Configuration Changes

**Before:**
```go
type Config struct {
    LegacyMode bool
    Scripttest bool
}
```

**After:**
```go  
type Options struct {
    Mode        CoverageMode
    Granularity CounterGranularity
    Labels      map[string]string
}
```

#### 3. Output Format Changes

**Text Profile Format:**
- **Before**: Custom format with limited metadata
- **After**: Standard Go coverage format with rich metadata

**JSON Format:**
- **Before**: Flat structure
- **After**: Hierarchical structure with pods, profiles, and metadata

### Command-Line Breaking Changes

#### Flag Standardization

**Old Flags:**
```bash
-legacy, -scripttest  # Removed
-delta-dir           # Now --delta-dir
-verbose             # Now --verbose (long form standardized)
```

**New Flags:**
```bash
--profiles          # Replaces -legacy/-scripttest  
--delta-dir        # Standardized long form
--verbose          # Consistent across all tools
--format           # New: json, text, html
--filter           # New: package filtering
```

#### Output Changes

**Before:**
```bash
# Mixed output formats
covanalyze -compare  # Custom text format
```

**After:**
```bash
# Consistent structured output
covanalyze --compare --format json  # Structured JSON
covanalyze --compare --format text  # Formatted text
```

## Migration Examples

### Complete Migration Example

This example shows migrating a complete integration test setup:

**Before (Experimental):**
```go
package main

import (
    "github.com/tmc/covutil/exp/synthetic"
    "github.com/tmc/covutil/internal/coverage"
)

func TestDeployment() {
    // Manual experimental setup
    tracker := synthetic.NewBasicTracker()
    
    // Manual script parsing
    lines := parseScript(deployScript)
    for lineNum, line := range lines {
        if isExecutable(line) {
            tracker.Track("deploy.sh", fmt.Sprintf("%d", lineNum), false)
        }
    }
    
    // Manual execution tracking
    runDeployment()
    tracker.Track("deploy.sh", "5", true)
    tracker.Track("deploy.sh", "10", true)
    
    // Manual report generation
    report := tracker.GenerateReport()
    fmt.Println(report)
}
```

**After (Stable API):**
```go
package main

import (
    "testing"
    "github.com/tmc/covutil/synthetic"
    "github.com/tmc/covutil/integration"
    "github.com/stretchr/testify/require"
)

func TestDeploymentWorkflow(t *testing.T) {
    // Modern integration framework
    framework := integration.NewFramework(integration.ModeBoth)
    
    // Comprehensive synthetic coverage
    tracker := synthetic.NewScriptTracker(
        synthetic.WithTestName("deployment"),
        synthetic.WithLabels(map[string]string{
            "environment": "staging",
            "version":     "v1.2.3",
        }),
    )
    
    // Automatic parsing with built-in parsers
    err := tracker.ParseAndTrack(deployScript, "deploy.sh", "bash", "deployment")
    require.NoError(t, err)
    
    err = tracker.ParseAndTrack(configTemplate, "app.yaml", "yaml", "deployment")
    require.NoError(t, err)
    
    // Framework-managed execution
    result, err := framework.RunTest(integration.TestSpec{
        Name:   "deployment",
        Type:   integration.TypeE2E,
        Script: deployScript,
    })
    require.NoError(t, err)
    require.True(t, result.Success)
    
    // Automatic execution tracking from logs
    executedLines := framework.ParseExecutionLogs(result.Output)
    for _, line := range executedLines {
        tracker.TrackExecution("deploy.sh", "deployment", line)
    }
    
    // Rich coverage aggregation
    deploymentPod, err := tracker.GeneratePod()
    require.NoError(t, err)
    
    // Integration with Go coverage
    goCoverage, err := covutil.LoadCoverageSet(os.DirFS(os.Getenv("GOCOVERDIR")))
    require.NoError(t, err)
    
    combinedSet := &covutil.CoverageSet{
        Pods: append(goCoverage.Pods, deploymentPod),
    }
    
    // Comprehensive reporting
    coverage := framework.GetCoverage()
    assert.Greater(t, coverage.TotalCoverage(), 0.8)
    
    // Export multiple formats
    htmlReport, err := covutil.GenerateHTMLReport(combinedSet)
    require.NoError(t, err)
    
    err = os.WriteFile("coverage-report.html", htmlReport, 0644)
    require.NoError(t, err)
}
```

### Parser Migration Example

**Before (Manual):**
```go
type CustomParser struct{}

func (p *CustomParser) Parse(content string) map[int]string {
    // Manual parsing logic
}

// Manual registration
tracker.RegisterParser("custom", &CustomParser{})
```

**After (Plugin System):**
```go
import "github.com/tmc/covutil/synthetic/parsers"

type YAMLParser struct{}

func (p *YAMLParser) Name() string { return "yaml" }
func (p *YAMLParser) Extensions() []string { return []string{".yaml", ".yml"} }
func (p *YAMLParser) Description() string { return "YAML configuration files" }

func (p *YAMLParser) ParseScript(content string) map[int]string {
    // Implementation
}

func (p *YAMLParser) IsExecutable(line string) bool {
    // Implementation  
}

// Global registration
func init() {
    parsers.Register(&YAMLParser{})
}

// Automatic usage
tracker := synthetic.NewScriptTracker()
err := tracker.ParseAndTrack(yamlContent, "config.yaml", "yaml", "test-name")
```

## Troubleshooting

### Common Migration Issues

#### 1. Import Path Errors

**Error:**
```
cannot find package "github.com/tmc/covutil/exp/synthetic"
```

**Solution:**
```go
// Change from:
import "github.com/tmc/covutil/exp/synthetic"

// To:
import "github.com/tmc/covutil/synthetic"
```

#### 2. Missing Command Errors

**Error:**
```bash
exp-covdup: command not found
```

**Solution:**
```bash
# Replace with:
covanalyze --duplicates
```

#### 3. Configuration Format Changes

**Error:**
```go
// Old config no longer works
config := Config{LegacyMode: true}
```

**Solution:**
```go
// Use new options system
tracker := synthetic.NewScriptTracker(
    synthetic.WithTestName("my-test"),
    synthetic.WithLabels(map[string]string{"mode": "legacy"}),
)
```

#### 4. Output Format Changes

**Problem:** JSON output format has changed

**Solution:**
```go
// Before: flat structure
{"coverage": 0.85, "files": [...]}

// After: hierarchical structure  
{
  "pods": [...],
  "summary": {"total_coverage": 0.85},
  "metadata": {...}
}
```

### Migration Checklist

Use this checklist to ensure complete migration:

#### Code Migration
- [ ] Update all import paths from `exp/` to stable packages
- [ ] Replace experimental APIs with public APIs
- [ ] Update configuration structures and options
- [ ] Migrate custom parsers to new plugin system
- [ ] Update test frameworks to use new patterns

#### Command-Line Migration  
- [ ] Update installation commands for new tool locations
- [ ] Update script flags to new standardized format
- [ ] Update output parsing for new formats
- [ ] Test all command-line workflows

#### CI/CD Migration
- [ ] Update build scripts with new tool paths
- [ ] Update coverage collection workflows
- [ ] Update report generation processes
- [ ] Verify integration with existing toolchains

#### Documentation Migration
- [ ] Update documentation with new APIs
- [ ] Update examples with current patterns
- [ ] Update troubleshooting guides
- [ ] Update integration guides

### Getting Help

If you encounter issues during migration:

1. **Check Examples**: Review the comprehensive examples in `/synthetic/examples_test.go`
2. **API Documentation**: Consult the [API documentation](https://pkg.go.dev/github.com/tmc/covutil)
3. **GitHub Issues**: Search existing issues or create new ones
4. **Migration Script**: Use the provided migration helper script (if available)

### Migration Timeline

**Recommended Migration Timeline:**

1. **Week 1**: Update imports and basic API usage
2. **Week 2**: Migrate command-line tools and scripts  
3. **Week 3**: Update testing frameworks and CI/CD
4. **Week 4**: Comprehensive testing and validation

**Support Timeline:**

- **Experimental APIs**: Deprecated, will be removed in next major version
- **Migration Support**: Available through GitHub issues and documentation
- **Backwards Compatibility**: Limited compatibility maintained for 6 months

This migration guide provides a comprehensive path from experimental to stable APIs. Take advantage of the enhanced features, better performance, and improved reliability of the promoted tools and APIs.
# Contributing to covutil

Thank you for your interest in contributing to covutil! This document provides comprehensive guidelines for contributing to the project, from bug reports to new features and parser development.

## Table of Contents

- [Quick Start](#quick-start)
- [Development Setup](#development-setup)
- [Architecture Overview](#architecture-overview)
- [Contributing Code](#contributing-code)
- [Parser Development](#parser-development)
- [Testing Guidelines](#testing-guidelines)
- [Documentation](#documentation)
- [Code Review Process](#code-review-process)
- [Release Process](#release-process)

## Quick Start

1. **Fork and Clone**
   ```bash
   git clone https://github.com/your-username/covutil.git
   cd covutil
   ```

2. **Set up Development Environment**
   ```bash
   go mod download
   go install ./cmd/...
   ```

3. **Run Tests**
   ```bash
   go test ./...
   go test -race ./...
   ```

4. **Make Changes and Test**
   ```bash
   # Make your changes
   go test -cover ./...
   go vet ./...
   ```

5. **Submit Pull Request**
   - Create a feature branch
   - Add tests for new functionality
   - Update documentation
   - Submit PR with clear description

## Development Setup

### Prerequisites

- **Go 1.21+**: The project uses modern Go features
- **Git**: For version control
- **Make**: For build automation (optional)

### Required Tools

Install development tools:

```bash
# Code quality tools
go install honnef.co/go/tools/cmd/staticcheck@latest
go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Testing tools  
go install gotest.tools/gotestsum@latest

# Documentation tools
go install golang.org/x/tools/cmd/godoc@latest
```

### Optional Tools

For enhanced development experience:

```bash
# Debugging
go install github.com/go-delve/delve/cmd/dlv@latest

# Profiling
go install github.com/google/pprof@latest

# Docker (for integration tests)
# Install Docker Desktop or Docker Engine

# Container testing tools
docker pull postgres:13
docker pull redis:7
```

### IDE Setup

**VS Code Configuration** (`.vscode/settings.json`):
```json
{
    "go.lintTool": "golangci-lint",
    "go.lintFlags": ["--fast"],
    "go.vetOnSave": "package",
    "go.formatTool": "goimports",
    "go.useLanguageServer": true,
    "go.testFlags": ["-v", "-race"],
    "go.testTimeout": "60s"
}
```

**GoLand/IntelliJ Configuration**:
- Enable Go modules support
- Configure code style to use gofmt
- Set up run configurations for tests

## Architecture Overview

### High-Level Architecture

```
covutil/
├── cmd/                    # Command-line tools
│   ├── covtree/           # Interactive coverage explorer
│   ├── covforest/         # Coverage forest management
│   ├── covtree-web/       # Web-based coverage viewer
│   ├── covanalyze/        # Advanced coverage analysis
│   ├── covcompare/        # Coverage comparison
│   └── covdiff/           # Coverage delta analysis
├── synthetic/             # Synthetic coverage engine
│   └── parsers/           # Modular parser architecture
│       ├── bash/          # Bash script parser
│       ├── python/        # Python script parser
│       ├── gotemplate/    # Go template parser
│       ├── scripttest/    # Scripttest format parser
│       └── defaults/      # Auto-registration system
├── integration/           # Integration testing framework
├── scripttest/            # Enhanced scripttest with coverage
├── internal/              # Internal packages
│   └── coverage/          # Core coverage infrastructure
└── exp/                   # Experimental features (deprecated)
```

### Core Components

#### 1. Coverage Infrastructure (`/internal/coverage/`)

Adapted from Go's internal coverage package with enhancements:

- **Binary Format Compatibility**: Maintains compatibility with Go's coverage format
- **Serialization**: Handles binary pod format and text profile generation
- **Memory Management**: Optimized for large coverage datasets
- **Thread Safety**: Safe for concurrent access

#### 2. Synthetic Coverage System (`/synthetic/`)

Extends coverage tracking to non-Go artifacts:

- **Modular Architecture**: Plugin-based parser system
- **Multi-Language Support**: Built-in parsers for bash, python, templates, etc.
- **Execution Tracking**: Maps execution paths to coverage data
- **Report Generation**: Multiple output formats (text, binary, HTML)

#### 3. Parser System (`/synthetic/parsers/`)

Pluggable architecture for different file types:

- **Interface-Based Design**: `Parser` interface for consistency
- **Auto-Registration**: Automatic parser discovery and registration
- **Extension Points**: Easy to add new language support
- **Validation**: Built-in syntax validation and error reporting

#### 4. Integration Framework (`/integration/`)

Comprehensive testing framework:

- **Service Orchestration**: Manage complex service dependencies
- **Coverage Collection**: Multiple collection strategies (harness, overlay, hybrid)
- **Environment Management**: Isolated test environments
- **Performance Testing**: Built-in performance metrics collection

### Design Patterns

#### 1. Parser Registration Pattern

```go
// All parsers implement the Parser interface
type Parser interface {
    Name() string
    Extensions() []string
    Description() string
    ParseScript(content string) map[int]string
    IsExecutable(line string) bool
}

// Auto-registration via init() functions
func init() {
    parsers.Register(&BashParser{})
}
```

#### 2. Tracker Architecture

```go
// Basic tracking capability
type BasicTracker struct {
    executions map[string]map[string]bool
    labels     map[string]string
}

// Extended with parser integration
type ScriptTracker struct {
    BasicTracker
    parsers map[string]Parser
}

// Specialized for specific use cases
type JavaScriptTracker struct {
    BasicTracker
    chromeDevTools *chromedp.Context
}
```

#### 3. Coverage Data Flow

```
Parse Artifacts → Track Execution → Generate Pods → Export Profiles
      ↓                ↓                ↓              ↓
   Validate        Map Lines        Add Metadata    Multiple Formats
   Syntax         to Functions       & Labels        (text, binary, JSON)
```

## Contributing Code

### Code Style

Follow Go's standard style guidelines:

```bash
# Format code
go fmt ./...

# Check for common issues
go vet ./...

# Run linters
golangci-lint run
```

**Specific Guidelines:**

1. **Naming Conventions**
   - Use descriptive names: `ParseScriptContent` not `parse`
   - Follow Go naming conventions: `XMLParser` not `XmlParser`
   - Use consistent terminology across the codebase

2. **Error Handling**
   ```go
   // Good: Provide context
   if err != nil {
       return fmt.Errorf("parsing %s line %d: %w", filename, lineNum, err)
   }

   // Bad: Generic error
   if err != nil {
       return err
   }
   ```

3. **Documentation**
   ```go
   // Good: Explains purpose and usage
   // ParseScript parses script content and returns a map of line numbers
   // to executable commands. Lines that are comments, empty, or non-executable
   // are not included in the result.
   func ParseScript(content string) map[int]string

   // Bad: States the obvious
   // ParseScript parses script
   func ParseScript(content string) map[int]string
   ```

### Commit Messages

Use conventional commit format:

```
type(scope): description

[optional body]

[optional footer]
```

**Types:**
- `feat`: New feature
- `fix`: Bug fix
- `docs`: Documentation changes
- `style`: Code style changes
- `refactor`: Code refactoring
- `test`: Adding tests
- `chore`: Maintenance tasks

**Examples:**
```
feat(parsers): add YAML parser with key-value tracking

Add support for parsing YAML configuration files with coverage
tracking for key-value pairs and list items.

Closes #123

fix(synthetic): handle empty script content gracefully

Previously would panic on empty input, now returns empty map.

test(integration): add microservices orchestration tests

Comprehensive tests for multi-service integration scenarios
with dependency management and coverage aggregation.
```

### Pull Request Guidelines

1. **Before Submitting**
   - Ensure all tests pass
   - Add tests for new functionality
   - Update documentation
   - Run code quality checks

2. **PR Description Template**
   ```markdown
   ## Description
   Brief description of changes

   ## Type of Change
   - [ ] Bug fix
   - [ ] New feature
   - [ ] Breaking change
   - [ ] Documentation update

   ## Testing
   - [ ] Unit tests added/updated
   - [ ] Integration tests added/updated
   - [ ] Manual testing performed

   ## Checklist
   - [ ] Code follows style guidelines
   - [ ] Self-review completed
   - [ ] Documentation updated
   - [ ] Tests pass locally
   ```

3. **Review Process**
   - All PRs require at least one review
   - Address all review comments
   - Maintain clean commit history
   - Squash commits if requested

## Parser Development

### Creating a New Parser

1. **Define Parser Structure**
   ```go
   package myparser

   import "github.com/tmc/covutil/synthetic/parsers"

   type MyParser struct{}

   func (p *MyParser) Name() string {
       return "mylang"
   }

   func (p *MyParser) Extensions() []string {
       return []string{".mylang", ".my", "mylang"}
   }

   func (p *MyParser) Description() string {
       return "My custom language files"
   }
   ```

2. **Implement Parsing Logic**
   ```go
   func (p *MyParser) ParseScript(content string) map[int]string {
       lines := strings.Split(content, "\n")
       commands := make(map[int]string)

       for i, line := range lines {
           lineNum := i + 1
           trimmed := strings.TrimSpace(line)

           if p.IsExecutable(trimmed) {
               commands[lineNum] = trimmed
           }
       }

       return commands
   }

   func (p *MyParser) IsExecutable(line string) bool {
       // Skip comments and empty lines
       if line == "" || strings.HasPrefix(line, "#") {
           return false
       }

       // Add language-specific logic
       return true
   }
   ```

3. **Add Registration**
   ```go
   func init() {
       parsers.Register(&MyParser{})
   }
   ```

4. **Write Tests**
   ```go
   func TestMyParser(t *testing.T) {
       parser := &MyParser{}
       
       script := `# Comment
   command1
   command2
   # Another comment
   command3`

       commands := parser.ParseScript(script)
       
       assert.Equal(t, 3, len(commands))
       assert.Equal(t, "command1", commands[2])
       assert.Equal(t, "command2", commands[3])
       assert.Equal(t, "command3", commands[5])
   }
   ```

### Parser Testing Guidelines

1. **Comprehensive Test Cases**
   ```go
   func TestParserEdgeCases(t *testing.T) {
       tests := []struct {
           name     string
           input    string
           expected map[int]string
       }{
           {
               name:     "empty script",
               input:    "",
               expected: make(map[int]string),
           },
           {
               name:     "only comments",
               input:    "# comment1\n# comment2",
               expected: make(map[int]string),
           },
           {
               name:     "mixed content",
               input:    "command1\n# comment\ncommand2",
               expected: map[int]string{1: "command1", 3: "command2"},
           },
       }

       parser := &MyParser{}
       for _, tt := range tests {
           t.Run(tt.name, func(t *testing.T) {
               result := parser.ParseScript(tt.input)
               assert.Equal(t, tt.expected, result)
           })
       }
   }
   ```

2. **Real-World Examples**
   ```go
   func TestRealWorldScripts(t *testing.T) {
       // Test with actual script files
       scriptContent, err := os.ReadFile("testdata/real_script.mylang")
       require.NoError(t, err)

       parser := &MyParser{}
       commands := parser.ParseScript(string(scriptContent))
       
       // Verify realistic expectations
       assert.Greater(t, len(commands), 5)
       assert.Contains(t, commands, 10) // Known executable line
   }
   ```

3. **Performance Testing**
   ```go
   func BenchmarkMyParser(b *testing.B) {
       parser := &MyParser{}
       largeScript := generateLargeScript(10000) // 10k lines

       b.ResetTimer()
       for i := 0; i < b.N; i++ {
           parser.ParseScript(largeScript)
       }
   }
   ```

### Language-Specific Considerations

#### Bash/Shell Parsers
- Handle complex quoting and escaping
- Recognize function definitions
- Support here documents and process substitution
- Handle control structures (if, for, while)

#### Template Parsers
- Parse template directives and functions
- Handle variable substitution
- Support template inheritance and inclusion
- Validate template syntax

#### Configuration Parsers  
- Parse structured data formats (YAML, JSON, TOML)
- Track key-value assignments
- Handle nested structures
- Support environment variable substitution

## Testing Guidelines

### Test Organization

```
package_test.go          # External API tests
package_internal_test.go # Internal implementation tests
testdata/               # Test fixtures and data files
```

### Test Categories

1. **Unit Tests**
   ```go
   func TestBasicTracker(t *testing.T) {
       tracker := synthetic.NewBasicTracker()
       tracker.Track("file", "location", true)
       
       report := tracker.GetReport()
       assert.Contains(t, report, "file")
   }
   ```

2. **Integration Tests**
   ```go
   func TestScriptTrackerIntegration(t *testing.T) {
       tracker := synthetic.NewScriptTracker()
       
       script := `#!/bin/bash
       echo "test"
       ls -la`
       
       err := tracker.ParseAndTrack(script, "test.sh", "bash", "test")
       require.NoError(t, err)
       
       tracker.TrackExecution("test.sh", "test", 2)
       
       pod, err := tracker.GeneratePod()
       require.NoError(t, err)
       assert.NotNil(t, pod)
   }
   ```

3. **End-to-End Tests**
   ```go
   func TestE2EWorkflow(t *testing.T) {
       if testing.Short() {
           t.Skip("Skipping E2E test in short mode")
       }
       
       // Test complete workflow including file I/O
       tmpDir := t.TempDir()
       
       // Create test script
       scriptPath := filepath.Join(tmpDir, "test.sh")
       err := os.WriteFile(scriptPath, []byte("echo test"), 0755)
       require.NoError(t, err)
       
       // Run actual coverage collection
       result := runCoverageCollection(scriptPath)
       assert.Greater(t, result.Coverage, 0.5)
   }
   ```

### Testing Best Practices

1. **Use Table-Driven Tests**
   ```go
   func TestParserValidation(t *testing.T) {
       tests := []struct {
           name    string
           input   string
           valid   bool
           errMsg  string
       }{
           {"valid script", "echo test", true, ""},
           {"invalid syntax", "echo $(", false, "unclosed substitution"},
           {"empty input", "", true, ""},
       }
       
       for _, tt := range tests {
           t.Run(tt.name, func(t *testing.T) {
               err := validateScript(tt.input)
               if tt.valid {
                   assert.NoError(t, err)
               } else {
                   assert.Error(t, err)
                   assert.Contains(t, err.Error(), tt.errMsg)
               }
           })
       }
   }
   ```

2. **Use Testify for Assertions**
   ```go
   import (
       "github.com/stretchr/testify/assert"
       "github.com/stretchr/testify/require"
   )

   func TestExample(t *testing.T) {
       result, err := doSomething()
       require.NoError(t, err)           // Stop test on error
       assert.Greater(t, result, 0.5)    // Continue on failure
       assert.Contains(t, result.Data, "expected")
   }
   ```

3. **Provide Test Fixtures**
   ```go
   // testdata/scripts/bash/simple.sh
   #!/bin/bash
   echo "Hello, World!"
   ls -la

   // Test using fixture
   func TestWithFixture(t *testing.T) {
       content, err := os.ReadFile("testdata/scripts/bash/simple.sh")
       require.NoError(t, err)
       
       parser := &BashParser{}
       commands := parser.ParseScript(string(content))
       assert.Len(t, commands, 2)
   }
   ```

4. **Mock External Dependencies**
   ```go
   type MockExecutor struct {
       commands []string
   }

   func (m *MockExecutor) Execute(cmd string) error {
       m.commands = append(m.commands, cmd)
       return nil
   }

   func TestWithMock(t *testing.T) {
       mock := &MockExecutor{}
       tracker := NewTrackerWithExecutor(mock)
       
       tracker.ExecuteScript("echo test")
       assert.Contains(t, mock.commands, "echo test")
   }
   ```

### Performance Testing

1. **Benchmark Critical Paths**
   ```go
   func BenchmarkCoverageGeneration(b *testing.B) {
       tracker := setupLargeTracker() // 10k tracked items
       
       b.ResetTimer()
       for i := 0; i < b.N; i++ {
           pod, err := tracker.GeneratePod()
           if err != nil {
               b.Fatal(err)
           }
           _ = pod
       }
   }
   ```

2. **Memory Profiling**
   ```go
   func TestMemoryUsage(t *testing.T) {
       if testing.Short() {
           t.Skip("Skipping memory test in short mode")
       }
       
       var before, after runtime.MemStats
       runtime.GC()
       runtime.ReadMemStats(&before)
       
       // Run memory-intensive operation
       tracker := createLargeTracker(100000)
       _ = tracker
       
       runtime.GC()
       runtime.ReadMemStats(&after)
       
       allocated := after.TotalAlloc - before.TotalAlloc
       t.Logf("Memory allocated: %d bytes", allocated)
       
       // Assert reasonable memory usage
       assert.Less(t, allocated, uint64(100*1024*1024)) // 100MB limit
   }
   ```

## Documentation

### Code Documentation

1. **Package Documentation**
   ```go
   // Package mypackage provides functionality for parsing and tracking
   // coverage data for custom file formats.
   //
   // The package follows the standard parser interface and integrates
   // seamlessly with the covutil ecosystem.
   //
   // # Basic Usage
   //
   //     parser := mypackage.NewParser()
   //     commands := parser.ParseScript(content)
   //
   // # Advanced Features
   //
   //     // Custom configuration
   //     parser := mypackage.NewParser(
   //         mypackage.WithValidation(true),
   //         mypackage.WithStrictMode(false),
   //     )
   //
   package mypackage
   ```

2. **Function Documentation**
   ```go
   // ParseScript parses the given script content and returns a map of line numbers
   // to executable commands. Comments, empty lines, and non-executable statements
   // are filtered out.
   //
   // The parser recognizes the following as executable:
   //   - Command invocations
   //   - Variable assignments with command substitution
   //   - Control flow statements (if, for, while)
   //
   // Example:
   //
   //     script := `#!/bin/bash
   //     echo "Hello"  # This is executable
   //     # This is not
   //     ls -la        # This is executable`
   //
   //     commands := parser.ParseScript(script)
   //     // Returns: map[2:"echo \"Hello\"" 4:"ls -la"]
   //
   func (p *Parser) ParseScript(content string) map[int]string
   ```

3. **Type Documentation**
   ```go
   // Config holds configuration options for the parser.
   type Config struct {
       // StrictMode enables strict syntax validation
       StrictMode bool
       
       // MaxLineLength sets the maximum allowed line length
       // Default: 1000 characters
       MaxLineLength int
       
       // CustomCommands defines additional commands to recognize
       // as executable beyond the built-in set
       CustomCommands []string
   }
   ```

### Examples

1. **Runnable Examples**
   ```go
   func ExampleParser_ParseScript() {
       parser := NewParser()
       
       script := `#!/bin/bash
   echo "Starting process"
   ./run-command --flag value
   echo "Process complete"`
       
       commands := parser.ParseScript(script)
       
       for lineNum, cmd := range commands {
           fmt.Printf("Line %d: %s\n", lineNum, cmd)
       }
       
       // Output:
       // Line 2: echo "Starting process"
       // Line 3: ./run-command --flag value
       // Line 4: echo "Process complete"
   }
   ```

2. **Integration Examples**
   ```go
   func ExampleIntegrationWithTracker() {
       // Show how the parser integrates with the tracker
       tracker := synthetic.NewScriptTracker()
       
       script := `echo "test"`
       err := tracker.ParseAndTrack(script, "test.sh", "bash", "example")
       if err != nil {
           log.Fatal(err)
       }
       
       tracker.TrackExecution("test.sh", "example", 1)
       
       report := tracker.GetReport()
       fmt.Println(report)
       
       // Output:
       // === Synthetic Coverage Report ===
       // 
       // Artifact: test.sh (Test: example)
       //   Commands: 1 total, 1 executed (100.0%)
       // 
       // Overall: 1/1 commands executed (100.0%)
   }
   ```

### README Updates

Keep the main README.md up to date with:

1. **Installation Instructions**
2. **Quick Start Examples**
3. **Feature Overview**
4. **API Documentation Links**
5. **Contributing Guidelines**

## Code Review Process

### As a Reviewer

1. **Focus Areas**
   - Correctness and logic
   - Performance implications
   - Security considerations
   - API design and usability
   - Test coverage and quality
   - Documentation completeness

2. **Review Checklist**
   ```markdown
   - [ ] Code follows project conventions
   - [ ] Tests are comprehensive and meaningful
   - [ ] Documentation is clear and complete
   - [ ] No obvious performance issues
   - [ ] Error handling is appropriate
   - [ ] Public API changes are justified
   - [ ] Backward compatibility is maintained
   ```

3. **Providing Feedback**
   - Be constructive and specific
   - Explain the reasoning behind suggestions
   - Distinguish between must-fix and nice-to-have
   - Acknowledge good practices and improvements

### As a Contributor

1. **Before Requesting Review**
   - Self-review your changes
   - Ensure tests pass locally
   - Run code quality tools
   - Update documentation

2. **Responding to Feedback**
   - Address all review comments
   - Ask for clarification if needed
   - Mark conversations as resolved when addressed
   - Update PR description if scope changes

3. **Iteration Process**
   - Make requested changes promptly
   - Re-request review after significant changes
   - Keep commits organized and meaningful

## Release Process

### Versioning

The project follows [Semantic Versioning](https://semver.org/):

- **Major Version** (X.0.0): Breaking changes
- **Minor Version** (0.X.0): New features, backward compatible
- **Patch Version** (0.0.X): Bug fixes, backward compatible

### Release Workflow

1. **Prepare Release**
   ```bash
   # Update version in relevant files
   # Update CHANGELOG.md
   # Run full test suite
   go test ./...
   go test -race ./...
   ```

2. **Create Release**
   ```bash
   git tag -a v1.2.3 -m "Release v1.2.3"
   git push origin v1.2.3
   ```

3. **Publish Artifacts**
   - GitHub Actions automatically builds and publishes
   - Update package documentation
   - Announce release in relevant channels

### Backward Compatibility

- **API Stability**: Public APIs are stable within major versions
- **Migration Guides**: Provide migration guides for breaking changes
- **Deprecation Policy**: Deprecate features before removal
- **Support Policy**: Support previous major version for 6 months

## Getting Help

### Resources

- **Documentation**: [pkg.go.dev/github.com/tmc/covutil](https://pkg.go.dev/github.com/tmc/covutil)
- **Examples**: See `examples_test.go` files throughout the codebase
- **Issues**: [GitHub Issues](https://github.com/tmc/covutil/issues)
- **Discussions**: [GitHub Discussions](https://github.com/tmc/covutil/discussions)

### Support Channels

1. **Bug Reports**: Use GitHub issues with reproduction steps
2. **Feature Requests**: Use GitHub discussions to propose new features
3. **Questions**: Use GitHub discussions for usage questions
4. **Security Issues**: Report privately to maintainers

### Communication Guidelines

- **Be Respectful**: Follow the code of conduct
- **Be Specific**: Provide clear descriptions and examples
- **Be Patient**: Maintainers are volunteers with limited time
- **Search First**: Check existing issues and discussions

Thank you for contributing to covutil! Your help makes the project better for everyone.
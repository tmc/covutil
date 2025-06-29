# Parser Development Guide

This guide provides comprehensive information for developing custom parsers for the covutil synthetic coverage system. Parsers enable coverage tracking for different file types and languages.

## Table of Contents

- [Overview](#overview)
- [Parser Architecture](#parser-architecture)
- [Quick Start](#quick-start)
- [Built-in Parser Examples](#built-in-parser-examples)
- [Advanced Parser Features](#advanced-parser-features)
- [Testing Parsers](#testing-parsers)
- [Best Practices](#best-practices)
- [Parser Registry](#parser-registry)
- [Performance Considerations](#performance-considerations)
- [Real-World Examples](#real-world-examples)

## Overview

Parsers in covutil are responsible for:
1. **Identifying executable elements** in different file types
2. **Mapping line numbers** to executable commands or statements
3. **Validating syntax** and providing error reporting
4. **Extracting metadata** about dependencies and structure

### Core Interface

All parsers implement the `Parser` interface:

```go
type Parser interface {
    // Identification
    Name() string
    Extensions() []string
    Description() string
    
    // Core functionality
    ParseScript(content string) map[int]string
    IsExecutable(line string) bool
}
```

### Optional Extended Interface

For advanced features, parsers can implement additional interfaces:

```go
type ValidatingParser interface {
    Parser
    Validate(content string) error
}

type MetadataParser interface {
    Parser
    GetMetadata(content string) map[string]interface{}
}

type DependencyParser interface {
    Parser
    GetDependencies(content string) []string
}
```

## Parser Architecture

### Design Principles

1. **Single Responsibility**: Each parser handles one file type or language
2. **Stateless**: Parsers should be stateless and thread-safe
3. **Performance**: Efficient parsing for large files
4. **Accuracy**: Precise identification of executable elements
5. **Extensibility**: Easy to extend with new features

### Data Flow

```
File Content (string)
     ↓
Parser.ParseScript()
     ↓
map[int]string (line number → command)
     ↓
Tracker.TrackExecution()
     ↓
Coverage Data
```

## Quick Start

### 1. Basic Parser Structure

Create a new parser by implementing the `Parser` interface:

```go
// parsers/yaml/yaml.go
package yaml

import (
    "regexp"
    "strings"
    
    "github.com/tmc/covutil/synthetic/parsers"
)

type YAMLParser struct{}

func (p *YAMLParser) Name() string {
    return "yaml"
}

func (p *YAMLParser) Extensions() []string {
    return []string{".yaml", ".yml", "yaml"}
}

func (p *YAMLParser) Description() string {
    return "YAML configuration files with key-value tracking"
}

func (p *YAMLParser) ParseScript(content string) map[int]string {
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

func (p *YAMLParser) IsExecutable(line string) bool {
    // Skip empty lines and comments
    if line == "" || strings.HasPrefix(line, "#") {
        return false
    }

    // Track key-value pairs and list items
    patterns := []string{
        `^[a-zA-Z_][a-zA-Z0-9_]*\s*:`,  // YAML key
        `^\s*-\s+`,                      // YAML list item
    }

    for _, pattern := range patterns {
        if matched, _ := regexp.MatchString(pattern, line); matched {
            return true
        }
    }

    return false
}

// Register the parser
func init() {
    parsers.Register(&YAMLParser{})
}
```

### 2. Create Tests

```go
// parsers/yaml/yaml_test.go
package yaml

import (
    "testing"
    
    "github.com/stretchr/testify/assert"
)

func TestYAMLParser(t *testing.T) {
    parser := &YAMLParser{}
    
    yamlContent := `# Configuration file
apiVersion: v1
kind: Service
metadata:
  name: my-service
spec:
  ports:
  - port: 80
    targetPort: 8080
  selector:
    app: my-app`

    commands := parser.ParseScript(yamlContent)
    
    expected := map[int]string{
        2:  "apiVersion: v1",
        3:  "kind: Service",
        5:  "name: my-service",
        8:  "- port: 80",
        9:  "targetPort: 8080",
        11: "app: my-app",
    }
    
    assert.Equal(t, expected, commands)
}

func TestYAMLParserIsExecutable(t *testing.T) {
    parser := &YAMLParser{}
    
    tests := []struct {
        line     string
        expected bool
    }{
        {"", false},
        {"# comment", false},
        {"key: value", true},
        {"- item", true},
        {"  nested_key: value", true},
        {"  - nested_item", true},
    }
    
    for _, tt := range tests {
        t.Run(tt.line, func(t *testing.T) {
            result := parser.IsExecutable(tt.line)
            assert.Equal(t, tt.expected, result)
        })
    }
}
```

### 3. Integration Example

```go
// main.go - Example usage
package main

import (
    "fmt"
    "log"
    
    "github.com/tmc/covutil/synthetic"
    _ "your-module/parsers/yaml" // Import to register parser
)

func main() {
    tracker := synthetic.NewScriptTracker()
    
    yamlConfig := `apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
data:
  config.yaml: |
    debug: true
    port: 8080`
    
    err := tracker.ParseAndTrack(yamlConfig, "config.yaml", "yaml", "config-test")
    if err != nil {
        log.Fatal(err)
    }
    
    // Track configuration usage
    tracker.TrackExecution("config.yaml", "config-test", 1) // apiVersion
    tracker.TrackExecution("config.yaml", "config-test", 2) // kind
    tracker.TrackExecution("config.yaml", "config-test", 4) // name
    
    report := tracker.GetReport()
    fmt.Println(report)
}
```

## Built-in Parser Examples

### 1. Bash Parser

Complex parsing with advanced shell constructs:

```go
type BashParser struct{}

func (p *BashParser) ParseScript(content string) map[int]string {
    lines := strings.Split(content, "\n")
    commands := make(map[int]string)
    inHereDoc := false
    hereDocDelim := ""

    for i, line := range lines {
        lineNum := i + 1
        trimmed := strings.TrimSpace(line)

        // Handle here documents
        if inHereDoc {
            if trimmed == hereDocDelim {
                inHereDoc = false
                hereDocDelim = ""
            }
            continue
        }

        // Check for here document start
        if hereDocMatch := regexp.MustCompile(`<<\s*([A-Z_]+)`).FindStringSubmatch(line); hereDocMatch != nil {
            inHereDoc = true
            hereDocDelim = hereDocMatch[1]
        }

        if p.IsExecutable(trimmed) {
            commands[lineNum] = trimmed
        }
    }

    return commands
}

func (p *BashParser) IsExecutable(line string) bool {
    if line == "" || strings.HasPrefix(line, "#") {
        return false
    }

    // Skip function definitions (but track the definition line)
    if strings.Contains(line, "() {") || strings.HasSuffix(line, "() {") {
        return true
    }

    // Skip variable assignments unless they contain command substitution
    if regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`).MatchString(line) {
        return strings.Contains(line, "$(") || strings.Contains(line, "`")
    }

    // Track control structures
    controlStructures := []string{"if", "for", "while", "case", "until"}
    for _, structure := range controlStructures {
        if strings.HasPrefix(line, structure+" ") {
            return true
        }
    }

    return true
}
```

### 2. Python Parser

AST-based parsing for accuracy:

```go
type PythonParser struct{}

func (p *PythonParser) ParseScript(content string) map[int]string {
    // For production code, use go-python/gpython or similar AST parser
    // This is a simplified version for demonstration
    
    lines := strings.Split(content, "\n")
    commands := make(map[int]string)
    inMultilineString := false
    stringDelim := ""

    for i, line := range lines {
        lineNum := i + 1
        trimmed := strings.TrimSpace(line)

        // Handle multiline strings
        if inMultilineString {
            if strings.Contains(line, stringDelim) {
                inMultilineString = false
                stringDelim = ""
            }
            continue
        }

        // Check for multiline string start
        if strings.Contains(trimmed, `"""`) || strings.Contains(trimmed, `'''`) {
            if strings.Contains(trimmed, `"""`) {
                stringDelim = `"""`
            } else {
                stringDelim = `'''`
            }
            inMultilineString = true
        }

        if p.IsExecutable(trimmed) {
            commands[lineNum] = trimmed
        }
    }

    return commands
}

func (p *PythonParser) IsExecutable(line string) bool {
    if line == "" || strings.HasPrefix(line, "#") {
        return false
    }

    // Track imports
    if strings.HasPrefix(line, "import ") || strings.HasPrefix(line, "from ") {
        return true
    }

    // Track class and function definitions
    if strings.HasPrefix(line, "class ") || strings.HasPrefix(line, "def ") {
        return true
    }

    // Track decorators
    if strings.HasPrefix(line, "@") {
        return true
    }

    // Track control flow
    controlKeywords := []string{"if ", "elif ", "else:", "for ", "while ", "try:", "except", "finally:", "with "}
    for _, keyword := range controlKeywords {
        if strings.HasPrefix(line, keyword) {
            return true
        }
    }

    // Track assignments and expressions
    return !strings.HasPrefix(line, " ") || strings.Contains(line, "=") || strings.Contains(line, "(")
}
```

### 3. Go Template Parser

Template directive and function tracking:

```go
type GoTemplateParser struct{}

func (p *GoTemplateParser) ParseScript(content string) map[int]string {
    lines := strings.Split(content, "\n")
    commands := make(map[int]string)

    for i, line := range lines {
        lineNum := i + 1
        
        if p.IsExecutable(line) {
            // Extract template directives from the line
            directives := p.extractDirectives(line)
            if len(directives) > 0 {
                commands[lineNum] = strings.Join(directives, " | ")
            }
        }
    }

    return commands
}

func (p *GoTemplateParser) extractDirectives(line string) []string {
    // Find all template directives in the line
    directiveRegex := regexp.MustCompile(`\{\{[^}]+\}\}`)
    matches := directiveRegex.FindAllString(line, -1)
    
    var directives []string
    for _, match := range matches {
        // Clean up the directive
        directive := strings.Trim(match, "{}")
        directive = strings.TrimSpace(directive)
        if directive != "" {
            directives = append(directives, directive)
        }
    }
    
    return directives
}

func (p *GoTemplateParser) IsExecutable(line string) bool {
    // Lines with template directives are executable
    return strings.Contains(line, "{{") && strings.Contains(line, "}}")
}
```

## Advanced Parser Features

### 1. Syntax Validation

Implement the `ValidatingParser` interface:

```go
type ValidatingBashParser struct {
    BashParser
}

func (p *ValidatingBashParser) Validate(content string) error {
    // Basic syntax checking
    lines := strings.Split(content, "\n")
    
    var errors []string
    openBraces := 0
    openParens := 0
    
    for i, line := range lines {
        lineNum := i + 1
        trimmed := strings.TrimSpace(line)
        
        if trimmed == "" || strings.HasPrefix(trimmed, "#") {
            continue
        }
        
        // Check for unmatched braces
        openBraces += strings.Count(line, "{") - strings.Count(line, "}")
        openParens += strings.Count(line, "(") - strings.Count(line, ")")
        
        // Check for common syntax errors
        if strings.HasSuffix(trimmed, "\\") && i == len(lines)-1 {
            errors = append(errors, fmt.Sprintf("line %d: line continuation at end of file", lineNum))
        }
        
        // Check for unclosed quotes
        if strings.Count(line, `"`)%2 != 0 || strings.Count(line, `'`)%2 != 0 {
            errors = append(errors, fmt.Sprintf("line %d: unclosed quote", lineNum))
        }
    }
    
    if openBraces != 0 {
        errors = append(errors, fmt.Sprintf("unmatched braces: %d", openBraces))
    }
    
    if openParens != 0 {
        errors = append(errors, fmt.Sprintf("unmatched parentheses: %d", openParens))
    }
    
    if len(errors) > 0 {
        return fmt.Errorf("validation errors: %s", strings.Join(errors, "; "))
    }
    
    return nil
}
```

### 2. Metadata Extraction

Implement the `MetadataParser` interface:

```go
func (p *DockerfileParser) GetMetadata(content string) map[string]interface{} {
    metadata := make(map[string]interface{})
    
    lines := strings.Split(content, "\n")
    var baseImage string
    var exposedPorts []string
    var envVars []string
    
    for _, line := range lines {
        trimmed := strings.TrimSpace(line)
        parts := strings.Fields(trimmed)
        
        if len(parts) < 2 {
            continue
        }
        
        instruction := strings.ToUpper(parts[0])
        
        switch instruction {
        case "FROM":
            baseImage = parts[1]
        case "EXPOSE":
            exposedPorts = append(exposedPorts, parts[1:]...)
        case "ENV":
            if len(parts) >= 3 {
                envVars = append(envVars, parts[1]+"="+parts[2])
            }
        }
    }
    
    metadata["base_image"] = baseImage
    metadata["exposed_ports"] = exposedPorts
    metadata["environment_variables"] = envVars
    metadata["instruction_count"] = len(p.ParseScript(content))
    
    return metadata
}
```

### 3. Dependency Analysis

Implement the `DependencyParser` interface:

```go
func (p *PythonParser) GetDependencies(content string) []string {
    var dependencies []string
    seen := make(map[string]bool)
    
    lines := strings.Split(content, "\n")
    
    for _, line := range lines {
        trimmed := strings.TrimSpace(line)
        
        // Handle "import module" statements
        if strings.HasPrefix(trimmed, "import ") {
            parts := strings.Fields(trimmed)
            if len(parts) >= 2 {
                module := strings.Split(parts[1], ".")[0]
                if !seen[module] {
                    dependencies = append(dependencies, module)
                    seen[module] = true
                }
            }
        }
        
        // Handle "from module import" statements
        if strings.HasPrefix(trimmed, "from ") && strings.Contains(trimmed, " import ") {
            parts := strings.Fields(trimmed)
            if len(parts) >= 4 && parts[2] == "import" {
                module := strings.Split(parts[1], ".")[0]
                if !seen[module] {
                    dependencies = append(dependencies, module)
                    seen[module] = true
                }
            }
        }
    }
    
    return dependencies
}
```

## Testing Parsers

### 1. Unit Tests

Comprehensive unit testing for parsers:

```go
func TestParserComprehensive(t *testing.T) {
    parser := &YAMLParser{}
    
    tests := []struct {
        name     string
        input    string
        expected map[int]string
    }{
        {
            name:     "empty content",
            input:    "",
            expected: make(map[int]string),
        },
        {
            name:     "only comments",
            input:    "# comment 1\n# comment 2",
            expected: make(map[int]string),
        },
        {
            name: "simple key-value",
            input: `key: value
# comment
another_key: another_value`,
            expected: map[int]string{
                1: "key: value",
                3: "another_key: another_value",
            },
        },
        {
            name: "nested structure",
            input: `root:
  child1: value1
  child2:
    grandchild: value2
list:
  - item1
  - item2`,
            expected: map[int]string{
                1: "root:",
                2: "child1: value1",
                3: "child2:",
                4: "grandchild: value2",
                5: "list:",
                6: "- item1",
                7: "- item2",
            },
        },
    }
    
    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            result := parser.ParseScript(tt.input)
            assert.Equal(t, tt.expected, result)
        })
    }
}
```

### 2. Property-Based Testing

Use property-based testing for parser invariants:

```go
func TestParserProperties(t *testing.T) {
    parser := &YAMLParser{}
    
    // Property: Parsing should be deterministic
    deterministic := func(content string) bool {
        result1 := parser.ParseScript(content)
        result2 := parser.ParseScript(content)
        return reflect.DeepEqual(result1, result2)
    }
    
    // Property: Line numbers should be valid
    validLineNumbers := func(content string) bool {
        result := parser.ParseScript(content)
        lineCount := len(strings.Split(content, "\n"))
        
        for lineNum := range result {
            if lineNum < 1 || lineNum > lineCount {
                return false
            }
        }
        return true
    }
    
    // Property: Executable lines should match IsExecutable
    executableConsistency := func(content string) bool {
        result := parser.ParseScript(content)
        lines := strings.Split(content, "\n")
        
        for lineNum, cmd := range result {
            if lineNum > len(lines) {
                return false
            }
            
            originalLine := strings.TrimSpace(lines[lineNum-1])
            if !parser.IsExecutable(originalLine) {
                return false
            }
        }
        return true
    }
    
    quick.Check(deterministic, &quick.Config{MaxCount: 100})
    quick.Check(validLineNumbers, &quick.Config{MaxCount: 100})
    quick.Check(executableConsistency, &quick.Config{MaxCount: 100})
}
```

### 3. Integration Tests

Test parser integration with the tracker:

```go
func TestParserIntegration(t *testing.T) {
    // Register parser
    parser := &YAMLParser{}
    parsers.Register(parser)
    
    tracker := synthetic.NewScriptTracker()
    
    yamlContent := `apiVersion: v1
kind: ConfigMap
data:
  config: value`
    
    err := tracker.ParseAndTrack(yamlContent, "config.yaml", "yaml", "test")
    require.NoError(t, err)
    
    // Track some lines
    tracker.TrackExecution("config.yaml", "test", 1)
    tracker.TrackExecution("config.yaml", "test", 2)
    
    // Generate report
    report := tracker.GetReport()
    assert.Contains(t, report, "config.yaml")
    assert.Contains(t, report, "2/3 commands executed")
    
    // Generate pod
    pod, err := tracker.GeneratePod()
    require.NoError(t, err)
    assert.NotNil(t, pod)
    assert.Equal(t, "synthetic", pod.Labels["type"])
}
```

### 4. Performance Tests

Benchmark parser performance:

```go
func BenchmarkParserPerformance(b *testing.B) {
    parser := &YAMLParser{}
    
    // Generate large YAML content
    var content strings.Builder
    for i := 0; i < 1000; i++ {
        content.WriteString(fmt.Sprintf("key_%d: value_%d\n", i, i))
    }
    
    yamlContent := content.String()
    
    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        parser.ParseScript(yamlContent)
    }
}

func BenchmarkParserMemory(b *testing.B) {
    parser := &YAMLParser{}
    content := generateLargeYAML(10000) // 10k lines
    
    b.ResetTimer()
    b.ReportAllocs()
    
    for i := 0; i < b.N; i++ {
        result := parser.ParseScript(content)
        _ = result // Prevent optimization
    }
}
```

## Best Practices

### 1. Error Handling

Robust error handling and reporting:

```go
type ParseError struct {
    Line     int
    Column   int
    Message  string
    Filename string
}

func (e *ParseError) Error() string {
    return fmt.Sprintf("%s:%d:%d: %s", e.Filename, e.Line, e.Column, e.Message)
}

func (p *YAMLParser) ParseScript(content string) map[int]string {
    defer func() {
        if r := recover(); r != nil {
            // Convert panics to structured errors
            log.Printf("Parser panic: %v", r)
        }
    }()
    
    lines := strings.Split(content, "\n")
    commands := make(map[int]string)
    
    for i, line := range lines {
        lineNum := i + 1
        
        if err := p.validateLine(line, lineNum); err != nil {
            // Log validation errors but continue parsing
            log.Printf("Line %d validation warning: %v", lineNum, err)
        }
        
        if p.IsExecutable(strings.TrimSpace(line)) {
            commands[lineNum] = strings.TrimSpace(line)
        }
    }
    
    return commands
}
```

### 2. Configuration and Options

Support parser configuration:

```go
type YAMLParserConfig struct {
    StrictMode       bool
    IgnoreComments   bool
    TrackAnchors     bool
    MaxLineLength    int
}

type ConfigurableYAMLParser struct {
    config YAMLParserConfig
}

func NewYAMLParser(config YAMLParserConfig) *ConfigurableYAMLParser {
    return &ConfigurableYAMLParser{config: config}
}

func (p *ConfigurableYAMLParser) IsExecutable(line string) bool {
    if len(line) > p.config.MaxLineLength {
        return false
    }
    
    if p.config.IgnoreComments && strings.HasPrefix(strings.TrimSpace(line), "#") {
        return false
    }
    
    // Additional logic based on configuration
    return p.baseIsExecutable(line)
}
```

### 3. Performance Optimization

Optimize for common cases:

```go
type OptimizedBashParser struct {
    // Cache compiled regexes
    commentRegex     *regexp.Regexp
    functionRegex    *regexp.Regexp
    assignmentRegex  *regexp.Regexp
}

func NewOptimizedBashParser() *OptimizedBashParser {
    return &OptimizedBashParser{
        commentRegex:    regexp.MustCompile(`^\s*#`),
        functionRegex:   regexp.MustCompile(`\(\)\s*\{`),
        assignmentRegex: regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`),
    }
}

func (p *OptimizedBashParser) IsExecutable(line string) bool {
    // Fast path for empty lines
    if len(line) == 0 {
        return false
    }
    
    // Fast path for comments using pre-compiled regex
    if p.commentRegex.MatchString(line) {
        return false
    }
    
    // Use cached regexes for common patterns
    if p.functionRegex.MatchString(line) {
        return true
    }
    
    // Continue with more complex logic...
    return true
}
```

### 4. Extensibility

Design for extensibility:

```go
type PluggableParser struct {
    name        string
    extensions  []string
    description string
    
    // Pluggable components
    lineClassifier  func(string) bool
    contentProcessor func(string) map[int]string
    validator       func(string) error
}

func NewPluggableParser(name string, extensions []string) *PluggableParser {
    return &PluggableParser{
        name:        name,
        extensions:  extensions,
        description: fmt.Sprintf("Pluggable parser for %s", name),
    }
}

func (p *PluggableParser) WithLineClassifier(classifier func(string) bool) *PluggableParser {
    p.lineClassifier = classifier
    return p
}

func (p *PluggableParser) WithContentProcessor(processor func(string) map[int]string) *PluggableParser {
    p.contentProcessor = processor
    return p
}

func (p *PluggableParser) IsExecutable(line string) bool {
    if p.lineClassifier != nil {
        return p.lineClassifier(line)
    }
    return len(strings.TrimSpace(line)) > 0
}
```

## Parser Registry

### Registration Patterns

```go
// Global registration
func init() {
    parsers.Register(&YAMLParser{})
}

// Conditional registration
func init() {
    if os.Getenv("ENABLE_EXPERIMENTAL_PARSERS") == "true" {
        parsers.Register(&ExperimentalParser{})
    }
}

// Factory-based registration
func init() {
    parsers.RegisterFactory("yaml", func() parsers.Parser {
        return &YAMLParser{}
    })
}

// Configuration-based registration
func RegisterConfiguredParser(config ParserConfig) {
    parser := &ConfigurableParser{config: config}
    parsers.Register(parser)
}
```

### Registry Management

```go
// List available parsers
func listParsers() {
    for _, name := range parsers.List() {
        parser, _ := parsers.Get(name)
        fmt.Printf("%s: %s\n", name, parser.Description())
        fmt.Printf("  Extensions: %v\n", parser.Extensions())
    }
}

// Dynamic parser loading
func loadParserFromPlugin(pluginPath string) error {
    plugin, err := plugin.Open(pluginPath)
    if err != nil {
        return err
    }
    
    symbol, err := plugin.Lookup("NewParser")
    if err != nil {
        return err
    }
    
    newParser, ok := symbol.(func() parsers.Parser)
    if !ok {
        return fmt.Errorf("invalid parser plugin interface")
    }
    
    return parsers.Register(newParser())
}
```

## Performance Considerations

### 1. Memory Management

```go
// Use string builders for large content processing
func (p *LargeFileParser) ParseScript(content string) map[int]string {
    // For very large files, consider streaming
    if len(content) > 10*1024*1024 { // 10MB
        return p.parseStreamMode(content)
    }
    
    return p.parseMemoryMode(content)
}

// Pool objects for high-frequency parsing
var linePool = sync.Pool{
    New: func() interface{} {
        return make([]string, 0, 1000)
    },
}

func (p *PooledParser) ParseScript(content string) map[int]string {
    lines := linePool.Get().([]string)
    defer func() {
        lines = lines[:0]
        linePool.Put(lines)
    }()
    
    // Use pooled slice for processing
    lines = strings.Split(content, "\n")
    // ... processing logic
}
```

### 2. Algorithmic Optimization

```go
// Use efficient algorithms for large inputs
func (p *OptimizedParser) ParseScript(content string) map[int]string {
    // Pre-allocate with estimated capacity
    estimatedLines := strings.Count(content, "\n") + 1
    commands := make(map[int]string, estimatedLines/2)
    
    // Process line by line without storing all lines
    lineNum := 1
    start := 0
    
    for i, char := range content {
        if char == '\n' {
            line := content[start:i]
            if p.IsExecutable(strings.TrimSpace(line)) {
                commands[lineNum] = strings.TrimSpace(line)
            }
            lineNum++
            start = i + 1
        }
    }
    
    // Handle last line
    if start < len(content) {
        line := content[start:]
        if p.IsExecutable(strings.TrimSpace(line)) {
            commands[lineNum] = strings.TrimSpace(line)
        }
    }
    
    return commands
}
```

## Real-World Examples

### 1. Dockerfile Parser

Complete Dockerfile parser with advanced features:

```go
type DockerfileParser struct {
    config DockerfileConfig
}

type DockerfileConfig struct {
    TrackArguments    bool
    ValidateImages    bool
    AllowedBaseImages []string
}

func (p *DockerfileParser) Name() string { return "dockerfile" }

func (p *DockerfileParser) Extensions() []string {
    return []string{".dockerfile", "Dockerfile", "dockerfile"}
}

func (p *DockerfileParser) Description() string {
    return "Docker build files with instruction tracking"
}

func (p *DockerfileParser) ParseScript(content string) map[int]string {
    lines := strings.Split(content, "\n")
    commands := make(map[int]string)
    
    for i, line := range lines {
        lineNum := i + 1
        trimmed := strings.TrimSpace(line)
        
        if p.IsExecutable(trimmed) {
            // Normalize instruction case
            parts := strings.Fields(trimmed)
            if len(parts) > 0 {
                parts[0] = strings.ToUpper(parts[0])
                commands[lineNum] = strings.Join(parts, " ")
            }
        }
    }
    
    return commands
}

func (p *DockerfileParser) IsExecutable(line string) bool {
    if line == "" || strings.HasPrefix(line, "#") {
        return false
    }
    
    instructions := []string{
        "FROM", "RUN", "CMD", "LABEL", "MAINTAINER", "EXPOSE",
        "ENV", "ADD", "COPY", "ENTRYPOINT", "VOLUME", "USER",
        "WORKDIR", "ARG", "ONBUILD", "STOPSIGNAL", "HEALTHCHECK",
        "SHELL",
    }
    
    upper := strings.ToUpper(line)
    for _, instruction := range instructions {
        if strings.HasPrefix(upper, instruction+" ") || upper == instruction {
            return true
        }
    }
    
    return false
}

func (p *DockerfileParser) Validate(content string) error {
    lines := strings.Split(content, "\n")
    var errors []string
    
    hasFrom := false
    
    for i, line := range lines {
        lineNum := i + 1
        trimmed := strings.TrimSpace(line)
        
        if trimmed == "" || strings.HasPrefix(trimmed, "#") {
            continue
        }
        
        parts := strings.Fields(trimmed)
        if len(parts) == 0 {
            continue
        }
        
        instruction := strings.ToUpper(parts[0])
        
        // First instruction must be FROM (except ARG)
        if !hasFrom && instruction != "FROM" && instruction != "ARG" {
            errors = append(errors, fmt.Sprintf("line %d: first instruction must be FROM", lineNum))
        }
        
        if instruction == "FROM" {
            hasFrom = true
            
            // Validate base image if configured
            if p.config.ValidateImages && len(p.config.AllowedBaseImages) > 0 {
                if len(parts) < 2 {
                    errors = append(errors, fmt.Sprintf("line %d: FROM requires image name", lineNum))
                } else {
                    image := parts[1]
                    allowed := false
                    for _, allowedImage := range p.config.AllowedBaseImages {
                        if strings.HasPrefix(image, allowedImage) {
                            allowed = true
                            break
                        }
                    }
                    if !allowed {
                        errors = append(errors, fmt.Sprintf("line %d: image %s not in allowed list", lineNum, image))
                    }
                }
            }
        }
    }
    
    if !hasFrom {
        errors = append(errors, "Dockerfile must contain at least one FROM instruction")
    }
    
    if len(errors) > 0 {
        return fmt.Errorf("validation errors: %s", strings.Join(errors, "; "))
    }
    
    return nil
}

func (p *DockerfileParser) GetMetadata(content string) map[string]interface{} {
    metadata := make(map[string]interface{})
    
    lines := strings.Split(content, "\n")
    var baseImages []string
    var exposedPorts []string
    var volumes []string
    var envVars []string
    instructionCount := 0
    
    for _, line := range lines {
        trimmed := strings.TrimSpace(line)
        if !p.IsExecutable(trimmed) {
            continue
        }
        
        instructionCount++
        parts := strings.Fields(trimmed)
        if len(parts) < 2 {
            continue
        }
        
        instruction := strings.ToUpper(parts[0])
        
        switch instruction {
        case "FROM":
            baseImages = append(baseImages, parts[1])
        case "EXPOSE":
            exposedPorts = append(exposedPorts, parts[1:]...)
        case "VOLUME":
            volumes = append(volumes, parts[1:]...)
        case "ENV":
            if len(parts) >= 3 {
                envVars = append(envVars, parts[1]+"="+strings.Join(parts[2:], " "))
            }
        }
    }
    
    metadata["base_images"] = baseImages
    metadata["exposed_ports"] = exposedPorts
    metadata["volumes"] = volumes
    metadata["environment_variables"] = envVars
    metadata["instruction_count"] = instructionCount
    metadata["multistage_build"] = len(baseImages) > 1
    
    return metadata
}
```

### 2. Kubernetes YAML Parser

Specialized parser for Kubernetes manifests:

```go
type KubernetesParser struct {
    YAMLParser
}

func (p *KubernetesParser) Name() string { return "kubernetes" }

func (p *KubernetesParser) Description() string {
    return "Kubernetes YAML manifests with resource tracking"
}

func (p *KubernetesParser) ParseScript(content string) map[int]string {
    // Use base YAML parsing
    commands := p.YAMLParser.ParseScript(content)
    
    // Enhance with Kubernetes-specific logic
    lines := strings.Split(content, "\n")
    
    for lineNum, cmd := range commands {
        if lineNum <= len(lines) {
            line := lines[lineNum-1]
            
            // Track Kubernetes-specific fields with higher priority
            if p.isKubernetesField(line) {
                commands[lineNum] = fmt.Sprintf("[K8S] %s", cmd)
            }
        }
    }
    
    return commands
}

func (p *KubernetesParser) isKubernetesField(line string) bool {
    k8sFields := []string{
        "apiVersion:", "kind:", "metadata:", "spec:", "status:",
        "name:", "namespace:", "labels:", "annotations:",
        "selector:", "template:", "containers:", "image:",
        "ports:", "env:", "resources:", "volumes:",
    }
    
    trimmed := strings.TrimSpace(line)
    for _, field := range k8sFields {
        if strings.HasPrefix(trimmed, field) {
            return true
        }
    }
    
    return false
}

func (p *KubernetesParser) GetMetadata(content string) map[string]interface{} {
    metadata := p.YAMLParser.GetMetadata(content)
    
    // Add Kubernetes-specific metadata
    documents := strings.Split(content, "---")
    var resources []map[string]string
    
    for _, doc := range documents {
        if strings.TrimSpace(doc) == "" {
            continue
        }
        
        resource := p.extractResourceInfo(doc)
        if resource != nil {
            resources = append(resources, resource)
        }
    }
    
    metadata["kubernetes_resources"] = resources
    metadata["document_count"] = len(resources)
    
    return metadata
}

func (p *KubernetesParser) extractResourceInfo(document string) map[string]string {
    lines := strings.Split(document, "\n")
    resource := make(map[string]string)
    
    for _, line := range lines {
        trimmed := strings.TrimSpace(line)
        
        if strings.HasPrefix(trimmed, "apiVersion:") {
            resource["apiVersion"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "apiVersion:"))
        }
        if strings.HasPrefix(trimmed, "kind:") {
            resource["kind"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "kind:"))
        }
        if strings.HasPrefix(trimmed, "name:") && resource["name"] == "" {
            resource["name"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "name:"))
        }
        if strings.HasPrefix(trimmed, "namespace:") {
            resource["namespace"] = strings.TrimSpace(strings.TrimPrefix(trimmed, "namespace:"))
        }
    }
    
    if resource["kind"] != "" {
        return resource
    }
    
    return nil
}
```

This comprehensive parser development guide provides everything needed to create robust, efficient, and feature-rich parsers for the covutil synthetic coverage system. The examples and patterns shown here can be adapted for any file type or language you need to support.

<function_calls>
<invoke name="TodoWrite">
<parameter name="todos">[{"id": "1", "content": "Create comprehensive migration guide from experimental tools to promoted tools", "status": "completed", "priority": "high"}, {"id": "2", "content": "Enhance synthetic package documentation with advanced examples and integration patterns", "status": "completed", "priority": "high"}, {"id": "3", "content": "Create enhanced integration package documentation with service orchestration examples", "status": "completed", "priority": "high"}, {"id": "4", "content": "Update scripttest package documentation with real-world examples", "status": "completed", "priority": "medium"}, {"id": "5", "content": "Create comprehensive API reference documentation with godoc improvements", "status": "completed", "priority": "high"}, {"id": "6", "content": "Create developer contribution guidelines and architecture documentation", "status": "completed", "priority": "medium"}, {"id": "7", "content": "Update main README with enhanced examples and clear getting-started tutorial", "status": "completed", "priority": "high"}, {"id": "8", "content": "Create parser documentation with custom parser development guide", "status": "completed", "priority": "medium"}]
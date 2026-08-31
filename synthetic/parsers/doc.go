// Package parsers provides a modular, extensible architecture for script parsing
// in the synthetic coverage system.
//
// The parsers package defines the common Parser interface and Registry system that
// enables easy extension of script coverage tracking to new file types and languages.
//
// # Architecture
//
// The package uses a registry-based system where parsers implement a common interface
// and register themselves for discovery and use by ScriptTrackers.
//
//	interface Parser {
//	    Name() string
//	    Extensions() []string
//	    Description() string
//	    ParseScript(content string) map[int]string
//	    IsExecutable(line string) bool
//	}
//
// # Registry System
//
// The Registry manages parser registration and lookup:
//
//	registry := parsers.NewRegistry()
//	registry.Register(myParser)
//	parser, exists := registry.Get("mytype")
//	allParsers := registry.List()
//	tracker := synthetic.NewScriptTrackerWithRegistry(registry)
//
// # Built-in Parsers
//
// The package includes several built-in parser subpackages:
//
//   - bash: Advanced bash syntax with functions, arrays, here docs
//   - shell: POSIX shell compatibility
//   - golang: Go source syntax including functions, control flow, assignments, and calls
//   - ecmascript: JavaScript and TypeScript syntax for static line coverage
//   - python: Python 3 syntax including classes, decorators, imports
//   - gotemplate: Go template directives and functions
//   - scripttest: Go's scripttest format (300+ commands)
//
// # Usage Examples
//
// ## Using Built-in Parsers
//
//	tracker := synthetic.NewScriptTracker()
//	err := tracker.ParseAndTrack(bashScript, "script.sh", "bash", "test")
//
// ## Creating Custom Parsers
//
//	type DockerfileParser struct{}
//
//	func (p *DockerfileParser) Name() string {
//	    return "dockerfile"
//	}
//
//	func (p *DockerfileParser) Extensions() []string {
//	    return []string{".dockerfile", "Dockerfile"}
//	}
//
//	func (p *DockerfileParser) Description() string {
//	    return "Docker build files"
//	}
//
//	func (p *DockerfileParser) ParseScript(content string) map[int]string {
//	    // Implementation...
//	}
//
//	func (p *DockerfileParser) IsExecutable(line string) bool {
//	    // Implementation...
//	}
//
//	registry := parsers.NewRegistry()
//	registry.Register(&DockerfileParser{})
//
// ## Parser Discovery
//
//	// List all registered parsers
//	allParsers := registry.List()
//	for name, parser := range allParsers {
//	    fmt.Printf("%s: %s\n", name, parser.Description())
//	}
//
//	// Get parser by name or extension
//	parser, exists := registry.Get("dockerfile")
//	parser, exists = registry.Get("Dockerfile")  // Same result
//
//	// Get all registered types and their extensions
//	types := registry.RegisteredTypes()
//	for name, exts := range types {
//	    fmt.Printf("%s supports: %v\n", name, exts)
//	}
//
// # Extensibility Patterns
//
// ## Package-based Parsers
//
// For complex parsers, create dedicated packages:
//
//	// parsers/myformat/myformat.go
//	package myformat
//
//	type Parser struct{}
//	// ... implement interface
//
//	// main.go
//	registry.Register(&myformat.Parser{})
//
// ## Plugin-style Registration
//
//	if featureEnabled {
//	    registry.Register(&AdvancedParser{})
//	}
//
// ## Testing Custom Parsers
//
//	func TestMyParser(t *testing.T) {
//	    parser := &MyParser{}
//
//	    content := `my script content`
//	    commands := parser.ParseScript(content)
//
//	    if len(commands) != expectedCount {
//	        t.Errorf("Expected %d commands, got %d", expectedCount, len(commands))
//	    }
//	}
//
// The parsers package provides a clean, extensible foundation for adding coverage
// tracking support to any script or configuration file format.
package parsers

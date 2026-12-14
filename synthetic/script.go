package synthetic

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/tmc/covutil/synthetic/parsers"
	"github.com/tmc/covutil/synthetic/parsers/defaults"
)

// ScriptTracker provides specialized tracking for script execution
type ScriptTracker struct {
	*BasicTracker
	registry *parsers.Registry
}

// ScriptParser defines how to parse different types of scripts
type ScriptParser interface {
	// ParseScript analyzes script content and identifies executable lines
	ParseScript(content string) map[int]string

	// IsExecutable determines if a line is executable
	IsExecutable(line string) bool
}

// NewScriptTracker creates a new ScriptTracker with default parsers
func NewScriptTracker(options ...Option) *ScriptTracker {
	st := &ScriptTracker{
		BasicTracker: NewBasicTracker(options...),
		registry:     defaults.NewRegistry(),
	}

	// Register default parsers
	st.RegisterParser("shell", &ShellScriptParser{})
	st.RegisterParser("bash", &ShellScriptParser{})
	st.RegisterParser("scripttest", &ScriptTestParser{})

	return st
}

// NewScriptTrackerWithRegistry creates a ScriptTracker with a custom parser registry
func NewScriptTrackerWithRegistry(registry *parsers.Registry, options ...Option) *ScriptTracker {
	return &ScriptTracker{
		BasicTracker: NewBasicTracker(options...),
		registry:     registry,
	}
}

// RegisterParser registers a parser for a specific script type.
func (st *ScriptTracker) RegisterParser(scriptType string, parser parsers.Parser) {
	_ = st.registry.Register(parser)
}

// ParseAndTrack parses a script and sets up tracking for its executable lines.
//
// The synthetic package path ("synthetic/<testName>/<scriptName>") and meta
// file hash both include testName. Multi-seed or multi-run collectors that want
// pods to share metadata should pass a constant testName across seeds.
func (st *ScriptTracker) ParseAndTrack(scriptContent, scriptName, scriptType, testName string) error {
	return st.ParseAndTrackContext(context.Background(), scriptContent, scriptName, scriptType, testName)
}

// ParseAndTrackContext parses a script and sets up tracking for its executable lines.
//
// Like ParseAndTrack, testName is included in the synthetic package path and
// meta file hash; pass a constant testName across seeds to share metadata.
func (st *ScriptTracker) ParseAndTrackContext(ctx context.Context, scriptContent, scriptName, scriptType, testName string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	spanID, hasSpanID := SpanIDFromContext(ctx)

	parser, exists := st.registry.Get(scriptType)
	if !exists {
		return fmt.Errorf("no parser registered for script type: %s", scriptType)
	}

	// Parse the script to identify executable lines
	commands := parseScriptWithContext(ctx, parser, scriptContent)
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// Set up tracking for each executable line
	st.mu.Lock()
	defer st.mu.Unlock()

	key := fmt.Sprintf("%s:%s", testName, scriptName)
	if st.coverages[key] == nil {
		st.coverages[key] = &Coverage{
			ArtifactName:  scriptName,
			ExecutedLines: make(map[int]bool),
			Commands:      make(map[int]string),
			TestName:      testName,
		}
	}

	coverage := st.coverages[key]
	if hasSpanID {
		addCoverageSpanID(coverage, spanID)
	}
	coverage.Commands = commands
	coverage.TotalLines = len(commands)

	return nil
}

type contextParser interface {
	ParseScriptContext(context.Context, string) map[int]string
}

func parseScriptWithContext(ctx context.Context, parser parsers.Parser, content string) map[int]string {
	if p, ok := parser.(contextParser); ok {
		return p.ParseScriptContext(ctx, content)
	}
	return parser.ParseScript(content)
}

// RegisteredParsers returns information about all registered parsers.
func (st *ScriptTracker) RegisteredParsers() map[string][]string {
	return st.registry.RegisteredTypes()
}

// TrackExecution records that a specific line in a script was executed
func (st *ScriptTracker) TrackExecution(scriptName, testName string, lineNumber int) {
	st.TrackExecutionContext(context.Background(), scriptName, testName, lineNumber)
}

// TrackExecutionContext records that a specific line in a script was executed.
func (st *ScriptTracker) TrackExecutionContext(ctx context.Context, scriptName, testName string, lineNumber int) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}
	spanID, hasSpanID := SpanIDFromContext(ctx)
	key := fmt.Sprintf("%s:%s", testName, scriptName)

	st.mu.Lock()
	defer st.mu.Unlock()

	if coverage, exists := st.coverages[key]; exists {
		if hasSpanID {
			addCoverageSpanID(coverage, spanID)
		}
		coverage.ExecutedLines[lineNumber] = true
	}
}

// TrackExecutionStrict records that a specific line in a script was executed.
// Unlike TrackExecution, it returns an error when scriptName/testName is not
// registered or when lineNumber is not in the parsed command set.
func (st *ScriptTracker) TrackExecutionStrict(scriptName, testName string, lineNumber int) error {
	return st.TrackExecutionStrictContext(context.Background(), scriptName, testName, lineNumber)
}

// TrackExecutionStrictContext records that a specific line in a script was executed.
// Unlike TrackExecutionContext, it returns an error when ctx is done, when
// scriptName/testName is not registered, or when lineNumber is not in the parsed
// command set.
func (st *ScriptTracker) TrackExecutionStrictContext(ctx context.Context, scriptName, testName string, lineNumber int) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	spanID, hasSpanID := SpanIDFromContext(ctx)
	key := fmt.Sprintf("%s:%s", testName, scriptName)

	st.mu.Lock()
	defer st.mu.Unlock()

	coverage, exists := st.coverages[key]
	if !exists {
		return fmt.Errorf("unknown script %q for test %q", scriptName, testName)
	}
	if _, ok := coverage.Commands[lineNumber]; !ok {
		return fmt.Errorf("line %d is not a parsed command in %q (test %q)", lineNumber, scriptName, testName)
	}
	if hasSpanID {
		addCoverageSpanID(coverage, spanID)
	}
	coverage.ExecutedLines[lineNumber] = true
	return nil
}

// ParseXtrace parses bash -x output formatted with PS4='+:${LINENO}: ' and
// returns the traced 1-based line numbers in order of appearance. Lines that do
// not start with one or more '+' characters followed by ':<lineno>:' are ignored.
func ParseXtrace(r io.Reader) ([]int, error) {
	if r == nil {
		return nil, fmt.Errorf("parse xtrace: nil reader")
	}
	br := bufio.NewReader(r)
	var lines []int
	for {
		line, err := br.ReadString('\n')
		if len(line) > 0 {
			if lineNum, ok := parseXtraceLine(line); ok {
				lines = append(lines, lineNum)
			}
		}
		if err != nil {
			if err == io.EOF {
				return lines, nil
			}
			return lines, fmt.Errorf("parse xtrace: %w", err)
		}
	}
}

func parseXtraceLine(line string) (int, bool) {
	i := 0
	for i < len(line) && line[i] == '+' {
		i++
	}
	if i == 0 || i >= len(line) || line[i] != ':' {
		return 0, false
	}
	i++ // skip ':'
	start := i
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == start || i >= len(line) || line[i] != ':' {
		return 0, false
	}
	n, err := strconv.Atoi(line[start:i])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// TrackXtrace parses bash -x output formatted with PS4='+:${LINENO}: ' from r
// and records each traced line via TrackExecutionStrict. It returns an error if
// reading r fails, if scriptName/testName is unknown, or if any traced line is
// not in the parsed command set.
func (st *ScriptTracker) TrackXtrace(scriptName, testName string, r io.Reader) error {
	return st.TrackXtraceContext(context.Background(), scriptName, testName, r)
}

// TrackXtraceContext parses bash -x output formatted with PS4='+:${LINENO}: '
// from r and records each traced line via TrackExecutionStrictContext.
func (st *ScriptTracker) TrackXtraceContext(ctx context.Context, scriptName, testName string, r io.Reader) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	lines, err := ParseXtrace(r)
	if err != nil {
		return err
	}
	if len(lines) == 0 {
		key := fmt.Sprintf("%s:%s", testName, scriptName)
		st.mu.RLock()
		_, exists := st.coverages[key]
		st.mu.RUnlock()
		if !exists {
			return fmt.Errorf("unknown script %q for test %q", scriptName, testName)
		}
		return nil
	}
	for _, lineNum := range lines {
		if err := st.TrackExecutionStrictContext(ctx, scriptName, testName, lineNum); err != nil {
			return err
		}
	}
	return nil
}

// ShellScriptParser handles shell/bash scripts
type ShellScriptParser struct{}

func (p *ShellScriptParser) Name() string {
	return "shell"
}

func (p *ShellScriptParser) Extensions() []string {
	return []string{".sh", ".bash"}
}

func (p *ShellScriptParser) Description() string {
	return "Parser for shell and bash scripts"
}

func (p *ShellScriptParser) ParseScript(content string) map[int]string {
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

func (p *ShellScriptParser) IsExecutable(line string) bool {
	// Skip empty lines and comments
	if line == "" || strings.HasPrefix(line, "#") {
		return false
	}

	// Basic patterns for shell commands
	patterns := []string{
		`^:(\s|$|;)`,                     // POSIX : builtin (no-op / parameter expansion)
		`^[a-zA-Z_][a-zA-Z0-9_]*\s*=`,    // Variable assignment
		`^[a-zA-Z_][a-zA-Z0-9_./\-]*\s+`, // Command with arguments
		`^[a-zA-Z_][a-zA-Z0-9_./\-]*$`,   // Simple command
		`^if\s+`,                         // if statement
		`^for\s+`,                        // for loop
		`^while\s+`,                      // while loop
		`^case\s+`,                       // case statement
		`^function\s+`,                   // function definition
		`^\(\(`,                          // arithmetic command
		`^\[\[\s+`,                       // bash test construct
		`^\[\s+`,                         // test construct
	}

	for _, pattern := range patterns {
		if matched, _ := regexp.MatchString(pattern, line); matched {
			return true
		}
	}

	return false
}

// ScriptTestParser handles Go scripttest format
type ScriptTestParser struct{}

func (p *ScriptTestParser) Name() string {
	return "scripttest"
}

func (p *ScriptTestParser) Extensions() []string {
	return []string{".txtar", ".txt"}
}

func (p *ScriptTestParser) Description() string {
	return "Parser for Go scripttest format files"
}

func (p *ScriptTestParser) ParseScript(content string) map[int]string {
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

func (p *ScriptTestParser) IsExecutable(line string) bool {
	// Skip empty lines and comments
	if line == "" || strings.HasPrefix(line, "#") {
		return false
	}

	// Scripttest command patterns
	patterns := []string{
		`^exec\s+`,       // exec command
		`^!\s*exec\s+`,   // negated exec command
		`^go\s+`,         // go command
		`^cd\s+`,         // cd command
		`^mkdir\s+`,      // mkdir command
		`^cp\s+`,         // cp command
		`^rm\s+`,         // rm command
		`^echo\s+`,       // echo command
		`^cat\s+`,        // cat command
		`^grep\s+`,       // grep command
		`^exists\s+`,     // exists command
		`^!\s*exists\s+`, // negated exists command
		`^cmp\s+`,        // cmp command
		`^!\s*cmp\s+`,    // negated cmp command
		`^skip\s+`,       // skip command
		`^stop\s+`,       // stop command
		`^env\s+`,        // env command
		`^unenv\s+`,      // unenv command
	}

	for _, pattern := range patterns {
		if matched, _ := regexp.MatchString(pattern, line); matched {
			return true
		}
	}

	return false
}

// Enhanced options for script tracking

// WithTestName sets a default test name for the tracker
func WithTestName(testName string) Option {
	return func(t *BasicTracker) {
		// Store test name in labels for easy access
		if t.labels == nil {
			t.labels = make(map[string]string)
		}
		t.labels["test_name"] = testName
	}
}

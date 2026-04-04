package synthetic

import (
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/tmc/covutil/synthetic/parsers"
	"github.com/tmc/covutil/synthetic/parsers/plugin"
)

// JavaScriptCoverageProvider is an interface for JavaScript coverage collection
// This allows us to decouple from the chromedp implementation
type JavaScriptCoverageProvider interface {
	CollectCoverage(url string) ([]JavaScriptCoverageResult, error)
	CollectCoverageFromHTML(htmlContent string) ([]JavaScriptCoverageResult, error)
}

// SnapshotCoverageProvider extends JavaScriptCoverageProvider with support for
// differential coverage snapshots. Providers that implement this interface can
// collect coverage incrementally across multiple interactions with a page.
//
// Use type assertion to check if a provider supports snapshots:
//
//	if sp, ok := provider.(SnapshotCoverageProvider); ok {
//	    sp.StartCoverage()
//	    // ... interact with the page ...
//	    results, _ := sp.TakeSnapshot("after-login")
//	}
type SnapshotCoverageProvider interface {
	JavaScriptCoverageProvider

	// StartCoverage begins coverage collection. Must be called before TakeSnapshot.
	StartCoverage() error

	// TakeSnapshot captures the current coverage state without stopping collection.
	// The name identifies this snapshot for later delta computation.
	TakeSnapshot(name string) ([]JavaScriptCoverageResult, error)

	// StopCoverage stops collection and returns final cumulative coverage.
	StopCoverage() ([]JavaScriptCoverageResult, error)

	// ComputeDelta returns coverage that was added between two named snapshots.
	ComputeDelta(before, after string) ([]JavaScriptCoverageResult, error)
}

// JavaScriptCoverageResult represents coverage data for a JavaScript file
type JavaScriptCoverageResult struct {
	URL        string
	SourceFile string
	Coverage   map[int]bool   // line number -> executed
	LineCounts map[int]int64  // line number -> execution count (optional, higher fidelity)
	Source     map[int]string // line number -> source code
	Functions  []FunctionCoverage
	Type       string // "javascript" or "css"
	Rules      []RuleCoverage
}

// GetCoveragePercentage calculates the coverage percentage
func (r *JavaScriptCoverageResult) GetCoveragePercentage() float64 {
	if len(r.Source) == 0 {
		return 0.0
	}

	executed := 0
	for _, isExecuted := range r.Coverage {
		if isExecuted {
			executed++
		}
	}

	// Count non-empty lines as executable
	executable := 0
	for _, line := range r.Source {
		if strings.TrimSpace(line) != "" {
			executable++
		}
	}

	if executable == 0 {
		return 100.0
	}

	return float64(executed) / float64(executable) * 100.0
}

// FunctionCoverage represents coverage for a JavaScript function
type FunctionCoverage struct {
	Name      string
	StartLine int
	EndLine   int
	StartCol  int
	EndCol    int
	Count     int64
	Executed  bool
}

// RuleCoverage represents coverage for a CSS rule
type RuleCoverage struct {
	Selector  string
	StartLine int
	EndLine   int
	StartCol  int
	EndCol    int
	Used      bool
}

// JavaScriptTracker provides coverage tracking for JavaScript files
type JavaScriptTracker struct {
	*BasicTracker
	provider  JavaScriptCoverageProvider
	mu        sync.RWMutex
	results   map[string]*JavaScriptCoverageResult
	snapshots map[string][]JavaScriptCoverageResult
	testName  string
}

// NewJavaScriptTracker creates a new JavaScript coverage tracker
// It will attempt to use the chromedp parser if available
func NewJavaScriptTracker(options ...Option) *JavaScriptTracker {
	basicTracker := NewBasicTracker(options...)

	tracker := &JavaScriptTracker{
		BasicTracker: basicTracker,
		results:      make(map[string]*JavaScriptCoverageResult),
		snapshots:    make(map[string][]JavaScriptCoverageResult),
		testName:     "javascript",
	}

	// Extract test name from labels if provided
	if testName, ok := basicTracker.labels["test"]; ok {
		tracker.testName = testName
	}

	// Try to find a JavaScript coverage provider
	// First check if chromedp parser is available via plugin
	if parser, ok := parsers.Get("chromedp"); ok {
		// If the parser implements JavaScriptCoverageProvider, use it
		if provider, ok := parser.(JavaScriptCoverageProvider); ok {
			tracker.provider = provider
		}
	}

	return tracker
}

// SetProvider allows setting a custom JavaScript coverage provider
func (t *JavaScriptTracker) SetProvider(provider JavaScriptCoverageProvider) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.provider = provider
}

// CollectFromURL navigates to a URL and collects JavaScript coverage
func (t *JavaScriptTracker) CollectFromURL(url string) error {
	if t.provider == nil {
		// Try to load chromedp plugin if not already loaded
		_ = plugin.Load("chromedp-parser.so")

		// Check again
		if parser, ok := parsers.Get("chromedp"); ok {
			if provider, ok := parser.(JavaScriptCoverageProvider); ok {
				t.provider = provider
			}
		}

		if t.provider == nil {
			return errors.New("no JavaScript coverage provider available - install chromedp-parser plugin")
		}
	}

	results, err := t.provider.CollectCoverage(url)
	if err != nil {
		return fmt.Errorf("failed to collect coverage from %s: %w", url, err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	t.storeResults(results)
	return nil
}

// CollectFromHTML collects coverage from inline JavaScript in HTML content
func (t *JavaScriptTracker) CollectFromHTML(htmlContent string) error {
	if t.provider == nil {
		return errors.New("no JavaScript coverage provider available")
	}

	results, err := t.provider.CollectCoverageFromHTML(htmlContent)
	if err != nil {
		return fmt.Errorf("failed to collect coverage from HTML: %w", err)
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	t.storeResults(results)
	return nil
}

// StartCoverage begins snapshot-based coverage collection. Returns an error
// if the provider does not support snapshots.
func (t *JavaScriptTracker) StartCoverage() error {
	sp, ok := t.provider.(SnapshotCoverageProvider)
	if !ok {
		return errors.New("provider does not support snapshot-based coverage")
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshots = make(map[string][]JavaScriptCoverageResult)
	return sp.StartCoverage()
}

// TakeSnapshot captures current coverage state with the given name.
func (t *JavaScriptTracker) TakeSnapshot(name string) ([]JavaScriptCoverageResult, error) {
	sp, ok := t.provider.(SnapshotCoverageProvider)
	if !ok {
		return nil, errors.New("provider does not support snapshot-based coverage")
	}
	results, err := sp.TakeSnapshot(name)
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.snapshots[name] = results
	t.storeResults(results)
	return results, nil
}

// StopCoverage stops snapshot-based collection and returns final coverage.
func (t *JavaScriptTracker) StopCoverage() ([]JavaScriptCoverageResult, error) {
	sp, ok := t.provider.(SnapshotCoverageProvider)
	if !ok {
		return nil, errors.New("provider does not support snapshot-based coverage")
	}
	results, err := sp.StopCoverage()
	if err != nil {
		return nil, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.storeResults(results)
	return results, nil
}

// ComputeDelta returns coverage added between two named snapshots.
func (t *JavaScriptTracker) ComputeDelta(before, after string) ([]JavaScriptCoverageResult, error) {
	sp, ok := t.provider.(SnapshotCoverageProvider)
	if !ok {
		return nil, errors.New("provider does not support snapshot-based coverage")
	}
	return sp.ComputeDelta(before, after)
}

// storeResults converts JavaScriptCoverageResults into the tracker's internal
// Coverage format. Caller must hold t.mu.
func (t *JavaScriptTracker) storeResults(results []JavaScriptCoverageResult) {
	for _, result := range results {
		jsResult := result
		t.results[result.SourceFile] = &jsResult

		coverage := &Coverage{
			ArtifactName:  result.SourceFile,
			TotalLines:    len(result.Source),
			ExecutedLines: result.Coverage,
			LineCounts:    result.LineCounts,
			Commands:      make(map[int]string),
			TestName:      t.testName,
			Timestamp:     time.Now(),
		}
		for lineNum, sourceCode := range result.Source {
			if strings.TrimSpace(sourceCode) != "" {
				coverage.Commands[lineNum] = sourceCode
			}
		}
		key := fmt.Sprintf("%s:%s", t.testName, result.SourceFile)
		t.coverages[key] = coverage
	}
}

// GetJavaScriptResults returns the collected JavaScript coverage results
func (t *JavaScriptTracker) GetJavaScriptResults() map[string]*JavaScriptCoverageResult {
	t.mu.RLock()
	defer t.mu.RUnlock()

	results := make(map[string]*JavaScriptCoverageResult)
	for k, v := range t.results {
		results[k] = v
	}
	return results
}

// GetDetailedReport returns a detailed coverage report including function-level coverage
func (t *JavaScriptTracker) GetDetailedReport() string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var report strings.Builder
	report.WriteString("JavaScript Coverage Report\n")
	report.WriteString("==========================\n\n")

	totalFiles := len(t.results)
	if totalFiles == 0 {
		report.WriteString("No JavaScript coverage data collected.\n")
		return report.String()
	}

	var totalLines, executedLines int

	for filename, result := range t.results {
		report.WriteString(fmt.Sprintf("File: %s\n", filename))
		report.WriteString(fmt.Sprintf("URL: %s\n", result.URL))

		fileLines := len(result.Source)
		fileExecuted := 0
		for _, executed := range result.Coverage {
			if executed {
				fileExecuted++
			}
		}

		coverage := GetCoveragePercentage(result)
		report.WriteString(fmt.Sprintf("Coverage: %.2f%% (%d/%d lines)\n", coverage, fileExecuted, fileLines))

		// Function coverage
		if len(result.Functions) > 0 {
			report.WriteString("\nFunctions:\n")
			for _, fn := range result.Functions {
				status := "not executed"
				if fn.Executed {
					status = fmt.Sprintf("executed %d times", fn.Count)
				}
				report.WriteString(fmt.Sprintf("  - %s: %s\n", fn.Name, status))
			}
		}

		report.WriteString("\n")

		totalLines += fileLines
		executedLines += fileExecuted
	}

	// Overall summary
	overallCoverage := float64(0)
	if totalLines > 0 {
		overallCoverage = float64(executedLines) / float64(totalLines) * 100
	}

	report.WriteString(fmt.Sprintf("\nOverall Coverage: %.2f%% (%d/%d lines across %d files)\n",
		overallCoverage, executedLines, totalLines, totalFiles))

	return report.String()
}

// ExportToCoverageProfile exports JavaScript coverage in Go coverage profile format
func (t *JavaScriptTracker) ExportToCoverageProfile() string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	var profiles []string

	for _, result := range t.results {
		profile := ToCoverageProfile(result)
		if profile != "" {
			profiles = append(profiles, profile)
		}
	}

	return strings.Join(profiles, "\n")
}

// GetCoveragePercentage calculates the coverage percentage for a result
func GetCoveragePercentage(r *JavaScriptCoverageResult) float64 {
	if len(r.Source) == 0 {
		return 0.0
	}

	executed := 0
	for _, isExecuted := range r.Coverage {
		if isExecuted {
			executed++
		}
	}

	// Count non-empty lines as executable
	executable := 0
	for _, line := range r.Source {
		if strings.TrimSpace(line) != "" {
			executable++
		}
	}

	if executable == 0 {
		return 100.0
	}

	return float64(executed) / float64(executable) * 100.0
}

// ToCoverageProfile converts JavaScriptCoverageResult to Go coverage profile format.
// When FunctionCoverage data is available, it generates entries using real function
// boundaries rather than per-line synthetic functions. This produces better lcov
// output with proper FN/FNDA entries.
func ToCoverageProfile(r *JavaScriptCoverageResult) string {
	var lines []string

	// If we have function-level coverage, generate entries per function span.
	if len(r.Functions) > 0 {
		sort.Slice(r.Functions, func(i, j int) bool {
			return r.Functions[i].StartLine < r.Functions[j].StartLine
		})
		for _, fn := range r.Functions {
			count := int64(0)
			if fn.Executed {
				count = fn.Count
				if count == 0 {
					count = 1
				}
			}
			// Format: filename:startLine.startCol,endLine.endCol numStmt count
			numStmt := fn.EndLine - fn.StartLine + 1
			if numStmt < 1 {
				numStmt = 1
			}
			lines = append(lines, fmt.Sprintf("%s:%d.%d,%d.%d %d %d",
				r.SourceFile, fn.StartLine, fn.StartCol, fn.EndLine, fn.EndCol, numStmt, count))
		}
		return strings.Join(lines, "\n")
	}

	// Fall back to per-line entries when no function data is available.
	lineNums := make([]int, 0, len(r.Coverage))
	for line := range r.Coverage {
		lineNums = append(lineNums, line)
	}
	sort.Ints(lineNums)

	for _, line := range lineNums {
		count := int64(0)
		if r.LineCounts != nil {
			if c, ok := r.LineCounts[line]; ok {
				count = c
			}
		} else if r.Coverage[line] {
			count = 1
		}
		if count > 0 {
			lines = append(lines, fmt.Sprintf("%s:%d.1,%d.1000 1 %d", r.SourceFile, line, line, count))
		}
	}

	return strings.Join(lines, "\n")
}

// TryLoadChromedpPlugin attempts to load the chromedp parser plugin
// This is a convenience function that can be called at package initialization
func TryLoadChromedpPlugin() {
	pluginPaths := []string{
		"chromedp-parser.so",
		"./chromedp-parser.so",
		"/usr/local/lib/covutil/chromedp-parser.so",
		"/usr/lib/covutil/chromedp-parser.so",
	}

	for _, path := range pluginPaths {
		if err := plugin.Load(path); err == nil {
			log.Printf("Successfully loaded chromedp parser plugin from %s", path)
			return
		}
	}
}

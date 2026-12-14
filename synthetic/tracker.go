// Package synthetic provides functionality for generating synthetic coverage data
// for non-Go artifacts such as scripts, configuration files, and other resources.
package synthetic

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tmc/covutil"
)

// ErrNotImplemented reports functionality that has not been implemented.
var ErrNotImplemented = errors.New("not implemented")

type spanIDKey struct{}

// WithSpanID returns a context carrying spanID for synthetic coverage labels.
func WithSpanID(ctx context.Context, spanID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, spanIDKey{}, spanID)
}

// SpanIDFromContext returns the synthetic coverage span id from ctx.
func SpanIDFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	spanID, ok := ctx.Value(spanIDKey{}).(string)
	if !ok || spanID == "" {
		return "", false
	}
	return spanID, true
}

// Tracker defines the interface for tracking coverage of non-Go artifacts
type Tracker interface {
	// Track records whether a specific location in an artifact was executed
	Track(artifact, location string, executed bool)

	// GeneratePod creates a covutil.Pod containing the synthetic coverage data
	GeneratePod() (*covutil.Pod, error)

	// GenerateProfile creates a coverage profile in the specified format
	GenerateProfile(format string) ([]byte, error)

	// GetReport returns a human-readable coverage report
	GetReport() string

	// Reset clears all tracked coverage data
	Reset()
}

// Coverage represents coverage information for a single artifact
type Coverage struct {
	ArtifactName  string
	TotalLines    int
	ExecutedLines map[int]bool   // line → executed (for backward compat)
	LineCounts    map[int]int64  // line → execution count (optional, takes precedence)
	Commands      map[int]string // line → source text
	TestName      string
	Timestamp     time.Time
	SpanIDs       map[string]bool
}

// BasicTracker provides a simple implementation of the Tracker interface
type BasicTracker struct {
	mu        sync.RWMutex
	coverages map[string]*Coverage
	enabled   bool
	labels    map[string]string
	mode      covutil.CounterMode
}

// NewBasicTracker creates a new BasicTracker instance
func NewBasicTracker(options ...Option) *BasicTracker {
	t := &BasicTracker{
		coverages: make(map[string]*Coverage),
		enabled:   true,
		labels:    make(map[string]string),
	}

	for _, opt := range options {
		opt(t)
	}

	return t
}

// Option defines configuration options for trackers
type Option func(*BasicTracker)

// WithLabels sets custom labels for the tracker
func WithLabels(labels map[string]string) Option {
	return func(t *BasicTracker) {
		for k, v := range labels {
			t.labels[k] = v
		}
	}
}

// WithEnabled controls whether tracking is enabled
func WithEnabled(enabled bool) Option {
	return func(t *BasicTracker) {
		t.enabled = enabled
	}
}

// WithCounterMode configures the coverage counter mode (such as covutil.ModeSet,
// covutil.ModeCount, or covutil.ModeAtomic) used when generating pods and text
// profiles. The zero value defaults to covutil.ModeSet.
func WithCounterMode(mode covutil.CounterMode) Option {
	return func(t *BasicTracker) {
		t.mode = mode
	}
}

// SetCounterMode sets the coverage counter mode used by GeneratePod and
// GenerateProfile. Passing the zero value (covutil.ModeInvalid) resets the mode
// to the default covutil.ModeSet.
func (t *BasicTracker) SetCounterMode(mode covutil.CounterMode) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.mode = mode
}

func (t *BasicTracker) effectiveMode() covutil.CounterMode {
	if t.mode == covutil.ModeInvalid {
		return covutil.ModeSet
	}
	return t.mode
}

func validateCounterMode(mode covutil.CounterMode) error {
	switch mode {
	case covutil.ModeSet, covutil.ModeCount, covutil.ModeAtomic:
		return nil
	default:
		return fmt.Errorf("unsupported counter mode: %v", mode)
	}
}

// Track records coverage information for a specific artifact location
func (t *BasicTracker) Track(artifact, location string, executed bool) {
	t.TrackContext(context.Background(), artifact, location, executed)
}

// TrackContext records coverage information for a specific artifact location.
func (t *BasicTracker) TrackContext(ctx context.Context, artifact, location string, executed bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}
	spanID, hasSpanID := SpanIDFromContext(ctx)
	if !t.enabled {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	key := fmt.Sprintf("%s:%s", t.getTestName(artifact), artifact)
	if t.coverages[key] == nil {
		t.coverages[key] = &Coverage{
			ArtifactName:  artifact,
			ExecutedLines: make(map[int]bool),
			Commands:      make(map[int]string),
			TestName:      t.getTestName(artifact),
			Timestamp:     time.Now(),
		}
	}

	coverage := t.coverages[key]
	if hasSpanID {
		addCoverageSpanID(coverage, spanID)
	}

	// Parse location as line number (simple implementation)
	var lineNum int
	fmt.Sscanf(location, "%d", &lineNum)
	if lineNum > 0 {
		if executed {
			coverage.ExecutedLines[lineNum] = true
		}
		// Store the command/content for this line
		if cmd, exists := coverage.Commands[lineNum]; !exists || cmd == "" {
			coverage.Commands[lineNum] = location
		}
	}
}

// GeneratePod creates a covutil.Pod with synthetic coverage data
func (t *BasicTracker) GeneratePod() (*covutil.Pod, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if len(t.coverages) == 0 {
		return nil, fmt.Errorf("no coverage data to generate")
	}

	// Create synthetic package metadata in deterministic order.
	keys := t.sortedCoverageKeys()
	packages := make([]covutil.PackageMeta, 0, len(keys))
	counters := make(map[covutil.PkgFuncKey][]uint32)
	spanIDs := make(map[string]bool)

	for _, covKey := range keys {
		coverage := t.coverages[covKey]
		for spanID := range coverage.SpanIDs {
			spanIDs[spanID] = true
		}
		pkgPath := fmt.Sprintf("synthetic/%s/%s", coverage.TestName, coverage.ArtifactName)

		// Create functions for each command line in ascending line order.
		lineNums := sortedLineNumbers(coverage.Commands)
		functions := make([]covutil.FuncDesc, 0, len(lineNums))
		for _, lineNum := range lineNums {
			command := coverage.Commands[lineNum]
			funcName := fmt.Sprintf("line_%d", lineNum)

			// Create a single coverable unit for this line
			units := []covutil.CoverableUnit{
				{
					StartLine: uint32(lineNum),
					StartCol:  1,
					EndLine:   uint32(lineNum),
					EndCol:    uint32(len(command) + 1),
					NumStmt:   1,
				},
			}

			funcDesc := covutil.FuncDesc{
				FuncName: funcName,
				SrcFile:  coverage.ArtifactName,
				Units:    units,
			}
			functions = append(functions, funcDesc)

			// Create counter for this function
			key := covutil.PkgFuncKey{
				PkgPath:  pkgPath,
				FuncName: funcName,
			}

			// Use LineCounts if available, otherwise fall back to ExecutedLines.
			counterValue := uint32(0)
			if coverage.LineCounts != nil {
				if count, ok := coverage.LineCounts[lineNum]; ok && count > 0 {
					counterValue = uint32(count)
				}
			} else if coverage.ExecutedLines[lineNum] {
				counterValue = 1
			}
			counters[key] = []uint32{counterValue}
		}

		// Create package metadata
		pkgMeta := covutil.PackageMeta{
			Path:      pkgPath,
			Functions: functions,
		}
		packages = append(packages, pkgMeta)
	}

	mode := t.effectiveMode()
	if err := validateCounterMode(mode); err != nil {
		return nil, err
	}

	// Generate a deterministic hash for the meta file over the artifact universe.
	fileHash := t.generateMetaFileHash()

	// Create the meta file
	metaFile := covutil.MetaFile{
		FilePath:    "synthetic_coverage",
		FileHash:    fileHash,
		Mode:        mode,
		Granularity: covutil.GranularityBlock,
		Packages:    packages,
	}

	// Create the profile
	profile := &covutil.Profile{
		Meta:     metaFile,
		Counters: counters,
		Args: map[string]string{
			"SYNTHETIC": "true",
			"TYPE":      "generic",
		},
	}

	// Merge custom labels
	labels := map[string]string{
		"type":      "synthetic",
		"generator": "basic-tracker",
	}
	for k, v := range t.labels {
		labels[k] = v
	}
	addSpanLabels(labels, spanIDs)

	// Create the pod
	pod := &covutil.Pod{
		ID:        fmt.Sprintf("synthetic-%d", time.Now().UnixNano()),
		Profile:   profile,
		Labels:    labels,
		Timestamp: time.Now(),
	}

	return pod, nil
}

func addSpanLabels(labels map[string]string, spanIDs map[string]bool) {
	switch len(spanIDs) {
	case 0:
		return
	case 1:
		for spanID := range spanIDs {
			labels["span_id"] = spanID
		}
	default:
		labels["span_id_count"] = strconv.Itoa(len(spanIDs))
	}
}

func addCoverageSpanID(coverage *Coverage, spanID string) {
	if coverage == nil || spanID == "" {
		return
	}
	if coverage.SpanIDs == nil {
		coverage.SpanIDs = make(map[string]bool)
	}
	coverage.SpanIDs[spanID] = true
}

// GenerateProfile creates a coverage profile in the specified format
func (t *BasicTracker) GenerateProfile(format string) ([]byte, error) {
	switch format {
	case "text", "profile":
		return t.generateTextProfile()
	case "json":
		return t.generateJSONProfile()
	default:
		return nil, fmt.Errorf("unsupported format: %s", format)
	}
}

// GetReport returns a human-readable coverage report
func (t *BasicTracker) GetReport() string {
	t.mu.RLock()
	defer t.mu.RUnlock()

	if len(t.coverages) == 0 {
		return "No coverage data collected"
	}

	report := "=== Synthetic Coverage Report ===\n\n"

	totalCommands := 0
	totalExecuted := 0

	// Sort coverages by key for deterministic output.
	for _, key := range t.sortedCoverageKeys() {
		coverage := t.coverages[key]
		commandCount := len(coverage.Commands)
		executedCount := len(coverage.ExecutedLines)

		totalCommands += commandCount
		totalExecuted += executedCount

		percentage := float64(0)
		if commandCount > 0 {
			percentage = float64(executedCount) / float64(commandCount) * 100
		}

		report += fmt.Sprintf("Artifact: %s (Test: %s)\n", coverage.ArtifactName, coverage.TestName)
		report += fmt.Sprintf("  Commands: %d total, %d executed (%.1f%%)\n",
			commandCount, executedCount, percentage)
		report += "\n"
	}

	// Overall summary
	overallPercentage := float64(0)
	if totalCommands > 0 {
		overallPercentage = float64(totalExecuted) / float64(totalCommands) * 100
	}

	report += fmt.Sprintf("Overall: %d/%d commands executed (%.1f%%)\n",
		totalExecuted, totalCommands, overallPercentage)

	return report
}

// Reset clears all tracked coverage data
func (t *BasicTracker) Reset() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.coverages = make(map[string]*Coverage)
}

// Helper methods

func (t *BasicTracker) getTestName(artifact string) string {
	// Simple heuristic - could be made configurable
	return "synthetic-test"
}

func (t *BasicTracker) sortedCoverageKeys() []string {
	keys := make([]string, 0, len(t.coverages))
	for key := range t.coverages {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func sortedLineNumbers(commands map[int]string) []int {
	lines := make([]int, 0, len(commands))
	for lineNum := range commands {
		lines = append(lines, lineNum)
	}
	sort.Ints(lines)
	return lines
}

func writeHashString(w io.Writer, s string) {
	var lenBuf [20]byte
	_, _ = w.Write(strconv.AppendInt(lenBuf[:0], int64(len(s)), 10))
	_, _ = w.Write([]byte{':'})
	_, _ = io.WriteString(w, s)
	_, _ = w.Write([]byte{0})
}

func (t *BasicTracker) generateMetaFileHash() [16]byte {
	h := fnv.New128()

	// Domain separator for synthetic coverage metadata.
	// Keep ModeSet identical to the historical hash; fold non-default
	// counter modes into the hash so pods with different modes never
	// collide on MetaFile.FileHash.
	_, _ = h.Write([]byte("SYNTHETIC_COVERAGE\x00"))
	if mode := t.effectiveMode(); mode != covutil.ModeSet {
		writeHashString(h, "mode:"+mode.String())
	}

	// Hash the structural artifact universe (not timestamps or hit counts)
	// in deterministic sorted order so independent runs over the same
	// artifacts produce matching MetaFile hashes.
	var numBuf [20]byte
	for _, key := range t.sortedCoverageKeys() {
		coverage := t.coverages[key]
		writeHashString(h, coverage.ArtifactName)
		writeHashString(h, coverage.TestName)
		for _, lineNum := range sortedLineNumbers(coverage.Commands) {
			_, _ = h.Write(strconv.AppendInt(numBuf[:0], int64(lineNum), 10))
			_, _ = h.Write([]byte{':'})
			writeHashString(h, coverage.Commands[lineNum])
		}
		_, _ = h.Write([]byte{0})
	}

	var hash [16]byte
	copy(hash[:], h.Sum(nil))
	return hash
}

func (t *BasicTracker) generateTextProfile() ([]byte, error) {
	t.mu.RLock()
	defer t.mu.RUnlock()

	mode := t.effectiveMode()
	if err := validateCounterMode(mode); err != nil {
		return nil, err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "mode: %s\n", mode.String())

	for _, key := range t.sortedCoverageKeys() {
		coverage := t.coverages[key]
		filePath := fmt.Sprintf("synthetic://%s/%s", coverage.TestName, coverage.ArtifactName)
		for _, lineNum := range sortedLineNumbers(coverage.Commands) {
			command := coverage.Commands[lineNum]
			count := 0
			if coverage.LineCounts != nil {
				if c, ok := coverage.LineCounts[lineNum]; ok {
					count = int(c)
				}
			} else if coverage.ExecutedLines[lineNum] {
				count = 1
			}

			// Format: file:startLine.startCol,endLine.endCol numStmt count
			fmt.Fprintf(&b, "%s:%d.1,%d.%d 1 %d\n",
				filePath, lineNum, lineNum, len(command)+1, count)
		}
	}

	return []byte(b.String()), nil
}

func (t *BasicTracker) generateJSONProfile() ([]byte, error) {
	return nil, fmt.Errorf("generate json profile: %w", ErrNotImplemented)
}

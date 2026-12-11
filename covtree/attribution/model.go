// Package attribution defines the canonical coverage attribution model.
//
// The model represents coverage as a graph of edges connecting coverable
// blocks to attributors (tests, script commands, or package runs) within
// snapshots. Blocks are the canonical data unit; lines are projections
// for display.
package attribution

// BlockKey identifies one coverable block by its source location.
type BlockKey struct {
	ImportPath          string
	File                string
	StartLine, StartCol uint32
	EndLine, EndCol     uint32
}

// AttributorKind classifies the source of attributed coverage.
type AttributorKind string

const (
	AttributorScriptCommand AttributorKind = "script-command"
	AttributorGoTest        AttributorKind = "go-test"
	AttributorPackageRun    AttributorKind = "package-run"
	AttributorFuzzTarget    AttributorKind = "fuzz-target"
	AttributorFuzzSeed      AttributorKind = "fuzz-seed"
)

// Attributor identifies the source of attributed coverage.
type Attributor struct {
	Kind    AttributorKind
	ID      string
	Display string
	Parent  string
}

// Edge attributes a block hit count to an attributor inside one snapshot.
type Edge struct {
	Block      BlockKey
	Attributor Attributor
	SnapshotID string
	Count      uint32
}

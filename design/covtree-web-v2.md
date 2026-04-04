# Design: covtree-web v2 — Differential Coverage & Script Attribution

## Problem

covtree-web displays Go package/function coverage trees from GOCOVERDIR pods.
It has no awareness of:

1. **Differential coverage** — comparing two coverage sets to show what changed.
2. **Scripttest attribution** — which `.txtar` script caused which Go code to execute.

These are needed for scripttest-driven development: write a test, see what it
exercises, identify gaps, iterate.

## Prerequisite: Fix Data Race

`WatchedWebServer.reloadCoverageData` does `ws.Tree = newTree` without
synchronization while API handlers read `s.Tree` concurrently. This must be
fixed before adding more mutable state.

**Fix**: Use `atomic.Pointer[ServerState]` where `ServerState` holds the tree,
optional baseline, and scripts map. All readers load the pointer atomically;
the watcher swaps it atomically.

```go
type ServerState struct {
    Tree     *CoverageTree
    Baseline *CoverageTree           // nil when no -baseline flag
    Scripts  map[string]*ScriptInfo  // nil when no -scripts flag
    Diff     *CoverageDiff           // recomputed on reload when Baseline != nil
}
```

## Phase 1: Diff View

### Data Model

```go
// covtree/diff.go

type CoverageDiff struct {
    Baseline *CoverageTree
    Current  *CoverageTree
    Packages map[string]*PackageDiff
    Summary  DiffSummary
}

type PackageDiff struct {
    ImportPath      string
    BaselineRate    float64
    CurrentRate     float64
    Delta           float64
    AddedLineCount  int   // lines covered now but not in baseline
    RemovedLineCount int  // lines covered in baseline but not now
    Functions       []*FunctionDiff
}

type FunctionDiff struct {
    Name         string
    BaselineRate float64
    CurrentRate  float64
    Delta        float64
}

type DiffSummary struct {
    BaselineCoverage  float64
    CurrentCoverage   float64
    Delta             float64
    PackagesImproved  int
    PackagesRegressed int
    PackagesUnchanged int
}

// Diff compares this tree against a baseline and returns the delta.
func (ct *CoverageTree) Diff(baseline *CoverageTree) *CoverageDiff
```

Key changes from the original proposal:
- `PackageDiff` uses `AddedLineCount`/`RemovedLineCount` (ints), not `[]LineDiff`.
  Line-level detail can be computed lazily per-package from `CoverableUnitNode` data.
- `Diff` is a method on `CoverageTree`, not a standalone function.
- No `LineDiff` or `CoverageBundle` types.

### CLI

```
covtree-web -i ./coverage -baseline ./baseline-cov
```

New flag: `-baseline dir` — baseline coverage directory for differential view.

### API

```
GET /api/diff?package={path}   — diff summary, or per-package detail when filtered
```

Single endpoint with optional `package` query param. Returns `DiffSummary` by
default, or `PackageDiff` when filtered. No separate summary/packages/package
endpoints.

### UI

Add a **Diff** tab next to the existing Coverage tab. Shows:
- Summary bar with overall delta and trend arrow.
- Package list sorted by delta (most improved/regressed first).
- Color coding: green = improved, red = regressed, gray = unchanged.
- Expandable to function level.
- No source code display — function-level coverage with file:line links that
  open in `$EDITOR` via custom protocol handler (e.g., `vscode://file/...`).

## Phase 2: Script Attribution (Whole-Script)

Each scripttest file produces one GOCOVERDIR. We attribute all coverage in that
directory to the script as a whole. No per-line command mapping yet.

### Correlation

Scripts are correlated with coverage via the `script_name` pod label, which
`CoverageEngine.loadCoverageFromDir` already sets (derived from the isolated
coverage directory name). The viewer matches script files with coverage pods
via this label.

Alternatively, `CoverageEngine` can write a JSON manifest mapping script names
to coverage directories. The label approach is simpler and sufficient for now.

### Data Model

```go
// ScriptInfo represents a loaded scripttest file with its coverage linkage.
type ScriptInfo struct {
    Name     string            // e.g., "test_login.txtar"
    Lines    []ScriptLine      // ordered by line number
    CoverDir string            // GOCOVERDIR path for this script's run
    Tree     *CoverageTree     // coverage loaded from CoverDir
    PodIDs   []string          // Pod IDs produced by this script
}

type ScriptLine struct {
    Number   int
    Text     string
    Kind     string  // "command", "comment", "condition", "file-header", "blank"
    Executed bool
}
```

No `GoPackages` field on `ScriptLine` — that's Phase 3 (per-command mapping).
No `CoverageBundle` — the web server composes tree, baseline, and scripts
directly via `ServerState`.

### CLI

```
covtree-web -i ./coverage -scripts ./testdata/*.txtar
```

New flag: `-scripts glob` — glob pattern for scripttest files to load.

### API

```
GET /api/scripts?name={name}   — list scripts, or detail for one script
```

Single endpoint. Without `name`, returns list of script names and summary stats.
With `name`, returns the script's lines and the packages it covers.

### UI

Add a **Scripts** tab. Shows:
- Sidebar list of scripts (like packages in the Coverage tab today).
- Each script expandable to show the packages it covers and their coverage rates.
- No center pane, no three-pane layout. This is 80% of the value for 20% of
  the work. Click a package to jump to it in the Coverage tab.

## Scope

This document covers only Phase 1 and Phase 2. Forward-looking work (per-command
mapping, three-pane UI, source display, keyboard navigation, lcov export) is
tracked separately in `covtree-web-future.md`.

## Dependencies

- `covtree` package (existing)
- `covutil.LoadCoverageSet` (existing)
- `scripttest.CoverageEngine` (existing, with `script_name` label)
- No new external dependencies

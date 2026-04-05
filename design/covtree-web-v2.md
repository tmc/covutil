# Design: covtree-web v2 — Differential Coverage & Script Attribution

**Status: Shipped** (2026-04-04)

Implementation landed on 2026-04-04. See test files for verification:
`covtree/diff_test.go`, `cmd/covtree-web/scripts_test.go`,
`cmd/covtree-web/integration_test.go`, `scripttest/commandhook_test.go`.

## Problem

covtree-web displays Go package/function coverage trees from GOCOVERDIR pods.
It has no awareness of:

1. **Differential coverage** — comparing two coverage sets to show what changed.
2. **Scripttest attribution** — which `.txtar` script caused which Go code to execute.

These are needed for scripttest-driven development: write a test, see what it
exercises, identify gaps, iterate.

## Prerequisite: Fix Data Race — Shipped

`WatchedWebServer.reloadCoverageData` did `ws.Tree = newTree` without
synchronization while API handlers read `s.Tree` concurrently.

**Fix**: `atomic.Pointer[ServerState]` where `ServerState` holds the tree,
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

## Phase 1: Diff View — Shipped

### Data Model (`covtree/diff.go`)

```go
type CoverageDiff struct {
    Baseline *CoverageTree
    Current  *CoverageTree
    Packages map[string]*PackageDiff
    Summary  DiffSummary
}

type PackageDiff struct {
    ImportPath       string          `json:"ImportPath"`
    BaselineRate     float64         `json:"BaselineRate"`
    CurrentRate      float64         `json:"CurrentRate"`
    Delta            float64         `json:"Delta"`
    AddedLineCount   int             `json:"AddedLineCount"`
    RemovedLineCount int             `json:"RemovedLineCount"`
    Functions        []*FunctionDiff `json:"Functions"`
}

type FunctionDiff struct {
    Name         string  `json:"Name"`
    BaselineRate float64 `json:"BaselineRate"`
    CurrentRate  float64 `json:"CurrentRate"`
    Delta        float64 `json:"Delta"`
}

type DiffSummary struct {
    BaselineCoverage  float64 `json:"BaselineCoverage"`
    CurrentCoverage   float64 `json:"CurrentCoverage"`
    Delta             float64 `json:"Delta"`
    PackagesImproved  int     `json:"PackagesImproved"`
    PackagesRegressed int     `json:"PackagesRegressed"`
    PackagesUnchanged int     `json:"PackagesUnchanged"`
}

func (ct *CoverageTree) Diff(baseline *CoverageTree) *CoverageDiff
```

### CLI

```
covtree-web -i ./coverage -baseline ./baseline-cov
```

### API

```
GET /api/diff                     — DiffSummary
GET /api/diff?detail=full         — summary + all PackageDiffs in one response
GET /api/diff?package={path}      — PackageDiff for one package
```

### UI

Diff tab with:
- Summary bar with overall delta.
- Package list sorted by |delta| (toggle to sort by name).
- Color coding: green = improved, red = regressed, gray = unchanged.
- Expandable to function level showing per-function delta and rates.

## Phase 2: Script Attribution — Shipped

### Correlation

Scripts correlated with coverage via `script_name` pod label set by
`CoverageEngine.loadCoverageFromDir`. Alternatively, per-script coverage
directories are loaded directly when `-script-coverage` is specified.

### Data Model (`cmd/covtree-web/scripts.go`)

```go
type ScriptInfo struct {
    Name     string       `json:"name"`
    Lines    []ScriptLine `json:"lines"`
    CoverDir string       `json:"cover_dir,omitempty"`
    Packages []string     `json:"packages"`
}

type ScriptLine struct {
    Number   int               `json:"number"`
    Text     string            `json:"text"`
    Kind     string            `json:"kind"`
    Executed bool              `json:"executed"`
    Coverage []PackageCoverage `json:"coverage,omitempty"` // per-command coverage
}

type PackageCoverage struct {
    ImportPath   string  `json:"import_path"`
    CoverageRate float64 `json:"coverage_rate"`
    CoveredLines int     `json:"covered_lines"`
    TotalLines   int     `json:"total_lines"`
}
```

### CLI

```
covtree-web -i ./coverage -scripts ./testdata/*.txtar -script-coverage ./cov-per-script
```

### API

```
GET /api/scripts                  — list of scripts with summary stats
GET /api/scripts?name={name}      — script detail with lines and per-command coverage
```

### UI

Scripts tab with:
- Sidebar list of scripts.
- Script detail showing classified lines (comment, command, condition, etc.).
- Per-command coverage badges on exec lines, expandable to show package detail.
- Package links that jump to the Coverage tab.

## Testing

- `covtree/diff_test.go` — unit tests for diff computation.
- `cmd/covtree-web/scripts_test.go` — unit tests for line classification and script loading.
- `cmd/covtree-web/integration_test.go` — httptest integration tests for all API endpoints.
- `scripttest/commandhook_test.go` — unit tests for per-command exec wrapping.

## Dependencies

- `covtree` package (existing)
- `covutil.LoadCoverageSet` (existing)
- `scripttest.CoverageEngine` (existing, with `script_name` label)
- No new external dependencies

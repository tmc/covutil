# Coverage Model

Status: design decisions settled, implementation planned (2026-04-05)

This document defines the canonical coverage attribution model shared by CLI,
web, and diff surfaces.

## Core decisions

- The canonical data unit is the coverage block.
- Source lines are a projection for display.
- Attribution data is represented as a shared graph in `covtree/attribution` (target package, not yet implemented).
- `covdiff` evolves in place and consumes the same underlying model.

## Canonical entities

```go
// BlockKey identifies one coverable block.
type BlockKey struct {
    ImportPath         string
    File               string
    StartLine, StartCol uint32
    EndLine, EndCol     uint32
}

type AttributorKind string

const (
    AttributorScriptCommand AttributorKind = "script-command"
    AttributorGoTest        AttributorKind = "go-test"
    AttributorPackageRun    AttributorKind = "package-run"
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
```

The important part is not the exact field list. The important part is that
every surface talks about the same three things:
- subject: the covered block
- attributor: the thing that caused it
- edge: the attributed hit count for a snapshot

## Stored facts vs derived views

Stored facts:
- block identity
- block hit count
- attributor identity
- snapshot identity

Derived views:
- function coverage
- package coverage
- diff summaries
- source coloring
- line annotations
- redundancy analysis

If a display says "line", that is a derived projection over one or more blocks.

## Line projection rules

Lines are display-only. Unless a surface explicitly says otherwise:

- a line is considered covered if any block touching that line is covered
- a displayed line count is the maximum count of any touching block

This matches the current source view behavior and avoids pretending that the
stored model is line-exact.

## Attribution semantics

### Aggregate snapshots

An aggregate snapshot stores coverage with no fine-grained attributor. It can
still populate package, function, source, and diff views.

### Scripttest command attribution

- only `exec` lines are attributors
- failing `exec` lines keep their coverage
- background process coverage is best-effort at teardown under file-based
  collection

### Unit-test attribution

Two fidelity tiers exist on purpose:

- Tier 1: isolated-run attribution from `covpertest`
- Tier 2: in-suite exact attribution from `covtestmain.Run(m)`

Both tiers write block-attribution data into the same model. The difference is
how exact the attribution is relative to a full suite run.

## Diff semantics

Diffing compares two snapshots over the same block model.

- package/function diffs are aggregates over block deltas
- source diffs are block deltas projected onto lines
- script/test attribution in diffs is block delta attribution filtered by
  attributor kind

`covdiff` should accept both current text profiles and future baseline/current
directory inputs, but it should not invent a second model for those inputs.

## API design rule

Collection-specific raw data may exist at the edges of the system, but shared
APIs should expose either:
- the canonical attribution graph
- summaries derived from that graph

This avoids field drift such as `PackageDelta` vs `Coverage`.

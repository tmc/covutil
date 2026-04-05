# Per-Command Coverage Snapshots

Status: Approach A shipped (2026-04-04). Approach B deferred.

This document covers scripttest command attribution: which `exec` line caused
which Go blocks to execute.

## Settled semantics

- Only `exec` lines produce coverage.
- Coverage from failing `exec` lines is kept.
- Background process coverage is best-effort under file-based collection and
  may only appear at teardown.
- The canonical stored unit is the coverage block. Package and line displays are
  projections.
- Collected data should flow into the shared attribution graph described in
  `design/coverage-model.md`.

## Problem

Scripttest scripts run instrumented Go binaries via `exec`. We want to
attribute coverage to individual script commands so CLI, web, and diff surfaces
can answer:

- which command exercised a package or function
- which command contributed hits to a block
- which command introduced new coverage in a diff

## Approach A: per-command GOCOVERDIR subdirectories

Approach A is the shipped mechanism.

Each `exec` line gets its own GOCOVERDIR subdirectory:

```
test-smoke-1234/
  cmd-0/
  cmd-1/
  cmd-2/
```

The `exec` wrapper temporarily points `GOCOVERDIR` at the command-specific
directory, runs the real command, then loads coverage from that directory.

### Current hook shape

The current implementation uses a single hook function plus a phase enum:

```go
type Phase int

const (
    PhaseBefore Phase = iota
    PhaseAfter
)

type CommandHook func(ctx context.Context, phase Phase, cmd string, exitCode int) error
```

This is the stable design direction. We do not need a separate
`BeforeCommand`/`AfterCommand` interface.

### Why this approach shipped first

- Works with unmodified binaries built with `-cover`
- No counter subtraction logic
- Naturally isolates short-lived `exec` commands
- Fits typical scripttest workloads

### Tradeoffs

Pros:
- Simple mental model: one command, one coverage directory
- Parallel-safe for command-local coverage output
- Easy to expose in web and CLI summaries

Cons:
- Duplicates metadata across command directories
- Long-running background processes do not flush immediately
- A single script line may still represent complex subprocess behavior

## User-visible semantics

### Successful `exec`

Coverage is attached to the corresponding command.

### Failing `exec`

Coverage is still attached to the command. This is intentional. Error paths are
real behavior and should remain visible.

### Background `exec ... &`

Immediate attribution is best-effort only. Under Approach A, coverage may not
exist until the process exits. If teardown produces coverage, it is attached at
teardown rather than pretending it was visible earlier.

## Surface projections

The stored fact is block attribution per command. Surfaces may project that as:

- package summaries for the Scripts tab
- function/package deltas in CLI or diff output
- line annotations in source views

Those projections must not claim stronger precision than the underlying model.

## CLI and web shape

The web surface already exposes per-command package summaries.

Planned CLI shape:

```
$ covtree attr -scripts=./testdata/*.txtar -script-coverage=./coverage
smoke.txtar:
  3  exec myapp login    -> auth, session
  5  exec myapp profile  -> auth, user
  7  exec myapp logout   -> auth
```

The important part is not the exact text format. The important part is that the
CLI derives its summaries from the same per-command block attribution as the
web surface.

## Deferred Approach B: in-process snapshots

Approach B remains deferred for long-running binaries.

The likely shape is:
- binary opts in explicitly
- runtime snapshots come from `runtime/coverage`
- the same shared attribution graph is populated

This is useful for background processes and long-lived servers, but it is not
required for the common short-lived `exec` case.

## Non-goal

Per-command collection does not try to erase the distinction between:
- source artifacts that are themselves covered code
- test artifacts that produce coverage of other code

See `design/artifact-coverage.md`.

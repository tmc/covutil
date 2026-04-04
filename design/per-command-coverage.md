# Per-Command Coverage Snapshots — Design Sketch

**Status: Phase 1 (Approach A) shipped** (2026-04-04). Phase 2 (web UI wiring)
shipped same day. Phase 3 (Approach B, in-process snapshots) deferred.

## Problem

Scripttest scripts run instrumented Go binaries via `exec` commands. We want to
attribute coverage to individual commands so the UI can show "this exec line
exercised these Go packages/functions." Today we only get per-script coverage
(one aggregate after the script finishes).

The core obstacle: Go coverage counters are in-process memory. GOCOVERDIR
files are only written when the binary exits (or when `runtime/coverage` APIs
are called explicitly). A script like:

    exec myapp serve &
    exec myapp client do-thing
    exec myapp client do-other-thing

produces coverage files only after each process terminates, and the background
`serve` process may not terminate within the script at all.

## Approach A: Binary-Restart Snapshots

Snapshot GOCOVERDIR before and after each `exec` command. Compute the delta.

### Mechanism

1. Add a `CommandHook` interface to `CoverageEngine`:

```go
type CommandHook interface {
    BeforeCommand(ctx context.Context, cmd string) error
    AfterCommand(ctx context.Context, cmd string, exitCode int) error
}
```

2. `BeforeCommand` records the set of covcounters.* files and their sizes
   (or checksums) in the script's GOCOVERDIR.

3. `AfterCommand` loads any new or changed covcounters.* files, computes the
   delta from the snapshot, and attaches it to the current `ScriptLine`.

4. The hook is injected into `rsc.io/script.Engine` via a custom `Cmd` wrapper
   around the `exec` condition — the wrapper calls BeforeCommand, delegates to
   the real exec, then calls AfterCommand.

### Tradeoffs

**Pros:**
- Works with any Go binary, no source changes needed.
- Uses only public GOCOVERDIR file format — no runtime/coverage dependency.
- Each short-lived `exec` naturally flushes on exit.

**Cons:**
- Background processes (`exec myapp &`) don't flush until killed. Coverage
  from long-running processes is invisible until script cleanup.
- Multiple concurrent execs (rare in scripttest but possible) produce
  interleaved counter files — attribution is ambiguous.
- File I/O per command: listing + reading GOCOVERDIR adds latency. For a
  script with 50 exec lines this is ~50 directory scans.
- Counter files accumulate across commands because the same meta hash is
  reused. Delta computation must track cumulative counters and subtract,
  not just look at "new files."

### Cumulative Counter Problem

Go's coverage format writes counters with monotonically increasing values
across multiple runs sharing the same GOCOVERDIR. If command A writes
counters [5, 0, 3] and command B writes [5, 2, 3], the delta for B is
[0, 2, 0]. This requires:

1. Before each command: load all current counter values into a snapshot map.
2. After each command: load again, subtract snapshot to get the delta.
3. Use `covutil.LoadCoverageSet()` for both loads — it handles pod format.

This is correct but expensive for large coverage sets. Mitigation: each
command gets its own GOCOVERDIR subdirectory (see variant below).

### Variant: Per-Command GOCOVERDIR Subdirectories

Instead of snapshotting, give each `exec` its own GOCOVERDIR:

```
test-myscript-1234/
  cmd-0-exec-myapp-serve/    # GOCOVERDIR for command 0
  cmd-1-exec-myapp-client/   # GOCOVERDIR for command 1
  ...
```

The wrapper sets `GOCOVERDIR` to the per-command directory before exec and
restores it after. Each directory contains only that command's coverage.

**Pros:** No delta computation, no cumulative counter problem, trivially
parallel-safe.

**Cons:** Each binary writes its own covmeta.* — duplicated across commands.
For a script with N execs of the same binary, that's N copies of the same
metadata file (~100KB each for large programs). Acceptable for typical scripts
(5-20 commands), problematic at scale.

## Approach B: In-Process Counter Reads (runtime/coverage)

Use Go 1.22+ `runtime/coverage` APIs to read counters without process exit.

### Mechanism

1. Instrument the binary under test to expose a coverage-snapshot endpoint.
   This could be:
   - An HTTP handler (`/debug/coverage/snapshot`) that calls
     `runtime/coverage.WriteCounters(w)` and `runtime/coverage.WriteMeta(w)`.
   - A signal handler (e.g., SIGUSR1) that writes to a well-known path.
   - An RPC method if the binary already has an RPC server.

2. The `CommandHook.AfterCommand` implementation hits the snapshot endpoint
   instead of scanning GOCOVERDIR files.

3. `runtime/coverage.ClearCounters()` can optionally reset between commands
   to get true per-command deltas without subtraction.

### Tradeoffs

**Pros:**
- No file I/O overhead — counters are read from process memory.
- Works for long-running/background processes (the key advantage).
- `ClearCounters()` eliminates the cumulative counter problem entirely.
- Snapshot is instantaneous — no race with concurrent writes.

**Cons:**
- Requires modifying the binary under test. Every binary that wants per-command
  coverage must import a snapshot mechanism. This is invasive.
- `runtime/coverage` APIs require the binary to be built with `-cover`. Already
  true for our use case (BuildInstrumented), but the snapshot endpoint must also
  be compiled in.
- Signal-based approach doesn't work on Windows.
- HTTP endpoint adds a dependency and a port to manage per process.
- Not compatible with binaries you don't control (third-party tools in PATH).

### Reducing Invasiveness: Auto-Injected Init Hook

We could provide a blank-import package that installs the snapshot mechanism:

```go
// Package covsnapshot installs a SIGUSR1 handler that writes coverage
// counters to $GOCOVERDIR/snapshot-<timestamp>.
import _ "github.com/tmc/covutil/covsnapshot"
```

The `CommandHook` sends SIGUSR1 after each exec, waits for the snapshot file,
then reads it. This keeps the source change to a single import line, and the
package is a no-op when not built with `-cover`.

For HTTP, a similar pattern:

```go
import _ "github.com/tmc/covutil/covsnapshot/http" // adds /debug/coverage/*
```

## Recommendation

**Start with Approach A (per-command GOCOVERDIR subdirectories).** Rationale:

1. It works with unmodified binaries — the Cmd wrapper is the only change.
2. The metadata duplication cost is acceptable for scripttest workloads
   (typically 5-20 exec commands per script).
3. It solves the common case: short-lived `exec` commands that exit between
   script lines. This is >90% of scripttest usage.
4. The implementation is contained in one place: the Cmd wrapper in
   `CoverageEngine`.

**Defer Approach B** for the long-running process case. When needed, ship the
`covsnapshot` blank-import package as an opt-in for binaries that run in the
background. The `CommandHook` interface should be designed to support both
approaches — file-based and endpoint-based — so B can be added without
changing the hook contract.

## Implementation Plan

### Phase 1: CommandHook + Cmd Wrapper

1. Define `CommandHook` interface in `scripttest/engine.go`.
2. Implement `dirSnapshotHook` that creates per-command GOCOVERDIR subdirs.
3. Wrap the `exec` command in `rsc.io/script.Engine` to call hooks.
4. Add `PackageDelta` field to `ScriptLine` (as noted in future.md).
5. Wire up in `CoverageEngine.RunScript` — opt-in via `WithCommandHooks()`.

### Phase 2: Web UI

1. `/api/scripts?name=X` response already includes `Lines` — add
   `PackageDelta` to the JSON.
2. Clicking a script line in the UI shows which packages/functions were
   exercised by that specific command.

### Phase 3 (Future): In-Process Snapshots

1. Ship `covsnapshot` package with signal and HTTP variants.
2. Add `endpointSnapshotHook` that implements `CommandHook` using HTTP/signal.
3. Handle background processes: snapshot on script exit if process is still
   running.

## Open Questions

- **Lock scope:** `RunScript` holds `e.mu.Lock()` for the entire execution.
  The per-command GOCOVERDIR approach doesn't need the lock for coverage
  loading (each command has its own directory), but the hook still runs inside
  the lock. Should hooks run outside the lock? Probably fine for Phase 1 since
  hooks are synchronous with command execution.

- **exec vs other commands:** Should hooks fire for all script commands or
  only `exec`? Only `exec` runs external binaries that produce coverage.
  Conditions like `stdout`, `cmp`, `exists` don't. The Cmd wrapper should
  only wrap `exec`.

- **Merged counters:** When the same binary is exec'd multiple times, each
  invocation writes separate counter files. The per-command subdir approach
  handles this cleanly. But if we later want "cumulative up to this line"
  semantics, we'll need to merge across subdirs.

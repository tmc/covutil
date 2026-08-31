# Cross-Language Coverage Traces

Status: proposal (2026-05-05)

This document follows a Go-team panel discussion (see end) where the
working name "callgraph" was rejected. The shape we are describing is a
**trace** — temporal, causal edges across processes and languages — not a
synchronous in-process callgraph. The current naming and scope reflect
that.

## Thesis

A coverage block tells you what ran. A trace edge tells you *what caused
what to run*, where causes can cross language boundaries (Go test → exec
bash → exec python → Go HTTP handler).

This is **distinct from coverage** in the same way `pprof` is distinct
from `go vet`. covutil today is the coverage substrate. The trace
extension would be a downstream consumer that reads covutil's pods,
adds causal edges where they can be reliably observed, and refuses to
fabricate them where they cannot.

## Shape and scope

The trace extension is its own package, downstream of covutil. The
proposal:

- New module: `github.com/tmc/covutil/trace` (or its own repo if it
  pulls in distributed-tracing dependencies).
- Inputs: existing covutil pods (per-command `cmd-N/` directories),
  scripttest events, and explicit context propagation across process or
  network boundaries.
- Output: a `TraceGraph` of `TraceEdge` records, surfaced via a new
  `covtrace` CLI and an opt-in tab in `covtree-web`.

Per the panel, **covtree/attribution does NOT grow a new type**. The
attribution graph stays adjacency-light — `Edge = (Block, Attributor,
SnapshotID, Count)` — and the trace graph is built by the consumer
package by joining producer events together.

## TraceEdge type proposal

```go
// In github.com/tmc/covutil/trace.

// Frame identifies one end of a TraceEdge. A frame names where execution
// is happening at a moment in time. It does NOT carry a BlockKey —
// spatial coverage and temporal trace are independent stores; if the
// caller wants to know which blocks ran inside a frame, it joins the
// trace store with covutil pods by SpanID.
type Frame struct {
    Kind   Kind                  // Native, Subprocess, Remote, Async
    Label  string                // free-form, e.g. import path or script name
    Time   time.Time             // when this frame entered execution
    PID    int                   // process id; 0 for in-process frames
    SpanID string                // W3C Trace Context-compatible span id
}

// Kind classifies a frame by its boundary relationship to the caller.
// Names are language-agnostic: a Go function and a Python function are
// both Native to their own process; an exec'd binary is a Subprocess
// regardless of language; an HTTP handler reached via chromedp is Remote;
// a goroutine or debounced JS callback is Async.
type Kind uint8
const (
    Native     Kind = iota // same-process call (Go→Go, Python→Python, etc.)
    Subprocess              // os/exec or equivalent process spawn
    Remote                  // HTTP / RPC / WebSocket; needs trace headers
    Async                   // goroutine, callback, debounced event
)

type TraceEdge struct {
    From, To   Frame
    Cause      CauseKind  // Exec, HTTP, Channel, Chromedp, Test
    Confidence Confidence // Observed, Inferred, BestEffort
}

type Confidence uint8
const (
    Observed   Confidence = iota // both endpoints in the same process or
                                 // linked by injected W3C Trace Context
    Inferred                     // joined by timing + naming heuristics
    BestEffort                   // background/async; may be wrong
)
```

The `Confidence` field is non-negotiable. Async edges are unreliable.
Rendering MUST distinguish observed edges from inferred ones; inferred
edges default to hidden, surfaceable on demand.

`Frame` deliberately omits `BlockKey`. Spatial coverage (which blocks
ran) and temporal trace (what called what) are independent stores. The
join is by `SpanID`: covutil pods grow an optional `span_id` label per
counter snapshot, and the trace store records spans. Two stores, one
foreign key, no model entanglement.

## Where each producer hooks in

The `Observed` confidence level requires **explicit context propagation**
across the boundary. Without it, edges degrade to `Inferred`.

For HTTP and chromedp boundaries, propagation MUST use W3C Trace
Context headers (`traceparent`, `tracestate`). For subprocess
boundaries, propagation MUST be an explicit payload — either a
descriptor argument, stdin preamble, or a file dropped under
`$GOCOVERDIR/trace/spans.jsonl`. **Environment-variable propagation
is rejected**: long-lived daemons, fork-exec chains that scrub the
environment (sudo, systemd hardened units), and processes serving
multiple concurrent requests would all produce silently-wrong
causal links.

| Producer | Hook | Confidence ceiling |
|---|---|---|
| Go test → Go func | covtestmain wrapping testing.T | Observed |
| Go test → exec | scripttest commandhook + W3C-style payload to subprocess | Observed if propagated, Inferred otherwise |
| exec → exec | explicit payload propagation (descriptor / stdin / spans.jsonl) | Observed if propagated, Inferred otherwise |
| Go HTTP handler ← chromedp | W3C `traceparent` header injection on the chromedp side | Observed if injected, Inferred otherwise |
| Go func → goroutine | runtime/trace integration; SpanID via context.Context | Observed |
| async / debounced JS → handler | timestamps + url match (no headers possible) | BestEffort |
| network call w/o trace headers | timestamp + 5-tuple correlation | Inferred |

The `Inferred` and `BestEffort` rows exist so we can ship something
useful for unmodified third-party binaries, while keeping the
honest-vs-fictional line bright.

## Storage

Trace edges are written *alongside* the existing pod tree, not inside
it. Per the panel (Russ), we don't pollute the block-attribution model.

```
GOCOVERDIR/
  covmeta.<hash>            # standard Go coverage
  covcounters.<hash>.<id>   # standard Go coverage
  cmd-1/                    # per-command pod
  cmd-2/
  ...
  trace/                    # NEW — opt-in
    edges.jsonl             # one TraceEdge per line, append-only
    spans.jsonl             # span boundaries (process start/end)
```

`covtrace` reads `trace/edges.jsonl` plus the existing pods. covutil
itself never touches `trace/`.

## Surfaces

**`covtrace` CLI** (new):
- `covtrace summary -i=$COVERDIR` — top causes (which exec lines
  cause the most downstream coverage).
- `covtrace path FROM TO` — show traces from frame X to frame Y.
- `covtrace why BLOCK` — for a covered block, list the trace paths
  that reached it.

**`covtree-web` Trace tab** — **CUT** from this proposal. A Sankey
view of temporal edges is a toy visualization in a UI built for
spatial coverage trees. If users ask for it after `covtrace` ships,
revisit. The terminal surfaces below are sufficient for v1.

**`covdiff` extension**:
- `covdiff --traces` — diff trace graphs between two runs. Useful
  when adding a new test path and asking "which downstream coverage
  is now reached that wasn't before?"

## Cross-check vs static Go callgraph

For the Go-only subset of edges, we can cross-check the *dynamic*
trace against a *static* callgraph from `golang.org/x/tools/go/callgraph`
(CHA, RTA, VTA). Useful outputs:

- **Predicted-but-not-observed**: static says A calls B; dynamic
  never saw it. Either dead code or untested.
- **Observed-but-not-predicted**: dynamic saw A → B; static didn't
  predict it. Likely reflection or a function value; flag for review.

This cross-check is `covtrace check --static` and is Go-only by
construction; cross-language edges have no static analogue.

## What we explicitly punt

- **OTLP export.** v1 emits traces in our own JSONL format using
  W3C-compatible span IDs. v2 may add OTLP export. (Note: W3C Trace
  Context headers ARE part of v1 — that is the propagation
  mechanism, separate from the export format.)
- **Distributed (multi-host) traces.** Single-host only.
- **Web Trace tab.** Cut per Pike's review. Two terminal surfaces
  (covtrace, covdiff --traces) are the v1 deliverable.
- **Inferred-edge confidence calibration.** v1 ships `Inferred` and
  `BestEffort` as a binary; calibration scores wait for usage data.
- **Mutual recursion across languages.** Recorded as a sequence of
  edges with PIDs; rendering may collapse them, but the model stays
  flat.

## Open questions

1. ~~Does `Frame.Block` stay empty for exec boundaries?~~ **Resolved.**
   `Frame` no longer embeds `BlockKey` at all. Spatial / temporal
   stores are independent; join by SpanID.
2. Should `covtrace` ship in this repo (`cmd/covtrace`) or a separate
   one? Separate gives clean dependency story; same-repo gives a
   single install path.
3. How do we get `Observed` confidence on exec → exec without
   modifying the inner exec? Explicit propagation requires the inner
   binary to opt in (descriptor / stdin / spans.jsonl). Without it
   we degrade to `Inferred`.
4. Browser-side timestamps drift relative to Go-side timestamps.
   Need a sync mechanism (NTP-style probe, or rely on chromedp's
   own timing).
5. W3C Trace Context propagation in chromedp: should the trace
   extension inject `traceparent` automatically, or require the
   user's chromedp setup to do it? Auto-inject risks duplicating
   the user's existing tracing; manual is friction.

## Panel discussion (2026-05-05)

Two rounds. The voices agreed on the shape but disagreed on whether
to ship at all.

### Round 1 — initial thoughts

- **Russ:** separate package, downstream of covutil. Do not grow
  the canonical block-attribution model. Keep `Edge` small.
- **Pike:** skip unless two surfaces materially improve.
- **Brad:** async / eventual edges are the killer. Add a `Confidence`
  enum; never claim more than we can observe.
- **Robert:** name it `TraceEdge`, not `CallEdge` or `Frame`.
- **Ian:** pure user-space is messy for process boundaries.

### Round 2 — review of this doc

- **Russ:** the original draft compromised structural isolation by
  embedding `BlockKey` in `Frame`. Fixed: `Frame` now omits `BlockKey`;
  the join with covutil pods is by SpanID.
- **Pike:** cut the web Trace tab. CLI + diff are the materially-
  useful surfaces. Adopted.
- **Brad:** the `Network.requestWillBeSent` row claimed `Observed`
  without trace-header injection — fiction. Downgraded to "Observed
  if injected, Inferred otherwise".
- **Robert:** the `FrameKind` constants (`FrameGo`,
  `FrameScriptCommand`, `FrameBrowserEvent`, `FrameExecBoundary`)
  stuttered and leaked language names. Renamed to `Kind` with
  language-agnostic constants `Native` / `Subprocess` / `Remote` /
  `Async`.
- **Ian:** environment-variable propagation is a trap (long-lived
  daemons, scrubbed env, fork-exec chains). v1 mandates W3C Trace
  Context headers for HTTP/chromedp boundaries and explicit payload
  propagation for subprocesses; env vars are rejected as a
  mechanism.

The panel's strongest dissent (Pike) remains: ship only if
`covtrace` and `covdiff --traces` answer questions users are actually
asking. If we cannot name a real user complaint that the trace
extension fixes, this doc sits unimplemented.

## Document map

- `design/coverage-model.md` — `BlockKey`, `Attributor`, `Edge`
- `design/coverage-attribution.md` — projections / surfaces
- `design/per-command-coverage.md` — scripttest cmd-N/
- `design/per-test-attribution.md` — testing.M integration
- `design/toolkit-overview.md` — overall toolkit thesis
- `design/synthetic-pod-encoding.md` — non-Go → Go pod format

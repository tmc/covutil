# Per-Test Attribution

Status: design only (2026-04-05)

This document defines Level 6 attribution: which test covers which block.

The canonical stored unit is the block. Line displays are projections.

## Two fidelity tiers

Per-test attribution intentionally comes in two tiers.

### Tier 1: `covpertest`

`covpertest` runs tests in isolation and emits per-test coverage data.

Example shape:

```
$ covpertest -pkg ./auth -o ./cov-per-test
running 12 tests...
  TestLogin          -> cov-per-test/TestLogin/
  TestLogout         -> cov-per-test/TestLogout/
```

Properties:
- isolated-run attribution
- exact for the isolated run
- not guaranteed to match a full-suite run
- works as the first practical implementation

Important caveat:
running tests one at a time can change behavior:
- `TestMain` orchestration changes
- `t.Parallel` behavior changes
- shared process state resets between runs
- ports, caches, clocks, and temp-dir behavior may differ

Tier 1 is still useful for exploration, diffing, and redundancy analysis, but
it should be described honestly as isolated-run attribution.

### Tier 2: `covtestmain.Run(m)`

Tier 2 is in-suite exact attribution.

Opt-in shape:

```go
func TestMain(m *testing.M) {
    os.Exit(covtestmain.Run(m))
}
```

This is explicit helper opt-in from the user's `TestMain`. It is not a blank
import pretending to provide `TestMain`.

Properties:
- exact relative to the suite that actually ran
- in-suite attribution rather than isolated reruns
- intended for higher-fidelity analysis once the machinery exists

Implementation note:
the helper owns suite orchestration and snapshots counters at test boundaries
using covutil's testing/runtime hooks. The important design constraint is the
entry point: explicit `TestMain`, not a blank import.

## Shared output model

Both tiers should populate the same block-attribution model from
`design/coverage-model.md`.

That allows the same downstream features regardless of collection tier:
- source overlays
- diff views
- redundancy analysis
- comparisons between unit tests and scripttest commands

## Planned surfaces

### CLI

Examples:

```
$ covtree src -i=./cov-per-test -src=. -file=auth/login.go
  line 6  covered by: TestLoginBadToken
```

```
$ covdiff -baseline=./baseline -current=./cov-per-test --per-test
  auth/login.go:6  NEW  TestLoginBadToken
```

These remain block-based under the hood even when rendered as lines.

### Web

Source and function views should be able to show:
- tests covering a block
- script commands exercising the same block

The key point is coexistence, not a fake unified collection mechanism.

## Integration with scripttest

Unit tests and scripttest commands are separate attributor kinds. They should
be displayed together when useful, for example in source overlays:

```
block X
  tests:   TestLoginBadToken
  scripts: smoke.txtar:3
```

## Sequence

1. Build Tier 1 first: `covpertest`
2. Validate demand and workflows
3. Build Tier 2: `covtestmain.Run(m)`
4. Add source and diff surfaces on top of the shared model

Tier 2 should not be built first.

# Coverage Attribution

Status: design index (2026-04-05)

This document is the entry point for coverage attribution design. It does not
define every collection mechanism. It defines the attribution ladder, the
surfaces we want to support, and where the detailed designs live.

Related documents:
- `design/coverage-model.md` — canonical entities and semantics
- `design/per-command-coverage.md` — scripttest command attribution
- `design/per-test-attribution.md` — unit-test attribution (two tiers)
- `design/test-redundancy.md` — redundancy analysis built on per-test data
- `design/artifact-coverage.md` — source artifacts vs test artifacts

## Canonical model

The canonical data unit is the coverage block, not the source line.

- Blocks are the stored fact.
- Lines are a projection for display.
- Package, function, diff, source, and redundancy views are all derived from
  block-level attribution edges.

The shared internal model lives in `covtree/attribution`.

## Projections, not levels

Coverage data is one thing — block edges in the attribution graph. Everything
the user sees is a projection of those edges. The "levels" below are
projections at different granularities and through different attributor
filters; they are not separate kinds of coverage.

```
Projection                        What it asks of the edges
────────────────────────────────  ──────────────────────────────────────
Package summary  (% covered)       group edges by package
Function view                      group edges by (package, function)
Block + line gutter                project edges onto file lines
Source view                        render the file with line gutter
Script-command attribution         filter edges by AttributorScriptCommand
Per-test attribution               filter edges by AttributorTest
```

The first four are summarizations of the same edges; the last two are
filters. None of them is a "level" above another — they are different
questions answered against the same store. The numbering below is kept
for stable reference in shipping CLIs and the web UI, not as a hierarchy.

```
Number  Question                                 Projection / filter
──────  ──────────────────────────────────────   ──────────────────────────
  1     What % of my code is covered?             package summary
  2     Which functions are covered?              function view
  3     Which script command covered what?        AttributorScriptCommand filter
  4     Which blocks hit, and how do they map     block + line gutter
        onto lines?
  5     What does the covered source look like?   source view (4 rendered)
  6     Which test covers which block?            AttributorTest filter
```

Each numbered projection should be usable through three surfaces:
- CLI
- Web
- Diff

`covdiff` evolves in place. Future attribution and diff work extends the
existing `covdiff` binary instead of creating a second diff tool.

## Current and target status

| Level | CLI | Web | Diff |
|-------|-----|-----|------|
| 1 | `covtree percent` shipped | Coverage tab shipped | basic `covdiff` shipped; baseline/current mode planned |
| 2 | `covtree func` shipped | function expand shipped | function diff planned |
| 3 | CLI planned | Scripts tab shipped | `covdiff --scripts` planned |
| 4 | CLI planned | count/source gutter shipped | `covdiff --counts` planned |
| 5 | CLI planned | source expand shipped | source diff planned |
| 6 | planned | planned | planned |

Notes:
- Use the current CLI names. The package-coverage command is `covtree percent`,
  not `covtree pct`.
- Levels 3 through 5 are partially shipped today because the web surface exists
  before the terminal surface.
- Level 6 is intentionally split into two fidelity tiers. See
  `design/per-test-attribution.md`.

## Scripttest as an attribution axis

Scripttest attribution is not its own parallel hierarchy. It is an attribution
axis that can be applied across Levels 1 through 5.

Examples:
- Level 1: which scripts contribute package coverage
- Level 2: which script commands exercise a function
- Level 3: which `exec` line produced a coverage delta
- Level 4: which script commands contributed hits to a block
- Level 5: which script commands annotate a source projection

Level 6 adds unit-test attribution on the same block model, so the source view
can show both:
- tests covering a block
- script commands exercising a block

## Composition rules

The following rules keep the surfaces consistent:

1. Stored facts are block-level.
2. Line-oriented displays must declare that they are projections.
3. Attribution sources remain separate, even when shown together:
   - scripttest command attribution
   - unit-test attribution
   - aggregate snapshot attribution
4. Shared rendering is fine; shared collection mechanisms are not required.

## Scripttest semantics

The settled semantics for scripttest attribution are:

- Only `exec` lines produce coverage.
- Coverage from failing `exec` lines is kept. Error paths are valuable.
- Background process coverage is best-effort under file-based collection and
  may only appear at teardown.
- User-facing displays may summarize by package or line, but the stored model
  remains block attribution.

See `design/per-command-coverage.md` for the collection details.

## Unit-test attribution tiers

Level 6 has two intentional fidelity tiers:

- Tier 1: `covpertest`
  Isolated-run attribution. Runs tests separately and produces per-test data
  suitable for exploration, diffing, and redundancy analysis.

- Tier 2: `covtestmain.Run(m)`
  In-suite exact attribution. Opt-in from the user's `TestMain`, using an
  explicit helper instead of a blank-import fantasy.

See `design/per-test-attribution.md`.

## What this document does not define

This document does not define:
- the exact shape of the attribution graph
- the mechanics of per-command GOCOVERDIR collection
- the mechanics of per-test snapshotting
- redundancy algorithms

Those belong in the focused documents listed at the top.

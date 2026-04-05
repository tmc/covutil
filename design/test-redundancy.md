# Test Redundancy

Status: design only (2026-04-05)

This document describes redundancy analysis built on per-test block coverage.

The canonical unit is the block. Redundancy is defined over block sets, not
lines.

## Purpose

Per-test attribution enables three useful analyses:

- strict subset redundancy
- near-overlap detection
- unique coverage identification

These analyses apply to:
- unit tests from `covpertest`
- unit tests from `covtestmain.Run(m)`
- scripttest commands when command-level block attribution exists

## Definitions

### Strict subset

Test A is redundant with respect to Test B if every block covered by A is also
covered by B, and B covers at least one additional block.

Removing A loses no coverage.

### Near overlap

Two tests are near-redundant if their block sets overlap above a chosen
threshold, for example 90%.

This is useful for identifying copy-paste growth without requiring exact subset
relationships.

### Unique coverage

A block is unique to a test if exactly one attributor covers it.

Tests with substantial unique coverage are high-value tests. Tests with zero
unique coverage are candidates for consolidation or removal.

## CLI shape

Planned command:

```
$ covredundant -i=./cov-per-test
redundant tests:
  TestLoginBasic     subset of TestLoginFull

near-overlap:
  TestLogoutA ~ TestLogoutB  93%

unique coverage:
  TestRateLimiter    23 blocks
```

With scripttest command attribution:

```
$ covredundant -i=./cov-per-test -scripts=./testdata/*.txtar -script-coverage=./coverage
redundant:
  smoke.txtar:3  subset of TestLoginFull
```

## Data model

The analysis consumes block sets derived from the shared attribution graph.

Conceptually:

```go
type TestCoverage struct {
    Name   string
    Blocks map[BlockKey]bool
    Source string
}
```

The exact storage type can vary, but the semantic input is a set of covered
blocks per attributor.

## Complexity

The naive subset and overlap checks are quadratic in the number of tests.
That is acceptable for small and medium suites. For larger suites, use an
inverted block-to-test index to prune comparisons.

## Non-goal

Redundancy analysis is not automatic test selection. It explains overlap in
coverage data. It does not decide which tests to run after a change.

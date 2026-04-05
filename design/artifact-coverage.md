# Artifact coverage in covtree-web

Status: design only (2026-04-05)

## Problem

covtree-web has a `-scripts` flag for scripttest .txtar files. Should this
generalize to other synthetic coverage formats (bash, python, gotemplate)?

## Key insight: two kinds of artifacts

**Source artifacts** (bash, python, gotemplate): the artifact IS the code
being covered. The synthetic tracker records which lines were executed and
emits pods with synthetic import paths. These are coverage data.

**Test artifacts** (scripttest .txtar): the artifact is NOT source code.
It's a test that PRODUCES coverage of Go code. Each exec line runs an
instrumented binary. These are attribution data.

## Design decision

These are different data flows with different homes in the UI:

- **Source artifacts → Coverage tab**: loaded as pods via `-i`. The
  synthetic tracker emits pods that appear as packages. No new flag
  needed — `LoadFromNestedRepository` handles them like any other
  coverage data.

- **Test artifacts → Scripts tab**: loaded via `-scripts` with the .txtar
  source text. The tab shows what Go code each test exercises, with
  per-command coverage attribution via cmd-N/ subdirectories.

No unified `-artifacts` flag. No rename. The current separation is correct.

## Per-line coverage model for scripttest

Each line in a .txtar test script has a role:

| Line type | Coverage meaning |
|-----------|-----------------|
| exec      | Runs instrumented binary → produces Go coverage (cmd-N/) |
| condition | Verifies state, no coverage produced |
| stdout/stderr | Assertion, no coverage produced |
| comment   | Documentation |
| file-header/file-content | Embedded test fixtures |

Per-command coverage (cmd-N/ subdirectories) maps the Nth exec line
to its isolated GOCOVERDIR, showing exactly which Go packages that
command exercised.

## Transitive synthetic coverage

Scenario: `exec mytool -i=scripts/` where mytool internally runs
synthetic trackers on bash/python files.

This requires mytool to flush synthetic pods to a discoverable location.
This is a tracker output convention problem, not a viewer problem.
covtree-web already displays whatever pods it finds.

Status: deferred. When needed, the fix is in the tracker's output
conventions, not in covtree-web.

## Auto-discovery

When `-scripts` is set but `-script-coverage` is not, covtree-web
looks for a `coverage/` directory next to the scripts glob pattern.
The `-script-coverage` flag remains as an override for non-standard
layouts. This follows the standard Go tooling pattern of convention
with override.

# Artifact Coverage in covtree-web

Status: design only (2026-04-05)

## Problem

`covtree-web` already has `-scripts` for scripttest `.txtar` files. The open
question is whether that should generalize into one user-facing artifact flag.

The answer is no.

## Internal taxonomy

The implementation should still use a shared vocabulary:

- Coverage subject
  The code whose coverage is being measured.

- Coverage producer
  The thing that caused coverage to happen.

- Coverage container
  The directory, profile, or pod carrying coverage data.

This lets the internals stay coherent without forcing unrelated user-facing
flags into one abstraction.

## Two artifact kinds

### Source artifacts

Examples:
- bash
- python
- gotemplate

Here the artifact is the covered code. Synthetic trackers emit coverage data
for it directly. These are coverage subjects.

Home in the UI:
- Coverage tab

Load path:
- `-i`

### Test artifacts

Example:
- scripttest `.txtar`

Here the artifact is not the covered code. It is a coverage producer that
drives instrumented binaries and attributes coverage to Go code. These are
attributors, not coverage subjects.

Home in the UI:
- Scripts tab

Load path:
- `-scripts`

## Design decision

Keep the user-facing separation:

- Source artifacts load as coverage data via `-i`.
- Test artifacts load as attribution sources via `-scripts`.

Do not introduce a unified `-artifacts` flag.

## Scripttest line semantics

Within `.txtar` scripts:

- `exec` lines can produce coverage
- conditions and assertions do not produce coverage
- comments and file bodies are not coverage producers

Per-command coverage data (`cmd-N/`) maps the Nth `exec` line to its isolated
coverage output.

## Transitive synthetic coverage

Example:

`exec mytool -i=scripts/`

If `mytool` runs synthetic trackers internally, those trackers should flush
their coverage data to a discoverable coverage container. That is a tracker
output convention problem, not a viewer problem.

`covtree-web` should display whatever valid coverage containers it is given.

## Auto-discovery

When `-scripts` is set but `-script-coverage` is not, `covtree-web` looks for a
`coverage/` directory next to the scripts glob. The override flag remains for
non-standard layouts.

# covtree-web — Future Work

Status: forward-looking design (2026-04-05)

Forward-looking features beyond covtree-web v2. Each item should be scoped and
designed independently when needed.

## Per-Command Coverage Mapping — Shipped

**Status: Shipped** (2026-04-04). See `design/per-command-coverage.md` for the
design sketch. Implementation uses Approach A (per-command GOCOVERDIR
subdirectories via exec Cmd wrapper in `scripttest/commandhook.go`).

Approach B (in-process `runtime/coverage` snapshots for long-running processes)
is deferred until someone needs it.

## Three-Pane UI

Left pane (script lines) + center pane (Go source/coverage) + right pane
(summary stats). Depends on source code display to be useful — without it,
clicking a script line has nothing to highlight in the center pane.

## Source Code Display

Show Go source code with coverage coloring in the viewer. Requires:
- A `-src` flag pointing at the source tree.
- Syntax highlighting, scroll sync, large file handling.
- API endpoints to serve source files.

Alternative: file:line links that open in `$EDITOR` via protocol handler
(vscode://, jetbrains://). This is simpler and already works with v2's
function-level display.

## Keyboard Navigation

- j/k through script lines, enter to focus.
- Vim-style navigation in package/function lists.

## URL Routing

Deep-link to specific script + line, package, or function. Enables sharing
coverage views.

## Export

- Diff report as standalone HTML.
- lcov format export from diff view.
- JSON API for CI integration.

## Multiple Baselines

Compare N coverage sets (e.g., across CI runs). The data model supports it
but the UI complexity is significant.

## Coverage Threshold Alerts

Flag packages that drop below a configured threshold in diff view. Useful
for CI gates but may belong in a separate tool (covcompare) rather than the
web viewer.

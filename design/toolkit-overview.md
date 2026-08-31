# covutil — Toolkit Overview

Status: design (2026-05-05)

This is the entry-point document. It states what covutil is, what makes it
different from `go test -cover`, and how the pieces fit together. Detailed
designs live in the per-area docs listed at the bottom.

## Thesis

covutil is a toolkit that brings multi-language coverage into the Go
ecosystem. Coverage data from non-Go artifacts — bash, shell, python,
gotemplate, scripttest, chromedp (JS/CSS) — is emitted as Go-native binary
pods (`covmeta.*`, `covcounters.*`) so `go tool cover`, `covtree`,
`covforest`, and any consumer of `internal/coverage` reads it transparently.
Idiomatic Go APIs (`io.Reader`/`io.Writer`, `fs.FS`, package layout per Russ
Cox style) wrap the pipeline. First-class scripttest integration (per-exec
`cmd-N/` GOCOVERDIR subdirs) and `testing.M` integration
(`covtestmain.Run(m)`) make the toolkit at home inside `go test`.

The design rule is one sentence: **a coverage block from a Python script
should be indistinguishable from a coverage block from a Go function once
it is in storage.** Everything else follows from that.

## Language and artifact mapping

| Parser | Subject | Producer-side mechanic | Where the pod is rooted |
|---|---|---|---|
| Go (built-in) | `.go` | `go test -cover` runtime | real `ImportPath` |
| `synthetic/parsers/bash` | `.sh`, `.bash` | line scan + execution tracker | `synthetic/bash/<artifact>` |
| `synthetic/parsers/shell` | POSIX shell scripts | as above | `synthetic/shell/<artifact>` |
| `synthetic/parsers/python` | `.py` | AST walk + execution tracker | `synthetic/python/<artifact>` |
| `synthetic/parsers/gotemplate` | `text/template` source | template parse | `synthetic/gotemplate/<artifact>` |
| `synthetic/parsers/scripttest` | `.txtar` test scripts | line classification + `cmd-N/` | `synthetic/scripttest/<artifact>` |
| `synthetic/parsers/chromedp` | runtime JS/CSS in a page | CDP `Profiler.takePreciseCoverage` | `synthetic/chromedp/<origin>` |

The `synthetic/` `ImportPath` prefix is what makes `go tool cover -func`
treat these like packages. They are not real Go packages, but the storage
format does not care; the renderer asks for an import path and gets one.

## End-to-end example: a Python script under scripttest

A scripttest invokes a Python parser. The full attribution chain:

1. The script `report_test.txtar` runs `exec python3 analyze.py`.
2. `scripttest/commandhook.go:39` (`wrapExecCmd`) sets
   `GOCOVERDIR=<parent>/cmd-N/` for that subprocess.
3. The Python parser (`synthetic/parsers/python`) walks `analyze.py`'s
   AST, identifies executable lines, and records hits during execution.
4. On exit, the synthetic tracker emits a binary pod into `cmd-N/` with
   `ImportPath="synthetic/python/analyze"`, one `CoverableUnit` per
   executable Python line.
5. `cmd/covtree-web/scripts.go:143` (`loadPerCommandCoverage`) walks
   `cmd-N/` subdirs and attaches the per-package coverage to the Nth
   `exec` line in the txtar, surfacing it in the Scripts tab.
6. `go tool cover -func=<merged.cov>` lists `synthetic/python/analyze`
   alongside Go packages with no special-casing.

Step 5 is the line-attribution path: txtar line → `cmd-N/` → pod →
`PackageCoverage` → JSON to the UI.

## Toolchain integration points

- **Binary pod format** — `covmeta.*` / `covcounters.*` files, identical
  layout to what `go test -cover` writes. `internal/coverage/pods/pods.go`
  is the reader.
- **GOCOVERDIR discipline** — every producer respects the env var. The
  scripttest engine subdivides it (`cmd-N/`); covtestmain subdivides it
  (`testN/`). Subdivision is a directory tree of pods, never a custom
  format.
- **`go tool cover` compatibility** — the synthetic pods are valid input
  to `go tool cover -html` and `-func`. They render with synthetic
  package names and synthetic file paths.
- **`fs.FS` source resolution** — `covtree.Resolver` reads `go.mod` to
  resolve real Go source paths, and falls through to the artifact path
  recorded in the pod for non-Go subjects. Path traversal guard via
  `filepath.Rel` + reject `..`.
- **Attribution graph** — `covtree/attribution` provides `BlockKey`,
  `Attributor`, `Edge`. Producer-agnostic; the same graph holds Go
  function calls and bash script lines.

## Ecosystem hooks

- **Scripttest** — `scripttest.WithCommandHook` /
  `scripttest.WithPerCommandCoverage()` (engine.go:122, 134) make every
  `exec` line in a txtar attributable.
- **`testing.M`** — `covtestmain.Run(m)` is the explicit helper. It is
  not a blank import; the user writes `os.Exit(covtestmain.Run(m))`
  in their `TestMain` so coverage is captured per-test.
- **`covpertest`** — isolated-run per-test coverage, honest about the
  distortion (running tests one at a time changes timing). Tier 1.
- **In-suite per-test** — `covtestmain.Run` in the user's normal test
  binary. Tier 2. See `design/per-test-attribution.md`.
- **Diff** — `covdiff` evolves in place. Future per-test, per-script,
  source-level diffs extend the existing binary, no second tool.

## Voices

> **Russ:** The toolkit has no opinions about what artifacts do. It parses
> them and collects output. The non-Go pieces are not a privileged "parser
> framework" with hooks; they are normal Go packages that produce pods.

> **Pike:** A line of bash is a line. A function in Python is a function.
> The bigger the abstraction over languages, the weaker it gets. Map
> everything down to the block, store it once, and let the renderers
> decide what to show.

> **Brad:** The footgun is lifetime. ASTs are large. Do the parse, write
> the pod, drop the AST. Do not build an in-memory super-model that
> survives the `go test` invocation; that turns coverage from a
> diagnostic into a memory bug.

## Document map

| Path | Concern |
|---|---|
| `design/coverage-attribution.md` | what the surfaces show; ladder + matrix |
| `design/coverage-model.md` | canonical entities (BlockKey, Attributor, Edge) |
| `design/per-command-coverage.md` | CommandHook, Phase, cmd-N/ subdirs |
| `design/per-test-attribution.md` | covpertest + covtestmain.Run |
| `design/test-redundancy.md` | subset/overlap/unique test analyses |
| `design/artifact-coverage.md` | source vs test artifact taxonomy |
| `design/synthetic-pod-encoding.md` | how non-Go encodes into Go's pod format (planned) |
| `design/cross-language-trace.md` | dynamic trace edges across languages (proposal) |
| `design/covtree-web-v2.md` | web UI direction |

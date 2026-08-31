# Synthetic Pod Encoding

Status: design skeleton (2026-05-05)

How non-Go artifacts (bash, python, gotemplate, scripttest, chromedp) encode
into Go's binary pod format so `go tool cover`, `covtree`, and
`covforest` consume them with no special-casing.

This is the technical spec referenced as a gap by `design/artifact-coverage.md`
and the toolkit-overview thesis. The goal: a Python script's coverage pod is
byte-for-byte the same shape as a Go package's coverage pod, modulo the
import path and source paths.

## Synthetic ImportPath conventions

Non-Go artifacts map to a deterministic import path of the form
`synthetic/<parser-name>/<artifact-stem>`:

- `synthetic/python/analyze` for `analyze.py`
- `synthetic/bash/deploy` for `deploy.sh`
- `synthetic/scripttest/smoke` for `smoke.txtar`
- `synthetic/chromedp/<host>/<page-stem>` for runtime page coverage

The prefix `synthetic/` is reserved. `go tool cover -func` and `covtree func`
treat these like packages because the storage format requires only that the
`ImportPath` field be a non-empty string; nothing inside `internal/coverage`
asserts that the path resolves under `GOPATH` or a real module.

## FuncIdx assignment

The pod encodes per-function blocks. Synthetic artifacts assign function
indices as follows:

- **Flat-script artifacts** (bash, scripttest, plain shell): a single
  function with `FuncIdx = 0`, name = artifact stem, span = whole file.
- **Structured artifacts** (python, gotemplate): one function index per
  AST function/block node, assigned in source order.
- **chromedp**: one function per JS/CSS top-level function; minified
  output gets a single function index per `<script>` tag if no source
  map is available.

## CoverableUnit encoding

Each `CoverableUnit` in the pod is one block. Synthetic encoding rules:

- `StartLine`, `StartCol`, `EndLine`, `EndCol`: source coordinates from
  the parser. `StartCol = 1`, `EndCol = len(line)` for line-only artifacts.
- `NumStmt = 1`. Synthetic blocks are line-granular; the toolchain counts
  statements only for sorting and percentage roll-up, where `1` per block
  is the right answer.
- `Counter` is a `uint32` hit count; synthetic trackers atomic-add on
  execution.

## MetaSymbolHeader and string table construction

Each pod's `covmeta.*` file contains a header plus a string table. The
synthetic encoder:

1. Builds the string table from: artifact path, function names,
   `CoverableUnit` file paths.
2. Sets `NumFiles = 1` for flat artifacts; `NumFuncs` matches the FuncIdx
   count above.
3. Computes a stable hash over the artifact's raw bytes; stores it as
   `FileHash`. This is what makes drift detection possible (next section).
4. Writes the meta-file with the same magic / version bytes Go's runtime
   writes, so `internal/coverage/decodemeta` reads it identically.

## What the toolchain sees

| Tool | What synthetic pods look like |
|---|---|
| `go tool cover -func=merged.cov` | flat list with `synthetic/python/analyze` rows interleaved among Go packages |
| `go tool cover -html=merged.cov` | clickable per-file view; shows the artifact's lines with hit counts |
| `covtree percent` | percentage per synthetic package alongside Go packages |
| `covtree func` | function entries; for flat artifacts there is one synthetic function per file |
| `covtree-web` | scripts tab + coverage tab both render synthetic packages |

## Drift and hash discipline

The single biggest footgun: line numbers in synthetic blocks are recorded
at parse time. If the artifact is edited between collection and rendering,
the gutter will lie about which lines were hit.

Mitigations:

- `FileHash` is stored in the meta header. Renderers SHOULD compare it to
  the on-disk artifact before rendering. Mismatch → render with a "stale"
  badge or refuse, never silently mis-attribute.
- Multi-line statements in Python: the AST emits `EndLine` correctly;
  parsers MUST honor it. A `for x in y:` body that starts on the same line
  as the header is one block, not two.
- gotemplate `{{- ... -}}` whitespace trims do not change line numbers in
  the pre-trim source, so the parser uses pre-trim coordinates.

## Open questions

- Should chromedp pods be one-pod-per-page or one-pod-per-test? Currently
  per-test; might want per-page so refresh-without-reload is attributable.
- How do source maps interact with `FileHash`? A minified file can hash
  stable while its sourcemap shifts; need to hash the sourcemap too or
  pin the original source.
- Do we need a synthetic "version" byte in `MetaFileHeader` so older
  covtree builds can refuse new synthetic encodings rather than misread
  them?

## Document map

- `design/artifact-coverage.md` — taxonomy this doc fills in
- `design/coverage-model.md` — `BlockKey` / `Attributor` / `Edge`
- `design/toolkit-overview.md` — thesis and integration points

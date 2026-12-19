# Changelog

## v0.1.0 (2026-12-19)

First tagged release of `covutil`, a Go library and CLI suite for working
with Go binary coverage pods, synthetic coverage, and coverage attribution.

### Core library (`covutil`, `covtree`, `synthetic`, `scripttest`)

- `covutil`: read, write, filter, merge, and diff Go coverage pods, with
  `MetaFile`-deduplicated `BatchLoader`, longest-prefix package matching, and
  toolchain pod conformance tests across Go releases.
- `covtree` and `covtree/attribution`: build hierarchical coverage trees,
  merge same-path packages across pods, support `MaxCoverage` and
  `FilterPackages`, and attribute coverage to fuzz targets, seeds, and
  commands.
- `synthetic`: deterministic `MetaFile.FileHash` and package ordering,
  `CounterMode` option, and bash `xtrace`, colon builtin, and arithmetic
  command `(( ... ))` coverage tracking.
- `scripttest`: `CommandManifest` (`schema_version` 1) emission via
  `manifest.json` and custom command hook wrapping.

### CLI tools (`cmd/covutil`, `cmd/covtree`, `cmd/covtree-web`)

- `cmd/covutil`: `op` (`union`, `inter`, `sub` including mixed-meta and
  mixed-mode pods), span reachability queries, `--who-hits`,
  `--uncovered-diff` (with consistent `--json`), and `do178b-observations`.
- `cmd/covtree`: HTML/serve/flag improvements and line-based coverage
  labeling.
- `cmd/covtree-web`: reverse-attribution `/api/attributors` endpoint and
  drawer, per-command `manifest.json` matching, and hardened HTML escaping
  and path handling.

### Release hygiene

- Scrubbed local checkout paths from `internal/testprogram/scripttest_integration`
  `.cov`/`.html` fixtures and removed untracked local binary counter file
  `internal/testprogram/working_template.counter`.

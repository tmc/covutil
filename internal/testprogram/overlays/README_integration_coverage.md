# Runtime and testing overlays

Use [`covoverlay`](../../../cmd/covoverlay/README.md) from the repository root.
It derives the runtime initialization hook from the selected toolchain and adds
the runtime and testing helpers in separate overlay files.

The former `custom_overlay.json`, copied `runtime/coverage` and `testing` files,
and separate generators have been replaced by this command. A replacement for
stdlib `runtime/coverage` cannot import covutil: covutil itself uses that package.
The new overlay retains the toolchain's real metadata registry and exit hooks.

The supported helpers are `coverage.ForceWriteCoverageData`,
`coverage.GetNewCoverageFiles`, `coverage.IsIntegrationMode`,
`t.RunWithIntegrationCoverage`, and `t.ExecuteBinaryWithCoverage`.

Subtests retain separate directories. Collect the resulting tree with
`covutil.LoadCoverageSet`. Child binary coverage is not added to the percentage
printed by `go test`; that summary still describes the test binary. The overlay
does not claim to change Go's cross-binary summary behavior in issue #60182.

The subprocess regression fixture is `testdata/runtime/emission.txt` at the
repository root. It verifies decoded counters from both tests and child binaries,
including failing and uninstrumented children.

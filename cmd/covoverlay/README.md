# covoverlay

`covoverlay` generates a Go build overlay for runtime coverage in tests. It uses
the active toolchain's coverage implementation, initializes its metadata before
tests run, and adds helpers for collecting coverage from child processes.
It does not modify GOROOT.

From the covutil repository root:

```sh
mkdir -p "$HOME/tmp/covutil-overlay" "$HOME/tmp/covutil-coverage"
go run ./cmd/covoverlay -o "$HOME/tmp/covutil-overlay"
```

Use the generated overlay with the **same toolchain**:

```sh
go test -overlay="$HOME/tmp/covutil-overlay/overlay.json" \
  -cover -covermode=atomic ./...
```

When a downloaded toolchain lives beneath GOMODCACHE, Go 1.27 rejects overlays
under that cache. Use a standalone Go installation or a separate module cache
for the target build:

```sh
covutil_go="$(go env GOROOT)/bin/go"
GOTOOLCHAIN=local GOMODCACHE="$HOME/tmp/covutil-overlay-modcache" \
"$covutil_go" test -overlay="$HOME/tmp/covutil-overlay/overlay.json" \
  -cover -covermode=atomic ./...
```

The command pins the same Go installation used to generate the overlay, so
changing the module cache does not select or download a different toolchain.
The separate cache may need to download the target project's dependencies.
The generator accepts `-goroot` to select another installation. It rejects
unrecognized initialization hooks instead of generating an unverified replacement.
Regenerate after changing toolchains. The integration fixture is verified on Go
1.24.3 and Go 1.27.0; other toolchain versions require running that fixture.

## Runtime snapshots

With the overlay, the existing covutil functions work inside covered tests:

```go
if err := covutil.ClearCoverageCounters(); err != nil {
    t.Fatal(err)
}
runWorkload()
var counters bytes.Buffer
if err := covutil.WriteCounterFileContent(&counters); err != nil {
    t.Fatal(err)
}
```

Metadata comes from `covutil.WriteMetaFileContent`. Outside the overlay, use
`go build -cover -covermode=atomic` for a program that calls these functions.
Counters are process-wide. Clearing affects every goroutine; serialize measurement
intervals when attributing coverage to individual tests.

The overlay also adds to `runtime/coverage`:

- `ForceWriteCoverageData() error`: writes metadata and a counter snapshot to
  the existing GOCOVERDIR. Missing directories and unsupported coverage modes
  return errors.
- `GetNewCoverageFiles() ([]string, error)`: lists coverage files added since
  process initialization. A changed GOCOVERDIR starts a separate file list.
- `IsIntegrationMode() bool`: reports whether GO_INTEGRATION_COVERAGE is `1`.

Exit emission uses Go's original runtime hooks. Finalizers and signal handlers
are not installed. A killed process may not emit coverage.

## Integration subtests

The overlay adds two methods to `testing.T`:

```go
t.RunWithIntegrationCoverage("command", func(sub *testing.T) {
    if err := sub.ExecuteBinaryWithCoverage(binary, "argument"); err != nil {
        sub.Fatal(err)
    }
})
```

Build the child with `go build -cover`. Use atomic mode if the child also takes
runtime snapshots. `RunWithIntegrationCoverage` requires an atomic covered test
and an existing GOCOVERDIR. It runs a serial subtest, creates a unique directory,
sets its environment, and writes a parent snapshot during cleanup. It does not
clear global counters. Like `t.Setenv`, it cannot be used with parallel tests.

`ExecuteBinaryWithCoverage` keeps each invocation in a unique subdirectory,
reports command failures and missing coverage files, and retains output from
failing commands. It does not treat an uninstrumented child as a coverage success.
The helpers retain coverage directories; the caller controls their lifetime.

Use `covutil.LoadCoverageSet(os.DirFS(dir))` to load the resulting directory tree,
including different binaries. Repeated parent snapshots are cumulative and must
not be summed as independent intervals. The percentage printed by `go test`
continues to describe its own test binary, not every child process.

## Validation

From the repository root:

```sh
go test -run '^TestRuntimeCoverage$' -count=1 .
```

The txtar fixture checks exact decoded before/cleared/after counters, matching
metadata identities, overlay initialization against a no-overlay control,
parent and distinct child pods, failed and uninstrumented children, writer errors,
unsupported modes, and rejection of unknown toolchain hooks.

# Coverage collection

The harness builds child binaries with `-cover -covermode=atomic`, gives each
workload a coverage directory, and checks the retained Go coverage pods. It
leaves canonical `covmeta.*` and `covcounters.*` names intact. Collection does
not copy snapshots into a second directory or add child counters to the test
binary's coverage percentage.

| Setting | Behavior |
| --- | --- |
| `GO_INTEGRATION_COVERAGE=1` | Enables the integration scenarios in this module |
| `GOCOVERDIR` | Runtime output directory; must exist when coverage is written |
| `COVERAGE_COLLECTION_MODE=auto` or `harness` | Uses standard runtime exit emission from instrumented children |
| `COVERAGE_COLLECTION_MODE=overlay` or `both` | Also generates and applies the toolchain-specific `cmd/covoverlay` overlay |
| `-coverprofile=file` | Writes the test binary's own coverage report |

The generated overlay supports explicit `ForceWriteCoverageData`, serial
`RunWithIntegrationCoverage` subtests, and `ExecuteBinaryWithCoverage` child
runs. Subtest snapshots are cumulative. Child output stays in a distinct
directory, including output from children that fail. These helpers require
atomic coverage. See [the generator documentation](../../../cmd/covoverlay/README.md).

The implementation installs no signal handlers or finalizers. It provides no
coverage guarantee for abrupt process termination. The former `harness_*` and
`*_OVERLAY_*` copying schemes have been removed.

## Verification

From this directory:

```sh
GO_INTEGRATION_COVERAGE=1 go test -count=1 -timeout=10m ./...
```

The root module's `TestRuntimeCoverage` script suite checks explicit snapshots,
clearing counters, unsupported instrumentation modes, overlay initialization,
parent/child identity, failed children, and discovery when `GOCOVERDIR` is created
after startup. It decodes counters and checks their values. The `identity` script
round-trips a real binary with multiple `init` functions and compares reports
using `go tool covdata textfmt`.

Synthetic coverage is produced by the script tracker and tested separately in
`synthetic_test.go`. It represents script execution, not Go runtime counters.

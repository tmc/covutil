package covutil

import (
	"io"
	runtimecoverage "runtime/coverage"
)

// WriteMetaFileContent writes the running program's coverage metadata to w.
// It delegates to [runtime/coverage.WriteMeta] and returns its error, if any.
// The program must be built with go build -cover. Coverage metadata may not
// be available during tests run by go test -cover.
func WriteMetaFileContent(w io.Writer) error {
	return runtimecoverage.WriteMeta(w)
}

// WriteCounterFileContent writes a snapshot of the running program's coverage
// counters to w. It delegates to [runtime/coverage.WriteCounters] and returns
// its error, if any. The program must be built with go build -cover -covermode=atomic.
// Runtime counter emission may not be available during tests run by go test -cover.
func WriteCounterFileContent(w io.Writer) error {
	return runtimecoverage.WriteCounters(w)
}

// ClearCoverageCounters resets the running program's coverage counters.
// It delegates to [runtime/coverage.ClearCounters] and returns its error, if any.
// The program must be built with go build -cover -covermode=atomic.
// Runtime counter clearing may not be available during tests run by go test -cover.
func ClearCoverageCounters() error {
	return runtimecoverage.ClearCounters()
}

package covutil_test

import (
	"bytes"

	"github.com/tmc/covutil"
)

func ExampleWriteMetaFileContent() {
	// Use a program built with go build -cover to capture metadata.
	var meta bytes.Buffer
	if err := covutil.WriteMetaFileContent(&meta); err != nil {
		// Runtime coverage is unavailable without instrumentation and initialization.
		return
	}
	// Save meta.Bytes() alongside counter snapshots from the same program.
	// Output:
}

func ExampleWriteCounterFileContent() {
	// Use a program built with go build -cover -covermode=atomic.
	var counters bytes.Buffer
	if err := covutil.WriteCounterFileContent(&counters); err != nil {
		// Runtime coverage is unavailable without instrumentation and initialization.
		return
	}
	// Save counters.Bytes() with the metadata from WriteMetaFileContent.
	// Output:
}

func ExampleClearCoverageCounters() {
	// Start a measurement interval in a program built with
	// go build -cover -covermode=atomic.
	if err := covutil.ClearCoverageCounters(); err != nil {
		// Runtime coverage is unavailable without instrumentation and initialization.
		return
	}
	// Run the workload, then call WriteCounterFileContent to capture its counters.
	// Output:
}

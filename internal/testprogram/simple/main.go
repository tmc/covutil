package main

import (
	"bytes"
	"fmt"
	"os"
	"runtime/coverage"
)

func main() {
	var meta bytes.Buffer
	if err := coverage.WriteMeta(&meta); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("metadata bytes: %d\n", meta.Len())
}

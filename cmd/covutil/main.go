// Command covutil provides utilities for working with Go coverage data.
package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	os.Exit(Main())
}

func Main() int {
	return MainWithArgs(os.Args[1:])
}

func MainWithArgs(args []string) int {
	fs := flag.NewFlagSet("covutil", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: covutil [command] [args...]\n")
		fmt.Fprintf(fs.Output(), "Commands:\n")
		fmt.Fprintf(fs.Output(), "  version    Print version information\n")
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 1
	}

	if fs.NArg() == 0 {
		fs.Usage()
		return 1
	}

	switch fs.Arg(0) {
	case "version":
		fmt.Printf("covutil version 0.1.0\n")
		return 0
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n", fs.Arg(0))
		return 1
	}
}

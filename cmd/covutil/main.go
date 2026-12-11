// Command covutil provides utilities for working with Go coverage data.
//
// Usage:
//
//	covutil <command> [args...]
//
// Commands:
//
//	op         Set operations on coverage directories (union, inter, sub)
//	query      Query coverage spans in coverage directories
//	version    Print version information
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(Main())
}

// Main runs the covutil CLI with os.Args[1:] and returns the exit status.
func Main() int {
	return MainWithArgs(os.Args[1:])
}

// MainWithArgs runs the covutil CLI with the given arguments and returns the exit status.
func MainWithArgs(args []string) int {
	return run(args, os.Stdout, os.Stderr)
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("covutil", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: covutil <command> [args...]\n\n")
		fmt.Fprintf(stderr, "Commands:\n")
		fmt.Fprintf(stderr, "  op         Set operations on coverage directories (union, inter, sub)\n")
		fmt.Fprintf(stderr, "  query      Query coverage spans in coverage directories\n")
		fmt.Fprintf(stderr, "  version    Print version information\n")
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if fs.NArg() == 0 {
		fs.Usage()
		return 2
	}

	switch fs.Arg(0) {
	case "op":
		return runOp(fs.Args()[1:], stdout, stderr)
	case "query":
		return runQuery(fs.Args()[1:], stdout, stderr)
	case "version":
		fmt.Fprintf(stdout, "covutil version 0.1.0\n")
		return 0
	default:
		fmt.Fprintf(stderr, "covutil: unknown command %q\n", fs.Arg(0))
		fs.Usage()
		return 2
	}
}

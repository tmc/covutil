package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
)

func main() {
	os.Exit(Main())
}

func Main() int {
	return MainWithArgs(os.Args[1:])
}

func MainWithArgs(args []string) int {
	fs := flag.NewFlagSet("covcompare", flag.ContinueOnError)
	
	var (
		legacyCov     = fs.String("legacy", "coverage/baselines/coverage-legacy.covtxt", "Legacy coverage file")
		scripttestCov = fs.String("scripttest", "coverage/scripttest/scriptest-merged.covtxt", "Scripttest coverage file")
		diffDir       = fs.String("diff-dir", "coverage/diff", "Directory to store diff results")
		verbose       = fs.Bool("verbose", false, "Enable verbose output")
		format        = fs.String("format", "text", "Output format: text, json, html")
		help          = fs.Bool("help", false, "Show help")
	)

	if err := fs.Parse(args); err != nil {
		return 1
	}

	if *help {
		printUsage()
		return 0
	}

	// Validate input files exist
	if _, err := os.Stat(*legacyCov); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Legacy coverage file not found: %s\n", *legacyCov)
		return 1
	}

	if _, err := os.Stat(*scripttestCov); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Scripttest coverage file not found: %s\n", *scripttestCov)
		return 1
	}

	// Create diff directory if it doesn't exist
	if err := os.MkdirAll(*diffDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating diff directory: %v\n", err)
		return 1
	}

	// Run the comparison using the experimental implementation
	cmdArgs := []string{
		"run", "./exp/cmd/covcompare/cmd",
		"-legacy", *legacyCov,
		"-scripttest", *scripttestCov,
		"-diff-dir", *diffDir,
	}

	if *verbose {
		fmt.Printf("Comparing coverage files:\n")
		fmt.Printf("  Legacy: %s\n", *legacyCov)
		fmt.Printf("  Scripttest: %s\n", *scripttestCov)
		fmt.Printf("  Output dir: %s\n", *diffDir)
		fmt.Printf("  Format: %s\n", *format)
		fmt.Println()
	}

	cmd := exec.Command("go", cmdArgs...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		return 1
	}

	if *verbose {
		fmt.Printf("\nComparison completed. Results stored in: %s\n", *diffDir)
	}

	return 0
}

func printUsage() {
	fmt.Println("Coverage Comparison Tool")
	fmt.Println()
	fmt.Println("Compare coverage between legacy and scripttest implementations to identify")
	fmt.Println("coverage gaps, differences, and migration opportunities.")
	fmt.Println()
	fmt.Println("Usage: covcompare [options]")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  -legacy <file>       Legacy coverage file")
	fmt.Println("                       (default: coverage/baselines/coverage-legacy.covtxt)")
	fmt.Println("  -scripttest <file>   Scripttest coverage file") 
	fmt.Println("                       (default: coverage/scripttest/scriptest-merged.covtxt)")
	fmt.Println("  -diff-dir <dir>      Directory to store diff results")
	fmt.Println("                       (default: coverage/diff)")
	fmt.Println("  -verbose             Enable verbose output")
	fmt.Println("  -format <format>     Output format: text, json, html")
	fmt.Println("                       (default: text)")
	fmt.Println("  -help               Show this help")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  covcompare                                    # Use default files")
	fmt.Println("  covcompare -legacy old.cov -scripttest new.cov # Compare specific files")
	fmt.Println("  covcompare -verbose -format json             # Verbose JSON output")
	fmt.Println()
	fmt.Println("Output:")
	fmt.Println("  The tool generates detailed comparison reports showing:")
	fmt.Println("  - Functions covered in legacy but not scripttest")
	fmt.Println("  - Functions covered in scripttest but not legacy")
	fmt.Println("  - Coverage percentage differences")
	fmt.Println("  - Line-by-line coverage analysis")
}
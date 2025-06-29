package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	os.Exit(Main())
}

func Main() int {
	return MainWithArgs(os.Args[1:])
}

func MainWithArgs(args []string) int {
	fs := flag.NewFlagSet("covdiff", flag.ContinueOnError)
	
	var (
		profile1  = fs.String("profile1", "", "First coverage profile to compare")
		profile2  = fs.String("profile2", "", "Second coverage profile to compare")
		output    = fs.String("output", "", "Output file for diff results (default: stdout)")
		format    = fs.String("format", "text", "Output format: text, json, html")
		context   = fs.Int("context", 3, "Number of context lines to show around differences")
		verbose   = fs.Bool("verbose", false, "Enable verbose output")
		help      = fs.Bool("help", false, "Show help")
	)

	if err := fs.Parse(args); err != nil {
		return 1
	}

	if *help {
		printUsage()
		return 0
	}

	// Handle positional arguments if flags not used
	positionalArgs := fs.Args()
	if *profile1 == "" && *profile2 == "" && len(positionalArgs) >= 2 {
		*profile1 = positionalArgs[0]
		*profile2 = positionalArgs[1]
	}

	if *profile1 == "" || *profile2 == "" {
		fmt.Fprintf(os.Stderr, "Error: Two coverage profiles must be specified\n\n")
		printUsage()
		return 1
	}

	// Validate input files exist
	if _, err := os.Stat(*profile1); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: First coverage profile not found: %s\n", *profile1)
		return 1
	}

	if _, err := os.Stat(*profile2); os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Error: Second coverage profile not found: %s\n", *profile2)
		return 1
	}

	if *verbose {
		fmt.Printf("Comparing coverage profiles:\n")
		fmt.Printf("  Profile 1: %s\n", *profile1)
		fmt.Printf("  Profile 2: %s\n", *profile2)
		fmt.Printf("  Format: %s\n", *format)
		fmt.Printf("  Context lines: %d\n", *context)
		if *output != "" {
			fmt.Printf("  Output: %s\n", *output)
		}
		fmt.Println()
	}

	// Create output directory if output file specified
	if *output != "" {
		if err := os.MkdirAll(filepath.Dir(*output), 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating output directory: %v\n", err)
			return 1
		}
	}

	// Run the diff using the experimental implementation
	cmd := exec.Command("go", "run", "./exp/cmd/covdiff/cmd", *profile1, *profile2)
	
	// Set up output redirection if specified
	if *output != "" {
		outFile, err := os.Create(*output)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating output file: %v\n", err)
			return 1
		}
		defer outFile.Close()
		cmd.Stdout = outFile
	} else {
		cmd.Stdout = os.Stdout
	}
	
	cmd.Stderr = os.Stderr

	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		return 1
	}

	if *verbose && *output != "" {
		fmt.Printf("\nDiff results written to: %s\n", *output)
	}

	return 0
}

func printUsage() {
	fmt.Println("Coverage Profile Diff Tool")
	fmt.Println()
	fmt.Println("Compare two coverage profiles and show the differences in coverage.")
	fmt.Println("Identifies lines that gained or lost coverage between test runs.")
	fmt.Println()
	fmt.Println("Usage: covdiff [options] <profile1> <profile2>")
	fmt.Println("   or: covdiff -profile1 <file1> -profile2 <file2> [options]")
	fmt.Println()
	fmt.Println("Options:")
	fmt.Println("  -profile1 <file>     First coverage profile to compare")
	fmt.Println("  -profile2 <file>     Second coverage profile to compare")
	fmt.Println("  -output <file>       Output file for diff results (default: stdout)")
	fmt.Println("  -format <format>     Output format: text, json, html (default: text)")
	fmt.Println("  -context <n>         Number of context lines around differences (default: 3)")
	fmt.Println("  -verbose             Enable verbose output")
	fmt.Println("  -help               Show this help")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  covdiff old.cov new.cov                     # Basic diff to stdout")
	fmt.Println("  covdiff -profile1 old.cov -profile2 new.cov # Same using flags")
	fmt.Println("  covdiff old.cov new.cov -output diff.txt    # Save to file")
	fmt.Println("  covdiff old.cov new.cov -format json        # JSON output")
	fmt.Println("  covdiff old.cov new.cov -context 5          # More context lines")
	fmt.Println()
	fmt.Println("Output:")
	fmt.Println("  The tool shows:")
	fmt.Println("  - Lines that gained coverage (+ indicators)")
	fmt.Println("  - Lines that lost coverage (- indicators)")
	fmt.Println("  - Coverage percentage changes")
	fmt.Println("  - Function-level coverage differences")
	fmt.Println("  - Summary statistics")
}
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
	fs := flag.NewFlagSet("covanalyze", flag.ContinueOnError)
	
	var (
		compare   = fs.Bool("compare", false, "Compare coverage between legacy and scripttest")
		analyze   = fs.Bool("analyze", false, "Run comprehensive coverage analysis")
		pattern   = fs.String("pattern", "", "Search for functions matching a pattern")
		missing   = fs.Bool("missing", false, "Show functions missing from scripttest coverage")
		uncovered = fs.Bool("uncovered", false, "Show uncovered functions")
		topTests  = fs.Bool("top-tests", false, "Show top tests by coverage contribution")
		goImpl    = fs.Bool("go", false, "Use Go-based implementation")
		help      = fs.Bool("help", false, "Show help")
	)

	if err := fs.Parse(args); err != nil {
		return 1
	}

	if *help || (!*compare && !*analyze && *pattern == "" && !*missing && !*uncovered && !*topTests) {
		printUsage()
		return 0
	}

	if *goImpl {
		// Use Go-based implementation
		return runGoImplementation(*compare, *analyze, *pattern, *missing, *uncovered, *topTests)
	}

	// Use shell-based implementation for compatibility
	return runShellImplementation(*compare, *analyze, *pattern, *missing, *uncovered, *topTests)
}

func printUsage() {
	fmt.Println("Coverage Analysis Tools")
	fmt.Println()
	fmt.Println("Usage: covanalyze [options]")
	fmt.Println()
	fmt.Println("Commands:")
	fmt.Println("  -compare                     Compare coverage between legacy and scripttest")
	fmt.Println("  -analyze                     Run comprehensive coverage analysis")
	fmt.Println("  -pattern <pattern>           Search for functions matching a pattern")
	fmt.Println("  -missing                     Show functions missing from scripttest coverage")
	fmt.Println("  -uncovered                   Show uncovered functions")
	fmt.Println("  -top-tests                   Show top tests by coverage contribution")
	fmt.Println("  -go                          Use Go-based implementation")
	fmt.Println("  -help                        Show this help")
	fmt.Println()
	fmt.Println("Examples:")
	fmt.Println("  covanalyze -compare          # Compare coverage between test types")
	fmt.Println("  covanalyze -analyze          # Run comprehensive analysis")
	fmt.Println("  covanalyze -pattern crypto   # Find crypto functions coverage")
}

func runGoImplementation(compare, analyze bool, pattern string, missing, uncovered, topTests bool) int {
	// TODO: Implement Go-based analysis
	fmt.Println("Go-based implementation not yet available")
	return 1
}

func runShellImplementation(compare, analyze bool, pattern string, missing, uncovered, topTests bool) int {
	// Delegate to existing experimental implementation
	args := []string{}
	
	if compare {
		args = append(args, "-compare")
	}
	if analyze {
		args = append(args, "-analyze")
	}
	if pattern != "" {
		args = append(args, "-pattern", pattern)
	}
	if missing {
		args = append(args, "-missing")
	}
	if uncovered {
		args = append(args, "-uncovered")
	}
	if topTests {
		args = append(args, "-top-tests")
	}

	cmd := exec.Command("go", append([]string{"run", "./exp/cmd/covanalyze/cmd"}, args...)...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	
	if err := cmd.Run(); err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return exitErr.ExitCode()
		}
		return 1
	}
	
	return 0
}
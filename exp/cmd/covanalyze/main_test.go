package covanalyze

import (
	"flag"
	"os"
	"testing"
)

func TestMain(t *testing.T) {
	// Test that Main() returns 0 for help
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"covanalyze", "-help"}
	// Reset flag for test
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	
	result := Main()
	if result != 0 {
		t.Errorf("Expected Main() to return 0 for help, got %d", result)
	}
}

func TestMainNoArgs(t *testing.T) {
	// Test that Main() returns 0 when no arguments provided (shows help)
	oldArgs := os.Args
	defer func() { os.Args = oldArgs }()

	os.Args = []string{"covanalyze"}
	// Reset flag for test
	flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
	
	result := Main()
	if result != 0 {
		t.Errorf("Expected Main() to return 0 for no args (help), got %d", result)
	}
}

func TestRunGoImplementation(t *testing.T) {
	tests := []struct {
		name        string
		compare     bool
		analyze     bool
		pattern     string
		missing     bool
		uncovered   bool
		topTests    bool
		expectedRet int
	}{
		{
			name:        "compare flag",
			compare:     true,
			expectedRet: 1, // Go implementation not available
		},
		{
			name:        "analyze flag",
			analyze:     true,
			expectedRet: 1,
		},
		{
			name:        "pattern flag",
			pattern:     "crypto",
			expectedRet: 1,
		},
		{
			name:        "missing flag",
			missing:     true,
			expectedRet: 1,
		},
		{
			name:        "uncovered flag",
			uncovered:   true,
			expectedRet: 1,
		},
		{
			name:        "topTests flag",
			topTests:    true,
			expectedRet: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := runGoImplementation(tt.compare, tt.analyze, tt.pattern, tt.missing, tt.uncovered, tt.topTests)
			if result != tt.expectedRet {
				t.Errorf("Expected runGoImplementation() to return %d, got %d", tt.expectedRet, result)
			}
		})
	}
}

func TestRunShellImplementation(t *testing.T) {
	tests := []struct {
		name        string
		compare     bool
		analyze     bool
		pattern     string
		missing     bool
		uncovered   bool
		topTests    bool
		expectedRet int
	}{
		{
			name:        "no flags set",
			expectedRet: 1, // Should return error for no valid command
		},
		{
			name:        "compare flag - will fail without makefile",
			compare:     true,
			expectedRet: 1, // Will fail because make command won't exist
		},
		{
			name:        "analyze flag - will fail without makefile",
			analyze:     true,
			expectedRet: 1,
		},
		{
			name:        "pattern flag - will fail without makefile",
			pattern:     "crypto",
			expectedRet: 1,
		},
		{
			name:        "missing flag - will fail without makefile",
			missing:     true,
			expectedRet: 1,
		},
		{
			name:        "uncovered flag - will fail without makefile",
			uncovered:   true,
			expectedRet: 1,
		},
		{
			name:        "topTests flag - will fail without makefile",
			topTests:    true,
			expectedRet: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := runShellImplementation(tt.compare, tt.analyze, tt.pattern, tt.missing, tt.uncovered, tt.topTests)
			if result != tt.expectedRet {
				t.Errorf("Expected runShellImplementation() to return %d, got %d", tt.expectedRet, result)
			}
		})
	}
}

func TestPrintUsage(t *testing.T) {
	// Test that printUsage doesn't panic
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("printUsage() panicked: %v", r)
		}
	}()
	
	printUsage()
}
package main

import (
	"fmt"
	"os"
)

func main() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	switch mode {
	case "simple":
		runSimpleAPI()
	case "highlevel":
		runHighLevelAPI()
	case "all":
		runSimpleAPI()
		runHighLevelAPI()
	default:
		fmt.Fprintf(os.Stderr, "usage: test-apis [simple|highlevel|all]\n")
		os.Exit(2)
	}
}

package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/tmc/covutil"
)

func runOp(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("covutil op", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: covutil op <subcommand> [-o dir] <dir1> <dir2> [...]\n\n")
		fmt.Fprintf(stderr, "Subcommands:\n")
		fmt.Fprintf(stderr, "  union    Merge coverage from two or more directories\n")
		fmt.Fprintf(stderr, "  inter    Intersect coverage from two or more directories\n")
		fmt.Fprintf(stderr, "  sub      Subtract coverage in dirB from dirA\n")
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

	subcmd := fs.Arg(0)
	switch subcmd {
	case "union", "inter", "sub":
		return runSetOp(subcmd, fs.Args()[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "covutil op: unknown subcommand %q\n", subcmd)
		fs.Usage()
		return 2
	}
}

func runSetOp(kind string, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("covutil op "+kind, flag.ContinueOnError)
	fs.SetOutput(stderr)
	outDir := fs.String("o", "", "output directory for binary coverage pod")
	fs.Usage = func() {
		if kind == "sub" {
			fmt.Fprintf(stderr, "Usage: covutil op sub [-o dir] <dirA> <dirB>\n")
		} else {
			fmt.Fprintf(stderr, "Usage: covutil op %s [-o dir] <dir1> <dir2> [...]\n", kind)
		}
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	dirs := fs.Args()
	if kind == "sub" {
		if len(dirs) != 2 {
			fmt.Fprintf(stderr, "covutil op sub: expected 2 directories, got %d\n", len(dirs))
			fs.Usage()
			return 2
		}
	} else if len(dirs) < 2 {
		fmt.Fprintf(stderr, "covutil op %s: expected at least 2 directories, got %d\n", kind, len(dirs))
		fs.Usage()
		return 2
	}

	profiles := make([]*covutil.Profile, 0, len(dirs))
	for _, dir := range dirs {
		p, err := loadMergedProfile(dir)
		if err != nil {
			fmt.Fprintf(stderr, "covutil op %s: %v\n", kind, err)
			return 1
		}
		profiles = append(profiles, p)
	}

	var (
		result *covutil.Profile
		err    error
	)
	switch kind {
	case "union":
		result, err = covutil.MergeProfiles(profiles...)
	case "inter":
		result, err = covutil.IntersectProfiles(profiles...)
	case "sub":
		result, err = covutil.SubtractProfile(profiles[0], profiles[1])
	}
	if err != nil {
		fmt.Fprintf(stderr, "covutil op %s: %v\n", kind, err)
		return 1
	}

	if *outDir != "" {
		if err := covutil.WriteProfileToDirectory(*outDir, result); err != nil {
			fmt.Fprintf(stderr, "covutil op %s: writing output: %v\n", kind, err)
			return 1
		}
		return 0
	}

	formatter := covutil.NewFormatter(result.Meta.Mode)
	if err := formatter.AddPodProfile(&covutil.Pod{Profile: result}); err != nil {
		fmt.Fprintf(stderr, "covutil op %s: formatting output: %v\n", kind, err)
		return 1
	}
	if err := formatter.WriteTextualReport(stdout, covutil.TextualReportOptions{}); err != nil {
		fmt.Fprintf(stderr, "covutil op %s: writing output: %v\n", kind, err)
		return 1
	}
	return 0
}

func loadMergedProfile(dir string) (*covutil.Profile, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", dir, err)
	}
	if len(set.Pods) == 0 {
		return nil, fmt.Errorf("no coverage data found in %s", dir)
	}
	merged, err := set.Merge()
	if err != nil {
		return nil, fmt.Errorf("merging pods in %s: %w", dir, err)
	}
	return merged.Profile, nil
}

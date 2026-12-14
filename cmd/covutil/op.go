package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"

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

	dirSets := make([]map[[16]byte]*covutil.Profile, 0, len(dirs))
	for _, dir := range dirs {
		profiles, err := loadDirProfiles(dir)
		if err != nil {
			fmt.Fprintf(stderr, "covutil op %s: %v\n", kind, err)
			return 1
		}
		dirSets = append(dirSets, profiles)
	}

	results, err := applySetOp(kind, dirSets)
	if err != nil {
		fmt.Fprintf(stderr, "covutil op %s: %v\n", kind, err)
		return 1
	}

	if *outDir != "" {
		for _, result := range results {
			if err := covutil.WriteProfileToDirectory(*outDir, result); err != nil {
				fmt.Fprintf(stderr, "covutil op %s: writing output: %v\n", kind, err)
				return 1
			}
		}
		return 0
	}

	if err := writeTextualProfiles(stdout, results); err != nil {
		fmt.Fprintf(stderr, "covutil op %s: %v\n", kind, err)
		return 1
	}
	return 0
}

func loadDirProfiles(dir string) (map[[16]byte]*covutil.Profile, error) {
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

	var all []*covutil.Profile
	var collect func([]*covutil.Pod)
	collect = func(pods []*covutil.Pod) {
		for _, pod := range pods {
			if pod == nil {
				continue
			}
			if pod.Profile != nil {
				all = append(all, pod.Profile)
			}
			if len(pod.SubPods) > 0 {
				collect(pod.SubPods)
			}
		}
	}
	collect(set.Pods)
	if len(all) == 0 {
		return nil, fmt.Errorf("no coverage data found in %s", dir)
	}

	grouped := make(map[[16]byte][]*covutil.Profile)
	for _, p := range all {
		grouped[p.Meta.FileHash] = append(grouped[p.Meta.FileHash], p)
	}

	hashes := make([][16]byte, 0, len(grouped))
	for h := range grouped {
		hashes = append(hashes, h)
	}
	sortHashes(hashes)

	merged := make(map[[16]byte]*covutil.Profile, len(grouped))
	for _, h := range hashes {
		p, err := covutil.MergeProfiles(grouped[h]...)
		if err != nil {
			return nil, fmt.Errorf("merging pods in %s: %w", dir, err)
		}
		merged[h] = p
	}
	if err := checkPackageModeConflicts([]map[[16]byte]*covutil.Profile{merged}); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return merged, nil
}

func applySetOp(kind string, dirSets []map[[16]byte]*covutil.Profile) ([]*covutil.Profile, error) {
	if err := checkPackageModeConflicts(dirSets); err != nil {
		return nil, err
	}

	switch kind {
	case "union":
		hashCounts := make(map[[16]byte]int)
		for _, set := range dirSets {
			for h := range set {
				hashCounts[h]++
			}
		}
		for _, set := range dirSets {
			shared := false
			for h := range set {
				if hashCounts[h] >= 2 {
					shared = true
					break
				}
			}
			if !shared {
				return nil, fmt.Errorf("no common coverage metadata across input directories")
			}
		}

		hashes := make([][16]byte, 0, len(hashCounts))
		for h := range hashCounts {
			hashes = append(hashes, h)
		}
		sortHashes(hashes)

		results := make([]*covutil.Profile, 0, len(hashes))
		for _, h := range hashes {
			var group []*covutil.Profile
			for _, set := range dirSets {
				if p, ok := set[h]; ok {
					group = append(group, p)
				}
			}
			p, err := covutil.MergeProfiles(group...)
			if err != nil {
				return nil, err
			}
			results = append(results, p)
		}
		return results, nil

	case "inter":
		var common [][16]byte
		for h := range dirSets[0] {
			inAll := true
			for _, set := range dirSets[1:] {
				if _, ok := set[h]; !ok {
					inAll = false
					break
				}
			}
			if inAll {
				common = append(common, h)
			}
		}
		if len(common) == 0 {
			return nil, fmt.Errorf("no common coverage metadata across input directories")
		}
		sortHashes(common)

		results := make([]*covutil.Profile, 0, len(common))
		for _, h := range common {
			group := make([]*covutil.Profile, len(dirSets))
			for i, set := range dirSets {
				group[i] = set[h]
			}
			p, err := covutil.IntersectProfiles(group...)
			if err != nil {
				return nil, err
			}
			results = append(results, p)
		}
		return results, nil

	case "sub":
		setA, setB := dirSets[0], dirSets[1]
		shared := false
		for h := range setA {
			if _, ok := setB[h]; ok {
				shared = true
				break
			}
		}
		if !shared {
			return nil, fmt.Errorf("no common coverage metadata across input directories")
		}

		hashes := sortedMapHashes(setA)
		results := make([]*covutil.Profile, 0, len(hashes))
		for _, h := range hashes {
			var (
				p   *covutil.Profile
				err error
			)
			if profB, ok := setB[h]; ok {
				p, err = covutil.SubtractProfile(setA[h], profB)
			} else {
				p, err = covutil.MergeProfiles(setA[h])
			}
			if err != nil {
				return nil, err
			}
			results = append(results, p)
		}
		return results, nil

	default:
		return nil, fmt.Errorf("unknown operation %q", kind)
	}
}

func checkPackageModeConflicts(dirSets []map[[16]byte]*covutil.Profile) error {
	pkgModes := make(map[string]map[covutil.CounterMode]bool)
	for _, set := range dirSets {
		for _, p := range set {
			for _, pkg := range p.Meta.Packages {
				modes := pkgModes[pkg.Path]
				if modes == nil {
					modes = make(map[covutil.CounterMode]bool)
					pkgModes[pkg.Path] = modes
				}
				modes[p.Meta.Mode] = true
			}
		}
	}

	var conflicts []string
	for pkgPath, modes := range pkgModes {
		if len(modes) > 1 {
			conflicts = append(conflicts, pkgPath)
		}
	}
	if len(conflicts) == 0 {
		return nil
	}
	sort.Strings(conflicts)
	pkgPath := conflicts[0]
	modeNames := make([]string, 0, len(pkgModes[pkgPath]))
	for m := range pkgModes[pkgPath] {
		modeNames = append(modeNames, m.String())
	}
	sort.Strings(modeNames)
	return fmt.Errorf("package %q has mismatched counter modes: %s", pkgPath, strings.Join(modeNames, ", "))
}

func writeTextualProfiles(w io.Writer, profiles []*covutil.Profile) error {
	if len(profiles) == 0 {
		return fmt.Errorf("no profiles to format")
	}
	seen := make(map[covutil.CounterMode]bool)
	var modeNames []string
	for _, p := range profiles {
		if !seen[p.Meta.Mode] {
			seen[p.Meta.Mode] = true
			modeNames = append(modeNames, p.Meta.Mode.String())
		}
	}
	if len(modeNames) > 1 {
		sort.Strings(modeNames)
		return fmt.Errorf("cannot format mixed counter modes (%s) as a single textual profile; use -o to write binary pods", strings.Join(modeNames, ", "))
	}

	formatter := covutil.NewFormatter(profiles[0].Meta.Mode)
	for _, p := range profiles {
		if err := formatter.AddPodProfile(&covutil.Pod{Profile: p}); err != nil {
			return fmt.Errorf("formatting output: %w", err)
		}
	}
	if err := formatter.WriteTextualReport(w, covutil.TextualReportOptions{}); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

func sortedMapHashes(m map[[16]byte]*covutil.Profile) [][16]byte {
	hashes := make([][16]byte, 0, len(m))
	for h := range m {
		hashes = append(hashes, h)
	}
	sortHashes(hashes)
	return hashes
}

func sortHashes(hashes [][16]byte) {
	slices.SortFunc(hashes, func(a, b [16]byte) int {
		return bytes.Compare(a[:], b[:])
	})
}

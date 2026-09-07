package main

import (
	"fmt"
	"os"

	"github.com/tmc/covutil"
	"github.com/tmc/covutil/synthetic"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: synthetic-demo output-directory")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("verified synthetic coverage pod")
}

func run(dir string) error {
	tracker := synthetic.NewBasicTracker()
	tracker.Track("sample.sh", "10", true)
	tracker.Track("sample.sh", "15", false)
	pod, err := tracker.GeneratePod()
	if err != nil {
		return err
	}
	if err := covutil.WritePodToDirectory(dir, pod); err != nil {
		return err
	}
	set, err := covutil.LoadCoverageSet(os.DirFS(dir))
	if err != nil {
		return err
	}
	if len(set.Pods) != 1 {
		return fmt.Errorf("got %d pods, want 1", len(set.Pods))
	}
	for key, want := range pod.Profile.Counters {
		got := set.Pods[0].Profile.Counters[key]
		var count uint32
		for _, c := range got {
			count += c
		}
		if len(want) != 1 || count != want[0] {
			return fmt.Errorf("%s: got %v, want %v", covutil.PkgFuncKeyString(key), got, want)
		}
	}
	return nil
}

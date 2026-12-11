package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tmc/covutil"
)

const querySchemaVersion = 1

type spanSpec struct {
	File      string
	StartLine int
	EndLine   int
}

type spanListFlag []spanSpec

func (s *spanListFlag) String() string {
	parts := make([]string, len(*s))
	for i, sp := range *s {
		parts[i] = fmt.Sprintf("%s:%d-%d", sp.File, sp.StartLine, sp.EndLine)
	}
	return strings.Join(parts, ",")
}

func (s *spanListFlag) Set(val string) error {
	for _, raw := range strings.Split(val, ",") {
		sp, err := parseSpanSpec(raw)
		if err != nil {
			return err
		}
		*s = append(*s, sp)
	}
	return nil
}

func parseSpanSpec(raw string) (spanSpec, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return spanSpec{}, fmt.Errorf("empty span")
	}
	colon := strings.LastIndexByte(raw, ':')
	if colon <= 0 || colon == len(raw)-1 {
		return spanSpec{}, fmt.Errorf("invalid span %q: expected file:start-end", raw)
	}
	file := raw[:colon]
	rangeStr := raw[colon+1:]

	var start, end int
	if dash := strings.IndexByte(rangeStr, '-'); dash >= 0 {
		if strings.ContainsRune(rangeStr[dash+1:], '-') {
			return spanSpec{}, fmt.Errorf("invalid span %q: expected file:start-end", raw)
		}
		var err error
		start, err = parsePositiveLine(rangeStr[:dash])
		if err != nil {
			return spanSpec{}, fmt.Errorf("invalid span %q: %w", raw, err)
		}
		end, err = parsePositiveLine(rangeStr[dash+1:])
		if err != nil {
			return spanSpec{}, fmt.Errorf("invalid span %q: %w", raw, err)
		}
		if end < start {
			return spanSpec{}, fmt.Errorf("invalid span %q: end line %d < start line %d", raw, end, start)
		}
	} else {
		var err error
		start, err = parsePositiveLine(rangeStr)
		if err != nil {
			return spanSpec{}, fmt.Errorf("invalid span %q: %w", raw, err)
		}
		end = start
	}

	return spanSpec{File: file, StartLine: start, EndLine: end}, nil
}

func parsePositiveLine(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid line number %q", s)
	}
	return n, nil
}

type spanQueryResult struct {
	SchemaVersion int          `json:"schema_version"`
	Spans         []spanResult `json:"spans"`
}

type spanResult struct {
	File      string `json:"file"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Covered   bool   `json:"covered"`
	HitCount  uint64 `json:"hit_count"`
}

func runQuery(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("covutil query", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var spans spanListFlag
	fs.Var(&spans, "span", "comma-separated file:start-end spans to check")
	asJSON := fs.Bool("json", false, "emit JSON output")
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: covutil query --span <file:start-end>[,...] [-json] <dir> [...]\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if len(spans) == 0 {
		fmt.Fprintf(stderr, "covutil query: -span is required\n")
		fs.Usage()
		return 2
	}
	dirs := fs.Args()
	if len(dirs) == 0 {
		fmt.Fprintf(stderr, "covutil query: expected at least 1 coverage directory\n")
		fs.Usage()
		return 2
	}

	var pods []*covutil.Pod
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			fmt.Fprintf(stderr, "covutil query: %v\n", err)
			return 1
		}
		if !info.IsDir() {
			fmt.Fprintf(stderr, "covutil query: %s is not a directory\n", dir)
			return 1
		}
		set, err := covutil.LoadCoverageSet(os.DirFS(dir))
		if err != nil {
			fmt.Fprintf(stderr, "covutil query: loading %s: %v\n", dir, err)
			return 1
		}
		if len(set.Pods) == 0 {
			fmt.Fprintf(stderr, "covutil query: no coverage data found in %s\n", dir)
			return 1
		}
		pods = append(pods, set.Pods...)
	}

	results := evaluateSpans(pods, spans)

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(spanQueryResult{
			SchemaVersion: querySchemaVersion,
			Spans:         results,
		}); err != nil {
			fmt.Fprintf(stderr, "covutil query: encoding json: %v\n", err)
			return 1
		}
		return 0
	}

	for _, r := range results {
		status := "uncovered"
		if r.Covered {
			status = "covered"
		}
		fmt.Fprintf(stdout, "%s:%d-%d %s (hits=%d)\n", r.File, r.StartLine, r.EndLine, status, r.HitCount)
	}
	return 0
}

func evaluateSpans(pods []*covutil.Pod, spans []spanSpec) []spanResult {
	results := make([]spanResult, len(spans))
	for i, sp := range spans {
		hits := spanHitCount(pods, sp)
		results[i] = spanResult{
			File:      sp.File,
			StartLine: sp.StartLine,
			EndLine:   sp.EndLine,
			Covered:   hits > 0,
			HitCount:  hits,
		}
	}
	return results
}

func spanHitCount(pods []*covutil.Pod, sp spanSpec) uint64 {
	var hits uint64
	var visit func([]*covutil.Pod)
	visit = func(list []*covutil.Pod) {
		for _, pod := range list {
			if pod == nil {
				continue
			}
			if pod.Profile != nil {
				hits += profileSpanHits(pod.Profile, sp)
			}
			if len(pod.SubPods) > 0 {
				visit(pod.SubPods)
			}
		}
	}
	visit(pods)
	return hits
}

func profileSpanHits(p *covutil.Profile, sp spanSpec) uint64 {
	var hits uint64
	for _, pkg := range p.Meta.Packages {
		keys := pkg.FunctionKeys()
		for fi, fn := range pkg.Functions {
			if !matchSpanFile(sp.File, pkg.Path, fn.SrcFile) {
				continue
			}
			counts := p.Counters[keys[fi]]
			if len(counts) == 0 {
				continue
			}
			if p.Meta.Granularity == covutil.GranularityFunc {
				if counts[0] == 0 {
					continue
				}
				for _, u := range fn.Units {
					if unitOverlaps(u, sp.StartLine, sp.EndLine) {
						hits += uint64(counts[0])
						break
					}
				}
				continue
			}
			for ui, u := range fn.Units {
				if ui < len(counts) && counts[ui] > 0 && unitOverlaps(u, sp.StartLine, sp.EndLine) {
					hits += uint64(counts[ui])
				}
			}
		}
	}
	return hits
}

func unitOverlaps(u covutil.CoverableUnit, startLine, endLine int) bool {
	return uint64(u.StartLine) <= uint64(endLine) && uint64(startLine) <= uint64(u.EndLine)
}

func matchSpanFile(queryFile, pkgPath, srcFile string) bool {
	q := cleanSlashPath(queryFile)
	s := cleanSlashPath(srcFile)
	if q == "" || s == "" {
		return false
	}
	if matchNormalizedPath(q, s) {
		return true
	}
	if pkgPath != "" && !strings.Contains(s, "/") {
		full := cleanSlashPath(pkgPath + "/" + s)
		return matchNormalizedPath(q, full)
	}
	return false
}

func cleanSlashPath(p string) string {
	p = filepath.ToSlash(p)
	p = path.Clean(p)
	p = strings.TrimPrefix(p, "./")
	if p == "." {
		return ""
	}
	return p
}

func matchNormalizedPath(query, candidate string) bool {
	if candidate == query {
		return true
	}
	return strings.HasSuffix(candidate, "/"+query)
}

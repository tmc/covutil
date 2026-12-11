package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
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

type whoHitsResult struct {
	SchemaVersion int            `json:"schema_version"`
	Query         string         `json:"query"`
	Matches       []whoHitsMatch `json:"matches"`
	SoleOwner     bool           `json:"sole_owner"`
}

type whoHitsMatch struct {
	Attributor string `json:"attributor"`
	Count      uint64 `json:"count"`
	File       string `json:"file"`
	StartLine  int    `json:"start_line"`
	EndLine    int    `json:"end_line"`
}

type uncoveredDiffResult struct {
	SchemaVersion  int             `json:"schema_version"`
	TotalLines     int             `json:"total_lines"`
	CoveredCount   int             `json:"covered_count"`
	UncoveredCount int             `json:"uncovered_count"`
	Covered        []diffLineEntry `json:"covered"`
	Uncovered      []diffLineEntry `json:"uncovered"`
}

type diffLineEntry struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	HitCount uint64 `json:"hit_count"`
}

type do178bObservation struct {
	Test  string      `json:"test"`
	Block do178bBlock `json:"block"`
}

type do178bBlock struct {
	File        string `json:"file"`
	StartLine   int    `json:"start_line"`
	StartColumn int    `json:"start_column"`
	EndLine     int    `json:"end_line"`
	EndColumn   int    `json:"end_column"`
	Statements  int    `json:"statements"`
	Count       int    `json:"count"`
}

type labeledPod struct {
	Attributor string
	Profile    *covutil.Profile
}

type queryCommandManifest struct {
	SchemaVersion int      `json:"schema_version"`
	Index         int      `json:"index"`
	Cmd           string   `json:"cmd"`
	Args          []string `json:"args"`
	ExitCode      int      `json:"exit_code"`
	PodStatus     string   `json:"pod_status"`
	PodError      string   `json:"pod_error,omitempty"`
}

func runQuery(args []string, stdout, stderr io.Writer) int {
	return runQueryWithStdin(args, os.Stdin, stdout, stderr)
}

func runQueryWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("covutil query", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var spans spanListFlag
	fs.Var(&spans, "span", "comma-separated file:start-end spans to check")
	asJSON := fs.Bool("json", false, "emit JSON output")
	whoHits := fs.String("who-hits", "", "find attributors hitting file:line or file:start-end")
	uncoveredDiff := fs.String("uncovered-diff", "", "check unified diff file (or - for stdin) for uncovered lines")
	format := fs.String("format", "", "output format: text, json, or do178b-observations")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: covutil query [flags] <dir> [...]\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	switch *format {
	case "", "text", "json", "do178b-observations":
	default:
		fmt.Fprintf(stderr, "covutil query: unknown format %q\n", *format)
		fs.Usage()
		return 2
	}

	modes := 0
	if len(spans) > 0 {
		modes++
	}
	if *whoHits != "" {
		modes++
	}
	if *uncoveredDiff != "" {
		modes++
	}
	if modes > 1 {
		fmt.Fprintf(stderr, "covutil query: -span, -who-hits, and -uncovered-diff are mutually exclusive\n")
		fs.Usage()
		return 2
	}
	if modes == 0 && *format != "do178b-observations" {
		fmt.Fprintf(stderr, "covutil query: one of -span, -who-hits, -uncovered-diff, or -format=do178b-observations is required\n")
		fs.Usage()
		return 2
	}

	var whoHitsSpec spanSpec
	if *whoHits != "" {
		var err error
		whoHitsSpec, err = parseSpanSpec(*whoHits)
		if err != nil {
			fmt.Fprintf(stderr, "covutil query: -who-hits: %v\n", err)
			return 2
		}
	}

	dirs := fs.Args()
	if len(dirs) == 0 {
		fmt.Fprintf(stderr, "covutil query: expected at least 1 coverage directory\n")
		fs.Usage()
		return 2
	}

	if *format == "do178b-observations" {
		return runQueryObservations(dirs, spans, *whoHits != "", whoHitsSpec, *uncoveredDiff, stdin, stdout, stderr)
	}
	effectiveFormat := *format
	if *asJSON {
		effectiveFormat = "json"
	}
	if *whoHits != "" {
		return runQueryWhoHits(dirs, *whoHits, whoHitsSpec, effectiveFormat, stdout, stderr)
	}
	if *uncoveredDiff != "" {
		return runQueryUncoveredDiff(dirs, *uncoveredDiff, effectiveFormat, stdin, stdout, stderr)
	}
	return runQuerySpan(dirs, spans, effectiveFormat == "json", stdout, stderr)
}

func runQuerySpan(dirs []string, spans []spanSpec, asJSON bool, stdout, stderr io.Writer) int {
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

	if asJSON {
		return writeJSON(stdout, stderr, spanQueryResult{
			SchemaVersion: querySchemaVersion,
			Spans:         results,
		})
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

func runQueryWhoHits(dirs []string, rawQuery string, sp spanSpec, format string, stdout, stderr io.Writer) int {
	pods, err := loadLabeledPods(dirs)
	if err != nil {
		fmt.Fprintf(stderr, "covutil query: %v\n", err)
		return 1
	}

	res := evaluateWhoHits(pods, rawQuery, sp)
	if format == "text" {
		for _, m := range res.Matches {
			fmt.Fprintf(stdout, "%s\t%s:%d-%d\tcount=%d\n", m.Attributor, m.File, m.StartLine, m.EndLine, m.Count)
		}
		return 0
	}
	return writeJSON(stdout, stderr, res)
}

func runQueryUncoveredDiff(dirs []string, diffPath, format string, stdin io.Reader, stdout, stderr io.Writer) int {
	diffLines, err := readDiffLines(diffPath, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "covutil query: %v\n", err)
		return 1
	}

	pods, err := loadLabeledPods(dirs)
	if err != nil {
		fmt.Fprintf(stderr, "covutil query: %v\n", err)
		return 1
	}

	res := evaluateUncoveredDiff(pods, diffLines)
	if format == "text" {
		for _, e := range res.Uncovered {
			fmt.Fprintf(stdout, "%s:%d uncovered (hits=%d)\n", e.File, e.Line, e.HitCount)
		}
		for _, e := range res.Covered {
			fmt.Fprintf(stdout, "%s:%d covered (hits=%d)\n", e.File, e.Line, e.HitCount)
		}
		return 0
	}
	return writeJSON(stdout, stderr, res)
}

func runQueryObservations(dirs []string, spans []spanSpec, hasWhoHits bool, whoHitsSpec spanSpec, diffPath string, stdin io.Reader, stdout, stderr io.Writer) int {
	var filterSpans []spanSpec
	switch {
	case hasWhoHits:
		filterSpans = []spanSpec{whoHitsSpec}
	case len(spans) > 0:
		filterSpans = spans
	case diffPath != "":
		diffLines, err := readDiffLines(diffPath, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "covutil query: %v\n", err)
			return 1
		}
		filterSpans = make([]spanSpec, len(diffLines))
		for i, dl := range diffLines {
			filterSpans[i] = spanSpec{File: dl.File, StartLine: dl.Line, EndLine: dl.Line}
		}
	}

	pods, err := loadLabeledPods(dirs)
	if err != nil {
		fmt.Fprintf(stderr, "covutil query: %v\n", err)
		return 1
	}

	obs := collectObservations(pods, filterSpans)
	return writeJSON(stdout, stderr, obs)
}

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "covutil query: encoding json: %v\n", err)
		return 1
	}
	return 0
}

type discoveredPodDir struct {
	attributor string
	dir        string
}

func loadLabeledPods(dirs []string) ([]labeledPod, error) {
	loader := covutil.NewBatchLoader()
	var pods []labeledPod

	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a directory", dir)
		}

		discovered, primeDirs, err := discoverPodDirs(dir)
		if err != nil {
			return nil, err
		}
		if len(discovered) == 0 {
			return nil, fmt.Errorf("no coverage data found in %s", dir)
		}
		for _, pdir := range primeDirs {
			if _, err := loader.LoadPodDir(pdir); err != nil {
				return nil, fmt.Errorf("loading %s: %w", pdir, err)
			}
		}
		for _, item := range discovered {
			p, err := loader.LoadPodDir(item.dir)
			if err != nil {
				return nil, fmt.Errorf("loading %s: %w", item.dir, err)
			}
			pods = append(pods, labeledPod{
				Attributor: item.attributor,
				Profile:    p,
			})
		}
	}
	return pods, nil
}

func discoverPodDirs(root string) ([]discoveredPodDir, []string, error) {
	hasMeta, hasCounters, err := inspectCoverageDir(root)
	if err != nil {
		return nil, nil, err
	}
	if hasCounters {
		return []discoveredPodDir{{
			attributor: attributorForDir(root, ""),
			dir:        root,
		}}, nil, nil
	}

	var primeDirs []string
	if hasMeta {
		primeDirs = append(primeDirs, root)
	}

	var discovered []discoveredPodDir
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !d.IsDir() || p == root {
			return nil
		}
		subMeta, subCounters, err := inspectCoverageDir(p)
		if err != nil {
			return err
		}
		if subMeta || subCounters {
			discovered = append(discovered, discoveredPodDir{
				attributor: attributorForDir(p, root),
				dir:        p,
			})
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	if len(discovered) == 0 && hasMeta {
		return []discoveredPodDir{{
			attributor: attributorForDir(root, ""),
			dir:        root,
		}}, nil, nil
	}
	return discovered, primeDirs, nil
}

func inspectCoverageDir(dir string) (hasMeta, hasCounters bool, err error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, false, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "covmeta.") {
			hasMeta = true
		} else if strings.HasPrefix(name, "covcounters.") {
			hasCounters = true
		}
	}
	return hasMeta, hasCounters, nil
}

func attributorForDir(dir, root string) string {
	label := filepath.Base(dir)
	if root != "" {
		if rel, err := filepath.Rel(root, dir); err == nil && rel != "." && rel != "" {
			label = filepath.ToSlash(rel)
		}
	}
	if m, ok := readQueryManifest(dir); ok {
		if cmdStr := formatManifestCommand(m); cmdStr != "" {
			return label + ": " + cmdStr
		}
	}
	return label
}

func readQueryManifest(dir string) (queryCommandManifest, bool) {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return queryCommandManifest{}, false
	}
	var m queryCommandManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return queryCommandManifest{}, false
	}
	return m, true
}

func formatManifestCommand(m queryCommandManifest) string {
	cmd := strings.TrimSpace(m.Cmd)
	if cmd == "" {
		return ""
	}
	if len(m.Args) == 0 {
		return cmd
	}
	return cmd + " " + strings.Join(m.Args, " ")
}

func evaluateWhoHits(pods []labeledPod, rawQuery string, sp spanSpec) whoHitsResult {
	matches := make([]whoHitsMatch, 0)
	owners := make(map[string]struct{})

	for _, lp := range pods {
		if lp.Profile == nil {
			continue
		}
		for _, pkg := range lp.Profile.Meta.Packages {
			keys := pkg.FunctionKeys()
			for fi, fn := range pkg.Functions {
				if !matchSpanFile(sp.File, pkg.Path, fn.SrcFile) {
					continue
				}
				counts := lp.Profile.Counters[keys[fi]]
				if len(counts) == 0 {
					continue
				}
				srcFile := resolvedSrcFile(pkg.Path, fn.SrcFile)
				if lp.Profile.Meta.Granularity == covutil.GranularityFunc {
					if counts[0] == 0 {
						continue
					}
					for _, u := range fn.Units {
						if unitOverlaps(u, sp.StartLine, sp.EndLine) {
							matches = append(matches, whoHitsMatch{
								Attributor: lp.Attributor,
								Count:      uint64(counts[0]),
								File:       srcFile,
								StartLine:  int(u.StartLine),
								EndLine:    int(u.EndLine),
							})
							owners[lp.Attributor] = struct{}{}
							break
						}
					}
					continue
				}
				for ui, u := range fn.Units {
					if ui < len(counts) && counts[ui] > 0 && unitOverlaps(u, sp.StartLine, sp.EndLine) {
						matches = append(matches, whoHitsMatch{
							Attributor: lp.Attributor,
							Count:      uint64(counts[ui]),
							File:       srcFile,
							StartLine:  int(u.StartLine),
							EndLine:    int(u.EndLine),
						})
						owners[lp.Attributor] = struct{}{}
					}
				}
			}
		}
	}

	sort.Slice(matches, func(i, j int) bool {
		if matches[i].Count != matches[j].Count {
			return matches[i].Count > matches[j].Count
		}
		if matches[i].Attributor != matches[j].Attributor {
			return matches[i].Attributor < matches[j].Attributor
		}
		if matches[i].File != matches[j].File {
			return matches[i].File < matches[j].File
		}
		if matches[i].StartLine != matches[j].StartLine {
			return matches[i].StartLine < matches[j].StartLine
		}
		return matches[i].EndLine < matches[j].EndLine
	})

	return whoHitsResult{
		SchemaVersion: querySchemaVersion,
		Query:         rawQuery,
		Matches:       matches,
		SoleOwner:     len(owners) == 1,
	}
}

type diffLine struct {
	File string
	Line int
}

func readDiffLines(diffPath string, stdin io.Reader) ([]diffLine, error) {
	var r io.Reader
	if diffPath == "-" {
		r = stdin
	} else {
		f, err := os.Open(diffPath)
		if err != nil {
			return nil, fmt.Errorf("opening diff %s: %w", diffPath, err)
		}
		defer f.Close()
		r = f
	}
	return parseUnifiedDiff(r)
}

func parseUnifiedDiff(r io.Reader) ([]diffLine, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var lines []diffLine
	var curFile string
	inHunk := false
	curNewLine := 0

	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "diff "):
			curFile = ""
			inHunk = false
		case strings.HasPrefix(line, "--- "):
			inHunk = false
		case strings.HasPrefix(line, "+++ "):
			inHunk = false
			curFile = parseDiffTargetPath(line[4:])
		case strings.HasPrefix(line, "@@ "):
			if curFile == "" {
				inHunk = false
				continue
			}
			newStart, ok := parseHunkNewStart(line)
			if !ok {
				inHunk = false
				continue
			}
			curNewLine = newStart
			inHunk = true
		case inHunk && strings.HasPrefix(line, "+"):
			lines = append(lines, diffLine{File: curFile, Line: curNewLine})
			curNewLine++
		case inHunk && strings.HasPrefix(line, " "):
			curNewLine++
		case inHunk && (strings.HasPrefix(line, "-") || strings.HasPrefix(line, "\\")):
			// Deleted line or "\ No newline at end of file": does not advance new line.
		default:
			inHunk = false
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading diff: %w", err)
	}
	return lines, nil
}

func parseDiffTargetPath(raw string) string {
	if tab := strings.IndexByte(raw, '\t'); tab >= 0 {
		raw = raw[:tab]
	}
	raw = strings.TrimSpace(raw)
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		if unq, err := strconv.Unquote(raw); err == nil {
			raw = unq
		}
	}
	if raw == "" || raw == "/dev/null" {
		return ""
	}
	raw = strings.TrimPrefix(raw, "b/")
	return cleanSlashPath(raw)
}

func parseHunkNewStart(header string) (int, bool) {
	// Format: @@ -oldStart[,oldCount] +newStart[,newCount] @@...
	plus := strings.Index(header, " +")
	if plus < 0 {
		return 0, false
	}
	rest := header[plus+2:]
	end := strings.IndexAny(rest, ", ")
	if end >= 0 {
		rest = rest[:end]
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func evaluateUncoveredDiff(pods []labeledPod, diffLines []diffLine) uncoveredDiffResult {
	covered := make([]diffLineEntry, 0)
	uncovered := make([]diffLineEntry, 0)

	for _, dl := range diffLines {
		sp := spanSpec{File: dl.File, StartLine: dl.Line, EndLine: dl.Line}
		var hits uint64
		for _, lp := range pods {
			if lp.Profile != nil {
				hits += profileSpanHits(lp.Profile, sp)
			}
		}
		entry := diffLineEntry{
			File:     dl.File,
			Line:     dl.Line,
			HitCount: hits,
		}
		if hits > 0 {
			covered = append(covered, entry)
		} else {
			uncovered = append(uncovered, entry)
		}
	}

	return uncoveredDiffResult{
		SchemaVersion:  querySchemaVersion,
		TotalLines:     len(diffLines),
		CoveredCount:   len(covered),
		UncoveredCount: len(uncovered),
		Covered:        covered,
		Uncovered:      uncovered,
	}
}

func collectObservations(pods []labeledPod, filterSpans []spanSpec) []do178bObservation {
	obs := make([]do178bObservation, 0)
	for _, lp := range pods {
		if lp.Profile == nil {
			continue
		}
		for _, pkg := range lp.Profile.Meta.Packages {
			keys := pkg.FunctionKeys()
			for fi, fn := range pkg.Functions {
				counts := lp.Profile.Counters[keys[fi]]
				if len(counts) == 0 {
					continue
				}
				srcFile := resolvedSrcFile(pkg.Path, fn.SrcFile)
				for ui, u := range fn.Units {
					var c uint32
					if lp.Profile.Meta.Granularity == covutil.GranularityFunc {
						c = counts[0]
					} else if ui < len(counts) {
						c = counts[ui]
					}
					if c == 0 {
						continue
					}
					if len(filterSpans) > 0 && !unitMatchesAnySpan(pkg.Path, fn.SrcFile, u, filterSpans) {
						continue
					}
					obs = append(obs, do178bObservation{
						Test: lp.Attributor,
						Block: do178bBlock{
							File:        srcFile,
							StartLine:   int(u.StartLine),
							StartColumn: int(u.StartCol),
							EndLine:     int(u.EndLine),
							EndColumn:   int(u.EndCol),
							Statements:  int(u.NumStmt),
							Count:       int(c),
						},
					})
				}
			}
		}
	}

	sort.Slice(obs, func(i, j int) bool {
		if obs[i].Test != obs[j].Test {
			return obs[i].Test < obs[j].Test
		}
		if obs[i].Block.File != obs[j].Block.File {
			return obs[i].Block.File < obs[j].Block.File
		}
		if obs[i].Block.StartLine != obs[j].Block.StartLine {
			return obs[i].Block.StartLine < obs[j].Block.StartLine
		}
		if obs[i].Block.StartColumn != obs[j].Block.StartColumn {
			return obs[i].Block.StartColumn < obs[j].Block.StartColumn
		}
		if obs[i].Block.EndLine != obs[j].Block.EndLine {
			return obs[i].Block.EndLine < obs[j].Block.EndLine
		}
		return obs[i].Block.EndColumn < obs[j].Block.EndColumn
	})

	return obs
}

func unitMatchesAnySpan(pkgPath, srcFile string, u covutil.CoverableUnit, spans []spanSpec) bool {
	for _, sp := range spans {
		if matchSpanFile(sp.File, pkgPath, srcFile) && unitOverlaps(u, sp.StartLine, sp.EndLine) {
			return true
		}
	}
	return false
}

func resolvedSrcFile(pkgPath, srcFile string) string {
	s := cleanSlashPath(srcFile)
	if pkgPath != "" && s != "" && !strings.Contains(s, "/") {
		return cleanSlashPath(pkgPath + "/" + s)
	}
	return s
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

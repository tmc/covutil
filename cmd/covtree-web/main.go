// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Covtree-web is a standalone web server for interactive coverage data exploration.
//
// Usage:
//
//	covtree-web [flags]
//
// The flags are:
//
//	-i directory              input directory to scan recursively for coverage data
//	-baseline directory       baseline coverage directory for diff view
//	-scripts glob             glob pattern for scripttest txtar files
//	-script-coverage directory override per-script coverage dir (default: coverage/ next to scripts)
//	-src directory            source directory for source-level coverage view (default .)
//	-http address             HTTP server address (default :8080)
//	-title string             custom title for the web interface
//	-open                     open browser automatically after starting server
//	-watch                    watch directory for changes and reload automatically
//
// Basic usage:
//
//	covtree-web -i=./coverage -open
//
// With diff view comparing current coverage against a baseline:
//
//	covtree-web -i=./coverage -baseline=./baseline-cov
//
// Full example with script attribution (coverage auto-discovered from testdata/coverage/):
//
//	covtree-web -i=./coverage -baseline=./baseline-cov \
//	    -scripts='./testdata/*.txtar' \
//	    -http=:9000 -title="My Project Coverage" -open -watch
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/tmc/covutil/covtree"
	"github.com/tmc/covutil/covtree/attribution"
)

var (
	inputDir    = flag.String("i", "", "input directory to scan recursively for coverage data")
	baselineDir = flag.String("baseline", "", "baseline coverage directory for diff view")
	scriptsGlob    = flag.String("scripts", "", "glob pattern for scripttest txtar files")
	scriptCovDir   = flag.String("script-coverage", "", "directory with per-script coverage subdirs")
	srcDir      = flag.String("src", ".", "source directory for source-level coverage view")
	httpAddr    = flag.String("http", ":8080", "HTTP server address")
	title       = flag.String("title", "Coverage Report", "custom title for the web interface")
	openBrowser = flag.Bool("open", false, "open browser automatically after starting server")
	watch       = flag.Bool("watch", false, "watch directory for changes and reload automatically")
)

func main() {
	log.SetPrefix("covtree-web: ")
	log.SetFlags(0)

	flag.Usage = usage
	flag.Parse()

	if *inputDir == "" {
		fmt.Fprintf(os.Stderr, "covtree-web: must specify input directory with -i flag\n")
		flag.Usage()
		os.Exit(2)
	}

	// Validate directory exists
	if _, err := os.Stat(*inputDir); os.IsNotExist(err) {
		log.Fatalf("input directory does not exist: %s", *inputDir)
	}

	// Load coverage data from nested repository and text profiles.
	tree := covtree.NewCoverageTree()
	log.Printf("loading coverage data from %s...", *inputDir)
	if err := tree.LoadFromNestedRepository(*inputDir); err != nil {
		log.Printf("warning: %v", err)
	}

	// Also load any text coverage profiles (.cov files) recursively.
	filepath.WalkDir(*inputDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if filepath.Ext(p) == ".cov" {
			if err := tree.LoadFromProfile(p); err != nil {
				log.Printf("warning: failed to load profile %s: %v", p, err)
			} else {
				log.Printf("loaded profile %s", filepath.Base(p))
			}
		}
		return nil
	})

	if len(tree.Packages) == 0 {
		log.Fatalf("no coverage data found in %s", *inputDir)
	}

	// Load baseline if specified
	var baselineTree *covtree.CoverageTree
	var diff *covtree.CoverageDiff
	if *baselineDir != "" {
		if _, err := os.Stat(*baselineDir); os.IsNotExist(err) {
			log.Fatalf("baseline directory does not exist: %s", *baselineDir)
		}
		baselineTree = covtree.NewCoverageTree()
		log.Printf("loading baseline coverage data from %s...", *baselineDir)
		if err := baselineTree.LoadFromNestedRepository(*baselineDir); err != nil {
			log.Fatalf("failed to load baseline coverage data: %v", err)
		}
		diff = tree.Diff(baselineTree)
		log.Printf("computed diff: %+.1f%% overall delta", diff.Summary.Delta*100)
	}

	// Load scripts if specified
	var scriptMap map[string]*ScriptInfo
	var attrGraph *attribution.Graph
	if *scriptsGlob != "" {
		covDir := *scriptCovDir
		if covDir == "" {
			// Auto-discover coverage/ directory next to scripts.
			dir := filepath.Dir(*scriptsGlob)
			candidate := filepath.Join(dir, "coverage")
			if st, err := os.Stat(candidate); err == nil && st.IsDir() {
				covDir = candidate
			}
		}
		var err error
		scriptMap, attrGraph, err = loadScriptsWithAttribution(*scriptsGlob, tree, covDir)
		if err != nil {
			log.Fatalf("failed to load scripts: %v", err)
		}
		log.Printf("loaded %d scripts", len(scriptMap))
	}

	// Detect module path from go.mod in source directory for source view.
	modPath := detectModulePath(*srcDir)
	if modPath != "" {
		log.Printf("source view enabled: module %s at %s", modPath, *srcDir)
	}

	// Create web server
	server := &WebServer{
		Title:      *title,
		HTTPAddr:   *httpAddr,
		SrcDir:     *srcDir,
		ModulePath: modPath,
	}
	server.state.Store(&ServerState{
		Tree:        tree,
		Baseline:    baselineTree,
		Scripts:     scriptMap,
		Diff:        diff,
		Attribution: attrGraph,
	})

	// Set up file watching if requested
	var watchedServer *WatchedWebServer
	if *watch {
		var err error
		watchedServer, err = NewWatchedWebServer(server, *inputDir)
		if err != nil {
			log.Fatalf("failed to create watcher: %v", err)
		}
		defer watchedServer.Close()

		ctx := context.Background()
		if err := watchedServer.StartWatching(ctx); err != nil {
			log.Fatalf("failed to start watching: %v", err)
		}
	}

	// Set up HTTP handlers
	mux := http.NewServeMux()
	server.SetupRoutes(mux)

	httpServer := &http.Server{
		Addr:    *httpAddr,
		Handler: mux,
	}

	ln, err := net.Listen("tcp", *httpAddr)
	if err != nil {
		log.Fatalf("listen %s: %v", *httpAddr, err)
	}

	listenURL := formatListenURL(ln.Addr().String())
	log.Printf("loaded %d packages from %s", len(server.State().Tree.Packages), *inputDir)
	if *watch {
		log.Printf("serving coverage web interface at %s (with auto-reload)", listenURL)
	} else {
		log.Printf("serving coverage web interface at %s", listenURL)
	}

	// Open browser if requested
	if *openBrowser {
		go func() {
			time.Sleep(500 * time.Millisecond) // Give server time to start
			openURL(listenURL)
		}()
	}

	if err := httpServer.Serve(ln); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `Covtree-web is a standalone web server for interactive coverage data exploration.

Usage:

	covtree-web [flags]

The flags are:

	-i directory              input directory to scan recursively for coverage data
	-baseline directory       baseline coverage directory for diff view
	-scripts glob             glob pattern for scripttest txtar files
	-script-coverage directory override per-script coverage dir (default: coverage/ next to scripts)
	-src directory            source directory for source-level coverage view (default .)
	-http address             HTTP server address (default :8080)
	-title string             custom title for the web interface
	-open                     open browser automatically after starting server
	-watch                    watch directory for changes and reload automatically

Examples:

	covtree-web -i=./coverage -open
	covtree-web -i=./coverage -baseline=./baseline-cov
	covtree-web -i=./coverage -baseline=./baseline-cov \
	    -scripts='./testdata/*.txtar' \
	    -http=:9000 -title="My Project Coverage" -open -watch
`)
}

// ServerState holds all immutable state for a single snapshot of coverage data.
// It is replaced atomically when coverage data is reloaded.
type ServerState struct {
	Tree        *covtree.CoverageTree
	Baseline    *covtree.CoverageTree // nil when no -baseline flag
	Scripts     map[string]*ScriptInfo // nil when no -scripts flag
	Diff        *covtree.CoverageDiff
	Attribution *attribution.Graph // nil when no attribution data loaded
}

// WebServer handles HTTP requests for coverage data visualization
type WebServer struct {
	state      atomic.Pointer[ServerState]
	Title      string
	HTTPAddr   string
	SrcDir     string // source directory for source-level coverage view
	ModulePath string // module path from go.mod (empty disables source view)
}

// State returns the current server state snapshot.
func (s *WebServer) State() *ServerState { return s.state.Load() }

// SetupRoutes configures HTTP routes for the web server
func (s *WebServer) SetupRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/summary", s.handleAPISummary)
	mux.HandleFunc("/api/packages", s.handleAPIPackages)
	mux.HandleFunc("/api/package/", s.handleAPIPackage)
	mux.HandleFunc("/api/diff", s.handleAPIDiff)
	mux.HandleFunc("/api/scripts", s.handleAPIScripts)
	mux.HandleFunc("/api/attributors", s.handleAPIAttributors)
	mux.HandleFunc("/api/source", s.handleAPISource)
	mux.HandleFunc("/api/diff/source", s.handleAPIDiffSource)
	mux.HandleFunc("/api/health", s.handleAPIHealth)
	mux.HandleFunc("/favicon.ico", s.handleFavicon)
}

var parsedIndexTemplate = template.Must(template.New("index").Funcs(template.FuncMap{
	"mult": func(a, b float64) float64 { return a * b },
}).Parse(indexTemplate))

func writeJSON(w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("json encode error: %v", err)
	}
}

func (s *WebServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}

	state := s.State()
	data := struct {
		Title       string
		Summary     any
		HasBaseline bool
		HasScripts  bool
		ScriptCount int
		HasSource   bool
	}{
		Title:       s.Title,
		Summary:     state.Tree.Summary(),
		HasBaseline: state.Baseline != nil,
		HasScripts:  state.Scripts != nil && len(state.Scripts) > 0,
		ScriptCount: len(state.Scripts),
		HasSource:   s.ModulePath != "",
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := parsedIndexTemplate.Execute(w, data); err != nil {
		log.Printf("template error: %v", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
	}
}

func (s *WebServer) handleAPISummary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, s.State().Tree.Summary())
}

func (s *WebServer) handleAPIPackages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	filterObj, err := parseFilterFromQuery(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": err.Error()})
		return
	}
	packages := s.State().Tree.FilterPackages(filterObj)
	if packages == nil {
		packages = []*covtree.PackageNode{}
	}
	writeJSON(w, packages)
}

func (s *WebServer) handleAPIPackage(w http.ResponseWriter, r *http.Request) {
	packagePath := strings.TrimPrefix(r.URL.Path, "/api/package/")
	pkg := s.State().Tree.GetPackage(packagePath)
	if pkg == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, pkg)
}

func (s *WebServer) handleAPIHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	writeJSON(w, map[string]any{
		"status":         "ok",
		"total_packages": len(s.State().Tree.Packages),
		"title":          s.Title,
		"timestamp":      time.Now().Unix(),
	})
}

func (s *WebServer) handleAPIDiff(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	state := s.State()
	if state.Diff == nil {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]string{
			"error": "no baseline configured; use -baseline flag",
		})
		return
	}

	pkg := r.URL.Query().Get("package")
	if pkg != "" {
		pd, ok := state.Diff.Packages[pkg]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]string{
				"error": "package not found in diff",
			})
			return
		}
		writeJSON(w, pd)
		return
	}

	// ?detail=full returns summary + all package diffs in one response.
	if r.URL.Query().Get("detail") == "full" {
		type fullDiff struct {
			Summary  covtree.DiffSummary    `json:"summary"`
			Packages []*covtree.PackageDiff `json:"packages"`
		}
		fd := fullDiff{
			Summary:  state.Diff.Summary,
			Packages: make([]*covtree.PackageDiff, 0, len(state.Diff.Packages)),
		}
		for _, pd := range state.Diff.Packages {
			fd.Packages = append(fd.Packages, pd)
		}
		writeJSON(w, fd)
		return
	}

	writeJSON(w, state.Diff.Summary)
}

func (s *WebServer) handleAPIScripts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	state := s.State()
	if state.Scripts == nil {
		writeJSON(w, []struct{}{})
		return
	}

	name := r.URL.Query().Get("name")
	if name != "" {
		info, ok := state.Scripts[name]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]string{
				"error": "script not found",
			})
			return
		}
		writeJSON(w, info)
		return
	}

	// Return summary list of all scripts.
	type scriptSummary struct {
		Name         string `json:"name"`
		LineCount    int    `json:"line_count"`
		PackageCount int    `json:"package_count"`
	}
	list := make([]scriptSummary, 0, len(state.Scripts))
	for _, info := range state.Scripts {
		list = append(list, scriptSummary{
			Name:         info.Name,
			LineCount:    len(info.Lines),
			PackageCount: len(info.Packages),
		})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	writeJSON(w, list)
}

type attributorEntry struct {
	Kind    attribution.AttributorKind `json:"kind"`
	ID      string                     `json:"id"`
	Display string                     `json:"display,omitempty"`
	Parent  string                     `json:"parent,omitempty"`
	Count   uint32                     `json:"count"`
}

type attributorsResponse struct {
	File        string            `json:"file"`
	Line        int               `json:"line"`
	Attributors []attributorEntry `json:"attributors"`
	SoleOwner   bool              `json:"sole_owner"`
}

func (s *WebServer) handleAPIAttributors(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	file := r.URL.Query().Get("file")
	if file == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": "file parameter required"})
		return
	}

	line, err := strconv.Atoi(r.URL.Query().Get("line"))
	if err != nil || line <= 0 {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": "line parameter must be a positive integer"})
		return
	}

	entries := collectLineAttributors(s.State().Attribution, file, uint32(line))
	writeJSON(w, attributorsResponse{
		File:        file,
		Line:        line,
		Attributors: entries,
		SoleOwner:   len(entries) == 1,
	})
}

func collectLineAttributors(g *attribution.Graph, file string, line uint32) []attributorEntry {
	if g == nil {
		return []attributorEntry{}
	}
	type attrKey struct {
		kind attribution.AttributorKind
		id   string
	}
	byAttr := make(map[attrKey]attributorEntry)
	for _, bk := range g.Blocks() {
		if !matchBlockFile(bk.File, file) || line < bk.StartLine || line > bk.EndLine {
			continue
		}
		for _, e := range g.EdgesByBlock(bk) {
			if e.Count == 0 {
				continue
			}
			k := attrKey{kind: e.Attributor.Kind, id: e.Attributor.ID}
			if prev, ok := byAttr[k]; !ok || e.Count > prev.Count {
				byAttr[k] = attributorEntry{
					Kind:    e.Attributor.Kind,
					ID:      e.Attributor.ID,
					Display: e.Attributor.Display,
					Parent:  e.Attributor.Parent,
					Count:   e.Count,
				}
			}
		}
	}
	entries := make([]attributorEntry, 0, len(byAttr))
	for _, entry := range byAttr {
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Count != entries[j].Count {
			return entries[i].Count > entries[j].Count
		}
		if entries[i].Kind != entries[j].Kind {
			return entries[i].Kind < entries[j].Kind
		}
		if entries[i].Parent != entries[j].Parent {
			return entries[i].Parent < entries[j].Parent
		}
		return entries[i].ID < entries[j].ID
	})
	return entries
}

func normalizeBlockPath(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = path.Clean(p)
	p = strings.TrimPrefix(p, "./")
	p = strings.TrimPrefix(p, "/")
	if p == "." {
		return ""
	}
	return p
}

func matchBlockFile(blockFile, query string) bool {
	bf := normalizeBlockPath(blockFile)
	q := normalizeBlockPath(query)
	if bf == "" || q == "" {
		return false
	}
	if bf == q {
		return true
	}
	return strings.HasSuffix(bf, "/"+q)
}

func formatListenURL(addr string) string {
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	if addr == "" {
		return "http://localhost"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func isWithinDir(baseDir, targetPath string) bool {
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func isFileInTrees(file string, trees ...*covtree.CoverageTree) bool {
	for _, tree := range trees {
		if tree == nil {
			continue
		}
		for _, pkg := range tree.Packages {
			for _, fn := range pkg.Functions {
				if matchBlockFile(fn.File, file) {
					return true
				}
			}
		}
	}
	return false
}

func (s *WebServer) readSourceFile(file string, trees ...*covtree.CoverageTree) ([]byte, int, string) {
	relPath := file
	if strings.HasPrefix(file, s.ModulePath+"/") {
		relPath = strings.TrimPrefix(file, s.ModulePath+"/")
	}

	absDir, err := filepath.Abs(s.SrcDir)
	if err != nil {
		return nil, http.StatusInternalServerError, "invalid source directory"
	}
	absPath := filepath.Join(absDir, filepath.FromSlash(relPath))
	if !isWithinDir(absDir, absPath) {
		return nil, http.StatusForbidden, "path outside source directory"
	}

	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return nil, http.StatusNotFound, "source directory not found"
	}
	realPath, err := filepath.EvalSymlinks(absPath)
	if err != nil {
		if os.IsNotExist(err) {
			if !isFileInTrees(file, trees...) {
				return nil, http.StatusForbidden, "file not in coverage data"
			}
			return nil, http.StatusNotFound, "file not found"
		}
		return nil, http.StatusForbidden, "path outside source directory"
	}
	if !isWithinDir(realDir, realPath) {
		return nil, http.StatusForbidden, "path outside source directory"
	}

	if !isFileInTrees(file, trees...) {
		return nil, http.StatusForbidden, "file not in coverage data"
	}

	src, err := os.ReadFile(realPath)
	if err != nil {
		return nil, http.StatusNotFound, "file not found"
	}
	return src, http.StatusOK, ""
}

func (s *WebServer) handleAPISource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	if s.ModulePath == "" {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]string{
			"error": "source view unavailable (no go.mod found in -src directory)",
		})
		return
	}

	file := r.URL.Query().Get("file")
	if file == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": "file parameter required"})
		return
	}

	state := s.State()
	src, status, errMsg := s.readSourceFile(file, state.Tree)
	if status != http.StatusOK {
		w.WriteHeader(status)
		writeJSON(w, map[string]string{"error": errMsg})
		return
	}

	// Collect coverage blocks for this file from all packages.
	type block struct {
		StartLine uint32 `json:"start_line"`
		StartCol  uint32 `json:"start_col"`
		EndLine   uint32 `json:"end_line"`
		EndCol    uint32 `json:"end_col"`
		Count     uint32 `json:"count"`
	}
	blocks := []block{}
	for _, pkg := range state.Tree.Packages {
		for _, fn := range pkg.Functions {
			if !matchBlockFile(fn.File, file) {
				continue
			}
			for _, u := range fn.Units {
				blocks = append(blocks, block{
					StartLine: u.StartLine,
					StartCol:  u.StartCol,
					EndLine:   u.EndLine,
					EndCol:    u.EndCol,
					Count:     u.Count,
				})
			}
		}
	}

	writeJSON(w, map[string]any{
		"file":   file,
		"source": string(src),
		"blocks": blocks,
	})
}

func (s *WebServer) handleAPIDiffSource(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	state := s.State()
	if state.Baseline == nil {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]string{
			"error": "no baseline configured; use -baseline flag",
		})
		return
	}

	if s.ModulePath == "" {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]string{
			"error": "source view unavailable (no go.mod found in -src directory)",
		})
		return
	}

	file := r.URL.Query().Get("file")
	if file == "" {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": "file parameter required"})
		return
	}

	src, status, errMsg := s.readSourceFile(file, state.Tree, state.Baseline)
	if status != http.StatusOK {
		w.WriteHeader(status)
		writeJSON(w, map[string]string{"error": errMsg})
		return
	}

	type block struct {
		StartLine uint32 `json:"start_line"`
		StartCol  uint32 `json:"start_col"`
		EndLine   uint32 `json:"end_line"`
		EndCol    uint32 `json:"end_col"`
		Count     uint32 `json:"count"`
	}

	collectBlocks := func(tree *covtree.CoverageTree) []block {
		blocks := []block{}
		for _, pkg := range tree.Packages {
			for _, fn := range pkg.Functions {
				if !matchBlockFile(fn.File, file) {
					continue
				}
				for _, u := range fn.Units {
					blocks = append(blocks, block{
						StartLine: u.StartLine,
						StartCol:  u.StartCol,
						EndLine:   u.EndLine,
						EndCol:    u.EndCol,
						Count:     u.Count,
					})
				}
			}
		}
		return blocks
	}

	writeJSON(w, map[string]any{
		"file":            file,
		"source":          string(src),
		"baseline_blocks": collectBlocks(state.Baseline),
		"current_blocks":  collectBlocks(state.Tree),
	})
}

// detectModulePath reads go.mod from dir and returns the module path.
func detectModulePath(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		if idx := strings.Index(line, "//"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module") && len(line) > len("module") && (line[len("module")] == ' ' || line[len("module")] == '\t') {
			mod := strings.TrimSpace(line[len("module"):])
			if uq, err := strconv.Unquote(mod); err == nil {
				return uq
			}
			return mod
		}
	}
	return ""
}

func (s *WebServer) handleFavicon(w http.ResponseWriter, r *http.Request) {
	// Return a simple SVG favicon
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32">
		<rect width="32" height="32" fill="#0f1419"/>
		<text x="16" y="22" font-family="monospace" font-size="14" text-anchor="middle" fill="white">C</text>
	</svg>`))
}

func parseFilterFromQuery(r *http.Request) (covtree.Filter, error) {
	filterObj := covtree.Filter{}

	if pattern := r.URL.Query().Get("pattern"); pattern != "" {
		filterObj.PackagePattern = pattern
	}

	if minCov := r.URL.Query().Get("min_coverage"); minCov != "" {
		f, err := strconv.ParseFloat(minCov, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return covtree.Filter{}, fmt.Errorf("invalid min_coverage: %q", minCov)
		}
		filterObj.MinCoverage = f
	}

	if maxCov := r.URL.Query().Get("max_coverage"); maxCov != "" {
		f, err := strconv.ParseFloat(maxCov, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return covtree.Filter{}, fmt.Errorf("invalid max_coverage: %q", maxCov)
		}
		filterObj.MaxCoverage = f
		filterObj.HasMaxCoverage = true
	}

	return filterObj, nil
}

// openURL opens the specified URL in the default browser
func openURL(url string) {
	var err error
	switch runtime.GOOS {
	case "linux":
		err = exec.Command("xdg-open", url).Start()
	case "windows":
		err = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		err = exec.Command("open", url).Start()
	default:
		err = fmt.Errorf("unsupported platform")
	}
	if err != nil {
		log.Printf("failed to open browser: %v", err)
	} else {
		log.Printf("opened browser to %s", url)
	}
}

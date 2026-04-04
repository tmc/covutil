package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tmc/covutil/covtree"
)

// newTestTree builds a CoverageTree with two packages for testing.
func newTestTree() *covtree.CoverageTree {
	tree := covtree.NewCoverageTree()
	tree.Packages["example.com/foo"] = &covtree.PackageNode{
		ImportPath:   "example.com/foo",
		Name:         "foo",
		TotalLines:   100,
		CoveredLines: 80,
		CoverageRate: 0.8,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "Foo",
				File:         "foo.go",
				TotalLines:   50,
				CoveredLines: 40,
				CoverageRate: 0.8,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 1, Count: 1, Covered: true},
					{StartLine: 6, StartCol: 1, EndLine: 10, EndCol: 1, Count: 0, Covered: false},
				},
			},
			{
				Name:         "Bar",
				File:         "foo.go",
				TotalLines:   50,
				CoveredLines: 40,
				CoverageRate: 0.8,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 11, StartCol: 1, EndLine: 15, EndCol: 1, Count: 3, Covered: true},
				},
			},
		},
	}
	tree.Packages["example.com/bar"] = &covtree.PackageNode{
		ImportPath:   "example.com/bar",
		Name:         "bar",
		TotalLines:   50,
		CoveredLines: 10,
		CoverageRate: 0.2,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "Baz",
				File:         "bar.go",
				TotalLines:   50,
				CoveredLines: 10,
				CoverageRate: 0.2,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 1, StartCol: 1, EndLine: 10, EndCol: 1, Count: 1, Covered: true},
				},
			},
		},
	}
	return tree
}

// newBaselineTree builds a slightly different tree to produce a meaningful diff.
func newBaselineTree() *covtree.CoverageTree {
	tree := covtree.NewCoverageTree()
	tree.Packages["example.com/foo"] = &covtree.PackageNode{
		ImportPath:   "example.com/foo",
		Name:         "foo",
		TotalLines:   100,
		CoveredLines: 40,
		CoverageRate: 0.4,
		Functions: []*covtree.FunctionNode{
			{
				Name:         "Foo",
				File:         "foo.go",
				TotalLines:   50,
				CoveredLines: 20,
				CoverageRate: 0.4,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 1, Count: 1, Covered: true},
					{StartLine: 6, StartCol: 1, EndLine: 10, EndCol: 1, Count: 0, Covered: false},
				},
			},
			{
				Name:         "Bar",
				File:         "foo.go",
				TotalLines:   50,
				CoveredLines: 20,
				CoverageRate: 0.4,
				Units: []covtree.CoverableUnitNode{
					{StartLine: 11, StartCol: 1, EndLine: 15, EndCol: 1, Count: 0, Covered: false},
				},
			},
		},
	}
	// example.com/bar exists only in current, not baseline — tests "added package" path.
	return tree
}

func newTestScripts() map[string]*ScriptInfo {
	return map[string]*ScriptInfo{
		"test_basic": {
			Name: "test_basic",
			Lines: []ScriptLine{
				{Number: 1, Text: "# basic test", Kind: "comment"},
				{Number: 2, Text: "exec echo hello", Kind: "command"},
			},
			Packages: []string{"example.com/foo"},
		},
		"test_advanced": {
			Name: "test_advanced",
			Lines: []ScriptLine{
				{Number: 1, Text: "exec go test ./...", Kind: "command"},
			},
			Packages: []string{"example.com/foo", "example.com/bar"},
		},
	}
}

// setupServer creates a WebServer with the given state and returns an httptest.Server.
func setupServer(t *testing.T, state *ServerState) *httptest.Server {
	t.Helper()
	ws := &WebServer{Title: "Integration Test", HTTPAddr: ":0"}
	ws.state.Store(state)
	mux := http.NewServeMux()
	ws.SetupRoutes(mux)
	return httptest.NewServer(mux)
}

func getJSON(t *testing.T, url string, v any) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	if v != nil {
		if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
			t.Fatalf("decode %s: %v", url, err)
		}
	}
	return resp
}

func TestIntegrationSummary(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	var summary map[string]any
	resp := getJSON(t, ts.URL+"/api/summary", &summary)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if _, ok := summary["CoverageRate"]; !ok {
		t.Error("summary missing CoverageRate field")
	}
	if pkgs, ok := summary["TotalPackages"]; !ok || pkgs.(float64) != 2 {
		t.Errorf("TotalPackages = %v, want 2", pkgs)
	}
}

func TestIntegrationPackages(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	var packages []map[string]any
	getJSON(t, ts.URL+"/api/packages", &packages)
	if len(packages) != 2 {
		t.Fatalf("got %d packages, want 2", len(packages))
	}

	// Test with filter
	var filtered []map[string]any
	getJSON(t, ts.URL+"/api/packages?min_coverage=0.5", &filtered)
	if len(filtered) != 1 {
		t.Errorf("filtered packages = %d, want 1 (only foo >= 0.5)", len(filtered))
	}
}

func TestIntegrationPackageDetail(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	var pkg map[string]any
	resp := getJSON(t, ts.URL+"/api/package/example.com/foo", &pkg)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if pkg["ImportPath"] != "example.com/foo" {
		t.Errorf("ImportPath = %v", pkg["ImportPath"])
	}

	// Non-existent package
	resp2, err := http.Get(ts.URL + "/api/package/example.com/nope")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 404 {
		t.Errorf("missing package status = %d, want 404", resp2.StatusCode)
	}
}

func TestIntegrationDiffNoBaseline(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/diff")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 404 {
		t.Errorf("diff without baseline: status = %d, want 404", resp.StatusCode)
	}
}

func TestIntegrationDiffWithBaseline(t *testing.T) {
	current := newTestTree()
	baseline := newBaselineTree()
	diff := current.Diff(baseline)
	ts := setupServer(t, &ServerState{
		Tree:     current,
		Baseline: baseline,
		Diff:     diff,
	})
	defer ts.Close()

	// Summary-only response
	var summary covtree.DiffSummary
	resp := getJSON(t, ts.URL+"/api/diff", &summary)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if summary.Delta == 0 {
		t.Error("expected non-zero delta between current and baseline")
	}

	// Full detail response
	var full struct {
		Summary  covtree.DiffSummary   `json:"summary"`
		Packages []covtree.PackageDiff `json:"packages"`
	}
	getJSON(t, ts.URL+"/api/diff?detail=full", &full)
	if len(full.Packages) == 0 {
		t.Fatal("detail=full returned no packages")
	}
	if full.Summary.Delta == 0 {
		t.Error("full summary delta should be non-zero")
	}

	// Per-package diff
	var pkgDiff covtree.PackageDiff
	getJSON(t, ts.URL+"/api/diff?package=example.com/foo", &pkgDiff)
	if pkgDiff.ImportPath != "example.com/foo" {
		t.Errorf("package diff ImportPath = %q", pkgDiff.ImportPath)
	}
	if pkgDiff.Delta == 0 {
		t.Error("expected non-zero delta for example.com/foo")
	}
	if len(pkgDiff.Functions) == 0 {
		t.Error("expected function-level diffs")
	}

	// Non-existent package in diff
	resp2, err := http.Get(ts.URL + "/api/diff?package=example.com/nope")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 404 {
		t.Errorf("missing diff package: status = %d, want 404", resp2.StatusCode)
	}
}

func TestIntegrationScriptsNone(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	var scripts []any
	getJSON(t, ts.URL+"/api/scripts", &scripts)
	if len(scripts) != 0 {
		t.Errorf("expected empty scripts list, got %d", len(scripts))
	}
}

func TestIntegrationScriptsWithData(t *testing.T) {
	tree := newTestTree()
	scripts := newTestScripts()
	ts := setupServer(t, &ServerState{Tree: tree, Scripts: scripts})
	defer ts.Close()

	// List all scripts
	var list []struct {
		Name         string `json:"name"`
		LineCount    int    `json:"line_count"`
		PackageCount int    `json:"package_count"`
	}
	getJSON(t, ts.URL+"/api/scripts", &list)
	if len(list) != 2 {
		t.Fatalf("scripts list = %d, want 2", len(list))
	}
	// Sorted by name
	if list[0].Name != "test_advanced" {
		t.Errorf("first script = %q, want test_advanced (sorted)", list[0].Name)
	}

	// Single script detail
	var info ScriptInfo
	resp := getJSON(t, ts.URL+"/api/scripts?name=test_basic", &info)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if info.Name != "test_basic" {
		t.Errorf("script name = %q", info.Name)
	}
	if len(info.Lines) != 2 {
		t.Errorf("script lines = %d, want 2", len(info.Lines))
	}

	// Non-existent script
	resp2, err := http.Get(ts.URL + "/api/scripts?name=nope")
	if err != nil {
		t.Fatal(err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != 404 {
		t.Errorf("missing script: status = %d, want 404", resp2.StatusCode)
	}
}

func TestIntegrationScriptsWithPerCommandCoverage(t *testing.T) {
	tree := newTestTree()
	scripts := map[string]*ScriptInfo{
		"test_cmds": {
			Name: "test_cmds",
			Lines: []ScriptLine{
				{Number: 1, Text: "# test with per-cmd coverage", Kind: "comment"},
				{Number: 2, Text: "exec myapp init", Kind: "command", Coverage: []PackageCoverage{
					{ImportPath: "example.com/foo", CoverageRate: 0.8, CoveredLines: 80, TotalLines: 100},
				}},
				{Number: 3, Text: "exec myapp run", Kind: "command", Coverage: []PackageCoverage{
					{ImportPath: "example.com/foo", CoverageRate: 0.5, CoveredLines: 50, TotalLines: 100},
					{ImportPath: "example.com/bar", CoverageRate: 0.3, CoveredLines: 15, TotalLines: 50},
				}},
				{Number: 4, Text: "stdout ok", Kind: "command"},
			},
			Packages: []string{"example.com/foo", "example.com/bar"},
		},
	}
	ts := setupServer(t, &ServerState{Tree: tree, Scripts: scripts})
	defer ts.Close()

	var info struct {
		Name  string `json:"name"`
		Lines []struct {
			Number   int `json:"number"`
			Coverage []struct {
				ImportPath   string  `json:"import_path"`
				CoverageRate float64 `json:"coverage_rate"`
				CoveredLines int     `json:"covered_lines"`
				TotalLines   int     `json:"total_lines"`
			} `json:"coverage"`
		} `json:"lines"`
	}
	getJSON(t, ts.URL+"/api/scripts?name=test_cmds", &info)

	if len(info.Lines) != 4 {
		t.Fatalf("lines = %d, want 4", len(info.Lines))
	}

	// Line 1 (comment) — no coverage.
	if len(info.Lines[0].Coverage) != 0 {
		t.Error("comment line should have no coverage")
	}

	// Line 2 (exec myapp init) — 1 package.
	if len(info.Lines[1].Coverage) != 1 {
		t.Fatalf("line 2 coverage = %d, want 1", len(info.Lines[1].Coverage))
	}
	if info.Lines[1].Coverage[0].ImportPath != "example.com/foo" {
		t.Errorf("line 2 coverage[0] = %q", info.Lines[1].Coverage[0].ImportPath)
	}

	// Line 3 (exec myapp run) — 2 packages.
	if len(info.Lines[2].Coverage) != 2 {
		t.Fatalf("line 3 coverage = %d, want 2", len(info.Lines[2].Coverage))
	}

	// Line 4 (stdout) — no coverage.
	if len(info.Lines[3].Coverage) != 0 {
		t.Error("stdout line should have no coverage")
	}
}

func TestIntegrationHealth(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	var health map[string]any
	getJSON(t, ts.URL+"/api/health", &health)
	if health["status"] != "ok" {
		t.Errorf("health status = %v", health["status"])
	}
	if health["total_packages"].(float64) != 2 {
		t.Errorf("total_packages = %v, want 2", health["total_packages"])
	}
}

func TestIntegrationIndex(t *testing.T) {
	tree := newTestTree()
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Errorf("index status = %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("index content-type = %q", ct)
	}
}

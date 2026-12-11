package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/covutil"
	"github.com/tmc/covutil/covtree"
	"github.com/tmc/covutil/covtree/attribution"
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

func writeSyntheticPkgProfile(t *testing.T, dir, pkgPath string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := &covutil.Profile{
		Meta: covutil.MetaFile{
			Mode:        covutil.ModeCount,
			Granularity: covutil.GranularityBlock,
			Packages: []covutil.PackageMeta{
				{
					Path:       pkgPath,
					Name:       filepath.Base(pkgPath),
					ModulePath: "example.com",
					Functions: []covutil.FuncDesc{
						{
							PackagePath: pkgPath,
							FuncName:    "Run",
							SrcFile:     pkgPath + "/run.go",
							Units: []covutil.CoverableUnit{
								{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 2},
							},
						},
					},
				},
			},
		},
		Counters: map[covutil.PkgFuncKey][]uint32{
			{PkgPath: pkgPath, FuncName: "Run"}: {1},
		},
	}
	if err := covutil.WriteProfileToDirectory(dir, p); err != nil {
		t.Fatalf("WriteProfileToDirectory(%s): %v", dir, err)
	}
}

func writeTestManifest(t *testing.T, dir string, m commandManifest) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestIntegrationScriptsManifestAlignment(t *testing.T) {
	root := t.TempDir()
	scriptsDir := filepath.Join(root, "scripts")
	covRoot := filepath.Join(root, "cov")
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	scriptContent := `# Script with skipped [cond], negated ! exec, executed [cond], and background &
[windows] exec myapp skipped
! exec myapp fail --bad
[unix] exec myapp run
exec myapp serve &
wait
`
	if err := os.WriteFile(filepath.Join(scriptsDir, "align.txtar"), []byte(scriptContent), 0o644); err != nil {
		t.Fatal(err)
	}

	scriptCovDir := filepath.Join(covRoot, "align")

	// cmd-0: "! exec myapp fail --bad" (line 3) — line 2 was skipped by [windows].
	cmd0 := filepath.Join(scriptCovDir, "cmd-0")
	writeSyntheticPkgProfile(t, cmd0, "example.com/failpkg")
	writeTestManifest(t, cmd0, commandManifest{
		Index:     0,
		Cmd:       "exec",
		Args:      []string{"myapp", "fail", "--bad"},
		ExitCode:  2,
		PodStatus: "ok",
	})

	// cmd-1: "[unix] exec myapp run" (line 4)
	cmd1 := filepath.Join(scriptCovDir, "cmd-1")
	writeSyntheticPkgProfile(t, cmd1, "example.com/runpkg")
	writeTestManifest(t, cmd1, commandManifest{
		Index:     1,
		Cmd:       "exec",
		Args:      []string{"myapp", "run"},
		ExitCode:  0,
		PodStatus: "ok",
	})

	// cmd-2: "exec myapp serve &" (line 5)
	cmd2 := filepath.Join(scriptCovDir, "cmd-2")
	writeSyntheticPkgProfile(t, cmd2, "example.com/servepkg")
	writeTestManifest(t, cmd2, commandManifest{
		Index:     2,
		Cmd:       "exec",
		Args:      []string{"myapp", "serve"},
		ExitCode:  0,
		PodStatus: "ok",
	})

	scripts, err := loadScripts(filepath.Join(scriptsDir, "*.txtar"), nil, covRoot)
	if err != nil {
		t.Fatalf("loadScripts: %v", err)
	}

	ts := setupServer(t, &ServerState{Tree: newTestTree(), Scripts: scripts})
	defer ts.Close()

	var info ScriptInfo
	resp := getJSON(t, ts.URL+"/api/scripts?name=align", &info)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if len(info.Lines) != 6 {
		t.Fatalf("lines = %d, want 6", len(info.Lines))
	}

	// Line 2 ("[windows] exec myapp skipped"): skipped, must have no coverage.
	if len(info.Lines[1].Coverage) != 0 {
		t.Errorf("line 2 (skipped [cond] exec) got coverage %+v, want none", info.Lines[1].Coverage)
	}
	// Line 3 ("! exec myapp fail --bad"): example.com/failpkg.
	if len(info.Lines[2].Coverage) != 1 || info.Lines[2].Coverage[0].ImportPath != "example.com/failpkg" {
		t.Errorf("line 3 (! exec) coverage = %+v, want example.com/failpkg", info.Lines[2].Coverage)
	}
	// Line 4 ("[unix] exec myapp run"): example.com/runpkg.
	if len(info.Lines[3].Coverage) != 1 || info.Lines[3].Coverage[0].ImportPath != "example.com/runpkg" {
		t.Errorf("line 4 ([cond] exec) coverage = %+v, want example.com/runpkg", info.Lines[3].Coverage)
	}
	// Line 5 ("exec myapp serve &"): example.com/servepkg.
	if len(info.Lines[4].Coverage) != 1 || info.Lines[4].Coverage[0].ImportPath != "example.com/servepkg" {
		t.Errorf("line 5 (exec &) coverage = %+v, want example.com/servepkg", info.Lines[4].Coverage)
	}
	// Line 6 ("wait"): no coverage.
	if len(info.Lines[5].Coverage) != 0 {
		t.Errorf("line 6 (wait) got coverage %+v, want none", info.Lines[5].Coverage)
	}
}

func writeBlockProfile(t *testing.T, dir, pkgPath, srcFile string, units []covutil.CoverableUnit, counts []uint32) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := &covutil.Profile{
		Meta: covutil.MetaFile{
			Mode:        covutil.ModeCount,
			Granularity: covutil.GranularityBlock,
			Packages: []covutil.PackageMeta{
				{
					Path:       pkgPath,
					Name:       filepath.Base(pkgPath),
					ModulePath: "example.com",
					Functions: []covutil.FuncDesc{
						{
							PackagePath: pkgPath,
							FuncName:    "Run",
							SrcFile:     srcFile,
							Units:       units,
						},
					},
				},
			},
		},
		Counters: map[covutil.PkgFuncKey][]uint32{
			{PkgPath: pkgPath, FuncName: "Run"}: counts,
		},
	}
	if err := covutil.WriteProfileToDirectory(dir, p); err != nil {
		t.Fatalf("WriteProfileToDirectory(%s): %v", dir, err)
	}
}

func TestIntegrationAPIAttributors(t *testing.T) {
	root := t.TempDir()
	scriptsDir := filepath.Join(root, "scripts")
	covRoot := filepath.Join(root, "cov")
	if err := os.MkdirAll(scriptsDir, 0o755); err != nil {
		t.Fatal(err)
	}

	alphaScript := "exec myapp init\nexec myapp run\n"
	betaScript := "exec myapp check\n"
	if err := os.WriteFile(filepath.Join(scriptsDir, "alpha.txtar"), []byte(alphaScript), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptsDir, "beta.txtar"), []byte(betaScript), 0o644); err != nil {
		t.Fatal(err)
	}

	const (
		pkgPath = "example.com/app"
		srcFile = "example.com/app/app.go"
	)
	units := []covutil.CoverableUnit{
		{StartLine: 1, StartCol: 1, EndLine: 5, EndCol: 2, NumStmt: 2},
		{StartLine: 10, StartCol: 1, EndLine: 15, EndCol: 2, NumStmt: 2},
		{StartLine: 20, StartCol: 1, EndLine: 25, EndCol: 2, NumStmt: 2},
		{StartLine: 30, StartCol: 1, EndLine: 35, EndCol: 2, NumStmt: 2},
	}

	// alpha cmd-0 hits block 0 (count 2) and block 1 (count 1).
	alphaCmd0 := filepath.Join(covRoot, "alpha", "cmd-0")
	writeBlockProfile(t, alphaCmd0, pkgPath, srcFile, units, []uint32{2, 1, 0, 0})
	writeTestManifest(t, alphaCmd0, commandManifest{
		Index: 0, Cmd: "exec", Args: []string{"myapp", "init"}, PodStatus: "ok",
	})

	// alpha cmd-1 hits block 0 (count 3).
	alphaCmd1 := filepath.Join(covRoot, "alpha", "cmd-1")
	writeBlockProfile(t, alphaCmd1, pkgPath, srcFile, units, []uint32{3, 0, 0, 0})
	writeTestManifest(t, alphaCmd1, commandManifest{
		Index: 1, Cmd: "exec", Args: []string{"myapp", "run"}, PodStatus: "ok",
	})

	// beta cmd-0 hits block 2 (count 4).
	betaCmd0 := filepath.Join(covRoot, "beta", "cmd-0")
	writeBlockProfile(t, betaCmd0, pkgPath, srcFile, units, []uint32{0, 0, 4, 0})
	writeTestManifest(t, betaCmd0, commandManifest{
		Index: 0, Cmd: "exec", Args: []string{"myapp", "check"}, PodStatus: "ok",
	})

	scripts, graph, err := loadScriptsWithAttribution(filepath.Join(scriptsDir, "*.txtar"), nil, covRoot)
	if err != nil {
		t.Fatalf("loadScriptsWithAttribution: %v", err)
	}

	ts := setupServer(t, &ServerState{
		Tree:        newTestTree(),
		Scripts:     scripts,
		Attribution: graph,
	})
	defer ts.Close()

	// Shared line (line 3): hit by alpha#cmd-1 (count 3) and alpha#cmd-0 (count 2).
	var shared attributorsResponse
	q := ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile) + "&line=3"
	resp := getJSON(t, q, &shared)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("shared line status = %d, want 200", resp.StatusCode)
	}
	if shared.SoleOwner {
		t.Errorf("shared line sole_owner = true, want false")
	}
	if len(shared.Attributors) != 2 {
		t.Fatalf("shared line attributors = %+v, want 2", shared.Attributors)
	}
	if shared.Attributors[0].Kind != attribution.AttributorScriptCommand ||
		shared.Attributors[0].ID != "alpha#cmd-1" ||
		shared.Attributors[0].Parent != "alpha" ||
		shared.Attributors[0].Count != 3 {
		t.Errorf("shared[0] = %+v, want alpha#cmd-1 count 3", shared.Attributors[0])
	}
	if shared.Attributors[1].Kind != attribution.AttributorScriptCommand ||
		shared.Attributors[1].ID != "alpha#cmd-0" ||
		shared.Attributors[1].Parent != "alpha" ||
		shared.Attributors[1].Count != 2 {
		t.Errorf("shared[1] = %+v, want alpha#cmd-0 count 2", shared.Attributors[1])
	}

	// Sole-owner line (line 12): hit only by alpha#cmd-0 (count 1).
	var soleAlpha attributorsResponse
	q = ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile) + "&line=12"
	getJSON(t, q, &soleAlpha)
	if !soleAlpha.SoleOwner {
		t.Errorf("line 12 sole_owner = false, want true")
	}
	if len(soleAlpha.Attributors) != 1 ||
		soleAlpha.Attributors[0].Kind != attribution.AttributorScriptCommand ||
		soleAlpha.Attributors[0].ID != "alpha#cmd-0" ||
		soleAlpha.Attributors[0].Parent != "alpha" ||
		soleAlpha.Attributors[0].Count != 1 {
		t.Errorf("line 12 attributors = %+v, want single alpha#cmd-0 count 1", soleAlpha.Attributors)
	}

	// Sole-owner line (line 22): hit only by beta#cmd-0 (count 4).
	var soleBeta attributorsResponse
	q = ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile) + "&line=22"
	getJSON(t, q, &soleBeta)
	if !soleBeta.SoleOwner {
		t.Errorf("line 22 sole_owner = false, want true")
	}
	if len(soleBeta.Attributors) != 1 ||
		soleBeta.Attributors[0].ID != "beta#cmd-0" ||
		soleBeta.Attributors[0].Parent != "beta" ||
		soleBeta.Attributors[0].Count != 4 {
		t.Errorf("line 22 attributors = %+v, want single beta#cmd-0 count 4", soleBeta.Attributors)
	}

	// Uncovered block (line 32): no attributors, sole_owner = false.
	var uncov attributorsResponse
	q = ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile) + "&line=32"
	getJSON(t, q, &uncov)
	if uncov.SoleOwner {
		t.Errorf("uncovered line sole_owner = true, want false")
	}
	if len(uncov.Attributors) != 0 {
		t.Errorf("uncovered line attributors = %+v, want empty", uncov.Attributors)
	}

	// Parameter validation: missing file or invalid line -> 400.
	for _, bad := range []string{
		ts.URL + "/api/attributors?line=3",
		ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile),
		ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile) + "&line=0",
		ts.URL + "/api/attributors?file=" + url.QueryEscape(srcFile) + "&line=abc",
	} {
		r, err := http.Get(bad)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s: status = %d, want 400", bad, r.StatusCode)
		}
	}
}

func TestIntegrationPackagesFilterEdgeCases(t *testing.T) {
	tree := newTestTree()
	tree.Packages["example.com/zero"] = &covtree.PackageNode{
		ImportPath:   "example.com/zero",
		Name:         "zero",
		TotalLines:   20,
		CoveredLines: 0,
		CoverageRate: 0.0,
	}
	ts := setupServer(t, &ServerState{Tree: tree})
	defer ts.Close()

	// max_coverage=0 should return only the 0%-covered package.
	var zeroPkgs []map[string]any
	resp := getJSON(t, ts.URL+"/api/packages?max_coverage=0", &zeroPkgs)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("max_coverage=0 status = %d, want 200", resp.StatusCode)
	}
	if len(zeroPkgs) != 1 || zeroPkgs[0]["ImportPath"] != "example.com/zero" {
		t.Errorf("max_coverage=0 returned %+v, want only example.com/zero", zeroPkgs)
	}

	// Non-matching pattern must return JSON [] (not null).
	r, err := http.Get(ts.URL + "/api/packages?pattern=does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if strings.TrimSpace(string(body)) != "[]" {
		t.Errorf("0-match /api/packages body = %q, want []", strings.TrimSpace(string(body)))
	}

	// Invalid float query params must return HTTP 400.
	for _, q := range []string{
		"/api/packages?min_coverage=abc",
		"/api/packages?max_coverage=xyz",
		"/api/packages?min_coverage=NaN",
		"/api/packages?max_coverage=Inf",
	} {
		r, err := http.Get(ts.URL + q)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest {
			t.Errorf("GET %s: status = %d, want 400", q, r.StatusCode)
		}
	}
}

func TestIntegrationAPISourceSecurityAndMatching(t *testing.T) {
	outer := t.TempDir()
	srcDir := filepath.Join(outer, "repo")
	if err := os.MkdirAll(filepath.Join(srcDir, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(srcDir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Write go.mod, source files, secret outside repo, .git/config, and symlink escape.
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module example.com/mod // inline comment\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "pkg", "foo.go"), []byte("package pkg\nfunc Foo() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "..foo.go"), []byte("package root\nfunc DotDot() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, ".git", "config"), []byte("[core]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, ".env"), []byte("SECRET=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	secretPath := filepath.Join(outer, "secret.txt")
	if err := os.WriteFile(secretPath, []byte("top-secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretPath, filepath.Join(srcDir, "pkg", "link.go")); err != nil {
		t.Fatal(err)
	}

	tree := covtree.NewCoverageTree()
	tree.Packages["example.com/mod/pkg"] = &covtree.PackageNode{
		ImportPath: "example.com/mod/pkg",
		Name:       "pkg",
		Functions: []*covtree.FunctionNode{
			{
				Name: "Foo",
				File: "example.com/mod/pkg/foo.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 2, StartCol: 1, EndLine: 2, EndCol: 13, Count: 5, Covered: true},
				},
			},
			{
				Name: "DotDot",
				File: "example.com/mod/..foo.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 2, StartCol: 1, EndLine: 2, EndCol: 16, Count: 1, Covered: true},
				},
			},
			{
				// Even if a symlinked filename somehow appeared in coverage, symlink escape must still be 403.
				Name: "Link",
				File: "example.com/mod/pkg/link.go",
			},
		},
	}

	baseline := covtree.NewCoverageTree()
	baseline.Packages["example.com/mod/pkg"] = &covtree.PackageNode{
		ImportPath: "example.com/mod/pkg",
		Name:       "pkg",
		Functions: []*covtree.FunctionNode{
			{
				Name: "Foo",
				File: "example.com/mod/pkg/foo.go",
				Units: []covtree.CoverableUnitNode{
					{StartLine: 2, StartCol: 1, EndLine: 2, EndCol: 13, Count: 1, Covered: true},
				},
			},
		},
	}

	ws := &WebServer{
		Title:      "Source Security Test",
		SrcDir:     srcDir,
		ModulePath: detectModulePath(srcDir),
	}
	ws.state.Store(&ServerState{
		Tree:     tree,
		Baseline: baseline,
		Diff:     tree.Diff(baseline),
	})
	mux := http.NewServeMux()
	ws.SetupRoutes(mux)
	ts := httptest.NewServer(mux)
	defer ts.Close()

	// 1. Relative file query matches full module-prefixed coverage blocks via matchBlockFile.
	for _, queryFile := range []string{"example.com/mod/pkg/foo.go", "pkg/foo.go", "./pkg/foo.go"} {
		var res struct {
			File   string `json:"file"`
			Source string `json:"source"`
			Blocks []struct {
				Count uint32 `json:"count"`
			} `json:"blocks"`
		}
		resp := getJSON(t, ts.URL+"/api/source?file="+url.QueryEscape(queryFile), &res)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("/api/source?file=%s status = %d, want 200", queryFile, resp.StatusCode)
		}
		if len(res.Blocks) != 1 || res.Blocks[0].Count != 5 {
			t.Errorf("/api/source?file=%s blocks = %+v, want 1 block with count 5", queryFile, res.Blocks)
		}
	}

	// 2. Leading ".." in filename ("..foo.go") must not be falsely rejected.
	var dotdot struct {
		Source string `json:"source"`
		Blocks []any  `json:"blocks"`
	}
	resp := getJSON(t, ts.URL+"/api/source?file="+url.QueryEscape("example.com/mod/..foo.go"), &dotdot)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("..foo.go status = %d, want 200", resp.StatusCode)
	}
	if !strings.Contains(dotdot.Source, "DotDot") {
		t.Errorf("..foo.go source = %q", dotdot.Source)
	}

	// 3. Path traversal, symlink escape, and non-coverage files must be rejected with 403.
	forbidden := []string{
		"../secret.txt",
		"example.com/mod/../../etc/passwd",
		"pkg/link.go",
		"example.com/mod/pkg/link.go",
		".git/config",
		".env",
		"go.mod",
	}
	for _, endpoint := range []string{"/api/source?file=", "/api/diff/source?file="} {
		for _, f := range forbidden {
			r, err := http.Get(ts.URL + endpoint + url.QueryEscape(f))
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			if r.StatusCode != http.StatusForbidden {
				t.Errorf("GET %s%s: status = %d, want 403", endpoint, f, r.StatusCode)
			}
		}
	}

	// 4. /api/diff/source with relative path returns both baseline and current blocks (non-nil).
	var diffRes struct {
		BaselineBlocks []struct{ Count uint32 `json:"count"` } `json:"baseline_blocks"`
		CurrentBlocks  []struct{ Count uint32 `json:"count"` } `json:"current_blocks"`
	}
	resp = getJSON(t, ts.URL+"/api/diff/source?file="+url.QueryEscape("./pkg/foo.go"), &diffRes)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/diff/source status = %d, want 200", resp.StatusCode)
	}
	if len(diffRes.BaselineBlocks) != 1 || diffRes.BaselineBlocks[0].Count != 1 {
		t.Errorf("baseline_blocks = %+v, want 1 block count 1", diffRes.BaselineBlocks)
	}
	if len(diffRes.CurrentBlocks) != 1 || diffRes.CurrentBlocks[0].Count != 5 {
		t.Errorf("current_blocks = %+v, want 1 block count 5", diffRes.CurrentBlocks)
	}
}

func TestIntegrationJSONArraysNeverNull(t *testing.T) {
	emptyTree := covtree.NewCoverageTree()
	emptyBase := covtree.NewCoverageTree()
	ts := setupServer(t, &ServerState{
		Tree:     emptyTree,
		Baseline: emptyBase,
		Diff:     emptyTree.Diff(emptyBase),
		Scripts:  map[string]*ScriptInfo{},
	})
	defer ts.Close()

	checkNotNull := func(path, substr string) {
		t.Helper()
		r, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if !strings.Contains(string(body), substr) {
			t.Errorf("GET %s body = %s, want to contain %q", path, strings.TrimSpace(string(body)), substr)
		}
	}

	checkNotNull("/api/packages", "[]")
	checkNotNull("/api/diff?detail=full", `"packages":[]`)
	checkNotNull("/api/scripts", "[]")
}

func TestWatcherReloadPreservesAttribution(t *testing.T) {
	covDir := t.TempDir()
	writeSyntheticPkgProfile(t, covDir, "example.com/watched")

	initialTree := covtree.NewCoverageTree()
	if err := initialTree.LoadFromNestedRepository(covDir); err != nil {
		t.Fatal(err)
	}
	baseline := covtree.NewCoverageTree()
	graph := attribution.NewGraph()
	graph.AddEdge(attribution.Edge{
		Block: attribution.BlockKey{
			ImportPath: "example.com/watched",
			File:       "example.com/watched/run.go",
			StartLine:  1,
			StartCol:   1,
			EndLine:    5,
			EndCol:     2,
		},
		Attributor: attribution.Attributor{
			Kind:   attribution.AttributorScriptCommand,
			ID:     "demo#cmd-0",
			Parent: "demo",
		},
		Count: 2,
	})
	scripts := newTestScripts()

	server := &WebServer{Title: "Watcher Test"}
	server.state.Store(&ServerState{
		Tree:        initialTree,
		Baseline:    baseline,
		Scripts:     scripts,
		Diff:        initialTree.Diff(baseline),
		Attribution: graph,
	})

	ws, err := NewWatchedWebServer(server, covDir)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	ws.reloadCoverageData()

	got := server.State()
	if got.Attribution != graph {
		t.Fatal("reloadCoverageData dropped Attribution graph")
	}
	if got.Baseline != baseline {
		t.Error("reloadCoverageData dropped Baseline")
	}
	if got.Scripts == nil {
		t.Error("reloadCoverageData dropped Scripts")
	}
	if got.Diff == nil {
		t.Error("reloadCoverageData did not recompute Diff")
	}
	entries := collectLineAttributors(got.Attribution, "run.go", 3)
	if len(entries) != 1 || entries[0].ID != "demo#cmd-0" {
		t.Errorf("collectLineAttributors after reload = %+v, want demo#cmd-0", entries)
	}
}

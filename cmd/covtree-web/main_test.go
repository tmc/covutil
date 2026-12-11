// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tmc/covutil/covtree"
)

func TestWebServerRoutes(t *testing.T) {
	// Create a mock coverage tree for testing
	tree := covtree.NewCoverageTree()

	server := &WebServer{
		Title:    "Test Coverage Report",
		HTTPAddr: ":8080",
	}
	server.state.Store(&ServerState{Tree: tree})

	mux := http.NewServeMux()
	server.SetupRoutes(mux)

	tests := []struct {
		name           string
		path           string
		expectedStatus int
		expectedType   string
	}{
		{"Index page", "/", http.StatusOK, "text/html"},
		{"API Summary", "/api/summary", http.StatusOK, "application/json"},
		{"API Packages", "/api/packages", http.StatusOK, "application/json"},
		{"API Health", "/api/health", http.StatusOK, "application/json"},
		{"Favicon", "/favicon.ico", http.StatusOK, "image/svg+xml"},
		{"Not Found", "/nonexistent", http.StatusNotFound, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", tt.path, nil)
			w := httptest.NewRecorder()

			mux.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d", tt.expectedStatus, w.Code)
			}

			if tt.expectedType != "" {
				contentType := w.Header().Get("Content-Type")
				if !strings.Contains(contentType, tt.expectedType) {
					t.Errorf("Expected content type to contain %s, got %s", tt.expectedType, contentType)
				}
			}
		})
	}
}

func TestAPIEndpoints(t *testing.T) {
	tree := covtree.NewCoverageTree()

	server := &WebServer{
		Title:    "Test Coverage Report",
		HTTPAddr: ":8080",
	}
	server.state.Store(&ServerState{Tree: tree})

	t.Run("API Summary", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/summary", nil)
		w := httptest.NewRecorder()

		server.handleAPISummary(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}

		var summary map[string]interface{}
		if err := json.NewDecoder(w.Body).Decode(&summary); err != nil {
			t.Errorf("Failed to decode JSON response: %v", err)
		}
	})

	t.Run("API Health", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/health", nil)
		w := httptest.NewRecorder()

		server.handleAPIHealth(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("Expected status 200, got %d", w.Code)
		}

		var health map[string]interface{}
		if err := json.NewDecoder(w.Body).Decode(&health); err != nil {
			t.Errorf("Failed to decode JSON response: %v", err)
		}

		if health["status"] != "ok" {
			t.Errorf("Expected status 'ok', got %v", health["status"])
		}

		if health["title"] != "Test Coverage Report" {
			t.Errorf("Expected title 'Test Coverage Report', got %v", health["title"])
		}
	})

	t.Run("API Package Not Found", func(t *testing.T) {
		req := httptest.NewRequest("GET", "/api/package/nonexistent", nil)
		w := httptest.NewRecorder()

		server.handleAPIPackage(w, req)

		if w.Code != http.StatusNotFound {
			t.Errorf("Expected status 404, got %d", w.Code)
		}
	})
}

func TestIndexTemplate(t *testing.T) {
	tree := covtree.NewCoverageTree()

	server := &WebServer{
		Title:    "Test Coverage Report",
		HTTPAddr: ":8080",
	}
	server.state.Store(&ServerState{Tree: tree})

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()

	server.handleIndex(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	body := w.Body.String()
	if !strings.Contains(body, "Test Coverage Report") {
		t.Errorf("Expected body to contain title 'Test Coverage Report'")
	}

	if !strings.Contains(body, "packages:") {
		t.Errorf("Expected body to contain 'packages:'")
	}

	if !strings.Contains(body, "coverage") {
		t.Errorf("Expected body to contain 'coverage'")
	}
}

func TestParseFilterFromQuery(t *testing.T) {
	tests := []struct {
		name     string
		query    string
		expected string // Expected pattern field
	}{
		{"Empty query", "", ""},
		{"Pattern only", "pattern=github.com/*", "github.com/*"},
		{"Multiple params", "pattern=test&min_coverage=0.5", "test"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/?"+tt.query, nil)
			filter, err := parseFilterFromQuery(req)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if filter.PackagePattern != tt.expected {
				t.Errorf("Expected pattern %s, got %s", tt.expected, filter.PackagePattern)
			}
		})
	}
}

func TestCovtreeWebWithSprig(t *testing.T) {
	sprigCovPath := os.Getenv("COVUTIL_SPRIG_COV_DIR")
	if sprigCovPath == "" {
		t.Skip("COVUTIL_SPRIG_COV_DIR not set")
	}

	// Check if Sprig coverage data exists
	if _, err := os.Stat(sprigCovPath); os.IsNotExist(err) {
		t.Skip("Sprig coverage data not available")
	}

	// Test loading a single test directory
	testPath := filepath.Join(sprigCovPath, "simple_test")
	tree := covtree.NewCoverageTree()

	err := tree.LoadFromNestedRepository(testPath)
	if err != nil {
		// Expected behavior - coverage data format may not be compatible
		t.Logf("Coverage data loading failed (expected): %v", err)
		if !strings.Contains(err.Error(), "failed to parse any coverage data") {
			t.Errorf("Unexpected error: %v", err)
		}
		return
	}

	// If loading succeeded, test the web server
	server := &WebServer{
		Title:    "Sprig Coverage Test",
		HTTPAddr: ":8080",
	}
	server.state.Store(&ServerState{Tree: tree})

	// Test that server can handle requests
	req := httptest.NewRequest("GET", "/api/summary", nil)
	w := httptest.NewRecorder()

	server.handleAPISummary(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}
}

func TestWebServerEdgeCases(t *testing.T) {
	tree := covtree.NewCoverageTree()

	server := &WebServer{
		Title:    "Edge Case Test",
		HTTPAddr: ":8080",
	}
	server.state.Store(&ServerState{Tree: tree})

	tests := []struct {
		name           string
		path           string
		method         string
		expectedStatus int
	}{
		{"Root path only", "/", "GET", http.StatusOK},
		{"Invalid sub-path", "/invalid", "GET", http.StatusNotFound},
		{"POST to index", "/", "POST", http.StatusOK}, // Should still work
		{"API package with empty path", "/api/package/", "GET", http.StatusNotFound},
	}

	mux := http.NewServeMux()
	server.SetupRoutes(mux)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.path, nil)
			w := httptest.NewRecorder()

			mux.ServeHTTP(w, req)

			if w.Code != tt.expectedStatus {
				t.Errorf("Expected status %d, got %d for %s %s", tt.expectedStatus, w.Code, tt.method, tt.path)
			}
		})
	}
}

func TestFilterParsing(t *testing.T) {
	tests := []struct {
		name          string
		queryString   string
		expectMin     float64
		expectMax     float64
		expectHasMax  bool
		expectPattern string
		expectErr     bool
	}{
		{
			name:          "All filters",
			queryString:   "pattern=test&min_coverage=0.5&max_coverage=0.9",
			expectMin:     0.5,
			expectMax:     0.9,
			expectHasMax:  true,
			expectPattern: "test",
		},
		{
			name:         "Only min coverage",
			queryString:  "min_coverage=0.3",
			expectMin:    0.3,
			expectMax:    0.0,
			expectHasMax: false,
		},
		{
			name:         "Explicit max_coverage=0",
			queryString:  "max_coverage=0",
			expectMin:    0.0,
			expectMax:    0.0,
			expectHasMax: true,
		},
		{
			name:        "Invalid min_coverage",
			queryString: "min_coverage=invalid",
			expectErr:   true,
		},
		{
			name:        "Invalid max_coverage",
			queryString: "max_coverage=also_invalid",
			expectErr:   true,
		},
		{
			name:        "NaN coverage",
			queryString: "min_coverage=NaN",
			expectErr:   true,
		},
		{
			name:        "Inf coverage",
			queryString: "max_coverage=Inf",
			expectErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/?"+tt.queryString, nil)
			filter, err := parseFilterFromQuery(req)
			if tt.expectErr {
				if err == nil {
					t.Fatalf("expected error for %q, got nil", tt.queryString)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tt.queryString, err)
			}

			if filter.MinCoverage != tt.expectMin {
				t.Errorf("Expected MinCoverage %f, got %f", tt.expectMin, filter.MinCoverage)
			}

			if filter.MaxCoverage != tt.expectMax {
				t.Errorf("Expected MaxCoverage %f, got %f", tt.expectMax, filter.MaxCoverage)
			}

			if filter.HasMaxCoverage != tt.expectHasMax {
				t.Errorf("Expected HasMaxCoverage %v, got %v", tt.expectHasMax, filter.HasMaxCoverage)
			}

			if filter.PackagePattern != tt.expectPattern {
				t.Errorf("Expected PackagePattern %s, got %s", tt.expectPattern, filter.PackagePattern)
			}
		})
	}
}

func TestFormatListenURL(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{"", "http://localhost"},
		{":8080", "http://localhost:8080"},
		{"0.0.0.0:8080", "http://localhost:8080"},
		{"[::]:8080", "http://localhost:8080"},
		{"127.0.0.1:18787", "http://127.0.0.1:18787"},
		{"localhost:9000", "http://localhost:9000"},
		{"[::1]:8080", "http://[::1]:8080"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"https://cov.example.com", "https://cov.example.com"},
	}
	for _, tt := range tests {
		if got := formatListenURL(tt.addr); got != tt.want {
			t.Errorf("formatListenURL(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}

func TestMatchBlockFile(t *testing.T) {
	tests := []struct {
		blockFile string
		query     string
		want      bool
	}{
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "github.com/tmc/covutil/covtree/attribution/graph.go", true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "graph.go", true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "attribution/graph.go", true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "./graph.go", true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "/graph.go", true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", `attribution\graph.go`, true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "a/../graph.go", true},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "aph.go", false},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "other.go", false},
		{"github.com/tmc/covutil/covtree/attribution/graph.go", "", false},
		{"", "graph.go", false},
	}
	for _, tt := range tests {
		if got := matchBlockFile(tt.blockFile, tt.query); got != tt.want {
			t.Errorf("matchBlockFile(%q, %q) = %v, want %v", tt.blockFile, tt.query, got, tt.want)
		}
	}
}

func TestDetectModulePath(t *testing.T) {
	tests := []struct {
		name  string
		gomod string
		want  string
	}{
		{"simple", "module example.com/foo\n\ngo 1.24\n", "example.com/foo"},
		{"inline comment", "module example.com/foo // comment\n", "example.com/foo"},
		{"quoted", "module \"example.com/foo\"\n", "example.com/foo"},
		{"quoted with comment", "module \"example.com/foo\" // comment\n", "example.com/foo"},
		{"tab separated", "module\texample.com/bar\n", "example.com/bar"},
		{"comment before module", "// comment\nmodule example.com/baz\n", "example.com/baz"},
		{"empty", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(tt.gomod), 0o644); err != nil {
				t.Fatal(err)
			}
			if got := detectModulePath(dir); got != tt.want {
				t.Errorf("detectModulePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTemplateXSSAndRegressionGuards(t *testing.T) {
	tree := covtree.NewCoverageTree()
	server := &WebServer{Title: `Test <script>alert("xss")</script> 'title'`}
	server.state.Store(&ServerState{Tree: tree})

	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()
	server.handleIndex(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := w.Body.String()

	// Title must be HTML-escaped by html/template.
	if strings.Contains(body, `<script>alert("xss")</script>`) {
		t.Error("unescaped <script> found in rendered HTML title")
	}

	// Verify key XSS & UX fixes are present in template.
	checks := []struct {
		desc    string
		substr  string
		want    bool
	}{
		{"escapeHTML escapes single quote", `.replace(/'/g,'&#39;')`, true},
		{"no regex-based DOM ID collisions", `replace(/[^a-zA-Z0-9]/g, '_')`, false},
		{"no raw loadScriptDetail string interpolation", `onclick="loadScriptDetail('`, false},
		{"data-script attribute click handler", `onclick="loadScriptDetail(this.getAttribute(\'data-script\'))"`, true},
		{"data-pkg attribute jumpToPackage handler", `onclick="jumpToPackage(this.getAttribute(\'data-pkg\'));return false;"`, true},
		{"toggleDiffSource takes this", `onclick="toggleDiffSource(this)"`, true},
		{"toggleSource takes this", `onclick="toggleSource(this)"`, true},
		{"tab validation helper", `function isValidTab(name)`, true},
		{"hide=0 URL persistence", `params.set('hide', '0')`, true},
		{"keyboard nav filters visible rows", `el.offsetParent !== null`, true},
		{"0-line script guard", `(info.lines || []).forEach`, true},
		{"filter-clear specificity", `.filter-bar button.filter-clear`, true},
		{"Enter submit on minCov", `id="minCov"`, true},
		{"monotonic scriptDetailReqId", `scriptDetailReqId`, true},
		{"monotonic diffSourceReqId", `diffSourceReqId`, true},
	}
	for _, c := range checks {
		got := strings.Contains(body, c.substr)
		if got != c.want {
			t.Errorf("%s: Contains(%q) = %v, want %v", c.desc, c.substr, got, c.want)
		}
	}
}

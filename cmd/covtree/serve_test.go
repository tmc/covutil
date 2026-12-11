// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tmc/covutil/covtree"
)

func TestFormatListenURL(t *testing.T) {
	tests := []struct {
		addr string
		want string
	}{
		{"", "http://localhost"},
		{":8080", "http://localhost:8080"},
		{"0.0.0.0:8080", "http://localhost:8080"},
		{"[::]:8080", "http://localhost:8080"},
		{"127.0.0.1:9000", "http://127.0.0.1:9000"},
		{"[::1]:9000", "http://[::1]:9000"},
		{"http://localhost:8080", "http://localhost:8080"},
		{"https://example.com:8443", "https://example.com:8443"},
	}

	for _, tt := range tests {
		if got := formatListenURL(tt.addr); got != tt.want {
			t.Errorf("formatListenURL(%q) = %q, want %q", tt.addr, got, tt.want)
		}
	}
}

func TestServeMux(t *testing.T) {
	tree := covtree.NewCoverageTree()
	tree.Packages["github.com/example/covered"] = &covtree.PackageNode{
		ImportPath:   "github.com/example/covered",
		Name:         "covered",
		TotalLines:   10,
		CoveredLines: 8,
		CoverageRate: 0.8,
	}
	tree.Packages["github.com/example/zero"] = &covtree.PackageNode{
		ImportPath:   "github.com/example/zero",
		Name:         "zero",
		TotalLines:   10,
		CoveredLines: 0,
		CoverageRate: 0.0,
	}

	mux := newServeMux(tree)

	t.Run("index returns 200 HTML with escaping and 1-click toggle", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET / status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{
			"function escapeHTML(",
			"escapeHTML(pkg.ImportPath)",
			"escapeHTML(fn.Name)",
			"getComputedStyle(content).display === 'none'",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("index HTML missing %q", want)
			}
		}
	})

	t.Run("unknown path returns 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/nonexistent", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET /nonexistent status = %d, want 404", rec.Code)
		}
	})

	t.Run("/api/packages returns empty JSON array on no match", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/packages?pattern=nomatch", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
			t.Fatalf("body = %q, want %q", got, "[]")
		}
	})

	t.Run("/api/packages max_coverage=0 filters to 0% packages", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/packages?max_coverage=0", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var pkgs []*covtree.PackageNode
		if err := json.Unmarshal(rec.Body.Bytes(), &pkgs); err != nil {
			t.Fatalf("unmarshal packages: %v", err)
		}
		if len(pkgs) != 1 || pkgs[0].ImportPath != "github.com/example/zero" {
			t.Fatalf("got %d packages (%+v), want only github.com/example/zero", len(pkgs), pkgs)
		}
	})

	t.Run("/api/package/ returns 404 for unknown package", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/package/does/not/exist", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})
}

// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadModulePath(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name    string
		content string
		want    string
		wantErr bool
	}{
		{
			name:    "standard module",
			content: "module github.com/foo/bar\n\ngo 1.21\n",
			want:    "github.com/foo/bar",
		},
		{
			name:    "module with extra whitespace",
			content: "module   github.com/x/y  \n",
			want:    "github.com/x/y",
		},
		{
			name:    "module with inline comment",
			content: "module github.com/x/y // main module\n",
			want:    "github.com/x/y",
		},
		{
			name:    "quoted module path",
			content: "module \"github.com/x/y\" // quoted\n",
			want:    "github.com/x/y",
		},
		{
			name:    "no module directive",
			content: "go 1.21\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := filepath.Join(dir, tt.name)
			os.MkdirAll(d, 0o755)
			os.WriteFile(filepath.Join(d, "go.mod"), []byte(tt.content), 0o644)

			got, err := readModulePath(d)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("readModulePath() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadModulePathMissing(t *testing.T) {
	_, err := readModulePath(t.TempDir())
	if err == nil {
		t.Fatal("expected error for missing go.mod")
	}
}

func TestResolveSourceFile(t *testing.T) {
	srcDir := t.TempDir()
	// Create a file to resolve to.
	os.MkdirAll(filepath.Join(srcDir, "pkg"), 0o755)
	os.WriteFile(filepath.Join(srcDir, "pkg", "file.go"), []byte("package pkg\n"), 0o644)

	tests := []struct {
		name       string
		file       string
		modulePath string
		wantErr    bool
	}{
		{
			name:       "strips module prefix",
			file:       "github.com/foo/bar/pkg/file.go",
			modulePath: "github.com/foo/bar",
		},
		{
			name:       "relative path",
			file:       "pkg/file.go",
			modulePath: "github.com/foo/bar",
		},
		{
			name:       "path traversal with ..",
			file:       "github.com/foo/bar/../../../etc/passwd",
			modulePath: "github.com/foo/bar",
			wantErr:    true,
		},
		{
			name:       "absolute path injection",
			file:       "/etc/passwd",
			modulePath: "github.com/foo/bar",
			wantErr:    true,
		},
		{
			name:       "dotdot in relative",
			file:       "../../../etc/passwd",
			modulePath: "github.com/foo/bar",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := resolveSourceFile(tt.file, tt.modulePath, srcDir)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got path %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			// Verify the resolved path is under srcDir.
			absSrc, _ := filepath.Abs(srcDir)
			rel, err := filepath.Rel(absSrc, got)
			if err != nil || filepath.IsAbs(rel) || rel[:2] == ".." {
				t.Errorf("resolved path %q is outside srcDir %q", got, absSrc)
			}
		})
	}
}

func TestResolveSourceFileTraversalGuard(t *testing.T) {
	srcDir := t.TempDir()
	traversals := []string{
		"../../etc/passwd",
		"../secret",
		"foo/../../bar/../../../etc/shadow",
	}
	for _, path := range traversals {
		_, err := resolveSourceFile(path, "github.com/test", srcDir)
		if err == nil {
			t.Errorf("resolveSourceFile(%q) should fail for path traversal", path)
		}
	}
}

func TestResolveSourceFileDoubleDotFilenameAndSymlink(t *testing.T) {
	srcDir := t.TempDir()
	outsideDir := t.TempDir()

	// Filename containing ".." inside a segment should be allowed.
	doubleDotFile := filepath.Join(srcDir, "a..b.go")
	if err := os.WriteFile(doubleDotFile, []byte("package p\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveSourceFile("github.com/test/a..b.go", "github.com/test", srcDir); err != nil {
		t.Errorf("resolveSourceFile(a..b.go) unexpectedly failed: %v", err)
	}

	// Symlink pointing outside srcDir must be rejected.
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(srcDir, "escape.go")
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if _, err := resolveSourceFile("github.com/test/escape.go", "github.com/test", srcDir); err == nil {
		t.Errorf("resolveSourceFile should reject symlink escaping srcDir")
	}
}

func TestNormalizeCoverageFilePath(t *testing.T) {
	mod := "github.com/tmc/covutil"
	tests := []struct {
		file string
		want string
	}{
		{"./covtree/attribution/projection.go", "github.com/tmc/covutil/covtree/attribution/projection.go"},
		{"covtree/attribution/projection.go", "github.com/tmc/covutil/covtree/attribution/projection.go"},
		{"a/../covtree/attribution/projection.go", "github.com/tmc/covutil/covtree/attribution/projection.go"},
		{"github.com/tmc/covutil/covtree/attribution/projection.go", "github.com/tmc/covutil/covtree/attribution/projection.go"},
		{"other/github.com/tmc/covutil/foo.go", "github.com/tmc/covutil/other/github.com/tmc/covutil/foo.go"},
		{"/etc/passwd", "/etc/passwd"},
	}
	for _, tt := range tests {
		if got := normalizeCoverageFilePath(tt.file, mod); got != tt.want {
			t.Errorf("normalizeCoverageFilePath(%q, %q) = %q, want %q", tt.file, mod, got, tt.want)
		}
	}
}

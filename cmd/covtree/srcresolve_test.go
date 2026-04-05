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

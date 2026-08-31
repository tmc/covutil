package covtree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewResolver(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "example.com/mymod")

	r, err := NewResolver(dir)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}
	if r.ModulePath != "example.com/mymod" {
		t.Errorf("got module path %q, want %q", r.ModulePath, "example.com/mymod")
	}
}

func TestNewResolver_MissingGoMod(t *testing.T) {
	dir := t.TempDir()
	_, err := NewResolver(dir)
	if err == nil {
		t.Fatal("expected error for missing go.mod")
	}
	if !strings.Contains(err.Error(), "go.mod") {
		t.Errorf("error should mention go.mod, got: %v", err)
	}
}

func TestNewResolver_NoModuleDirective(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("go 1.21\n"), 0o644)

	_, err := NewResolver(dir)
	if err == nil {
		t.Fatal("expected error for missing module directive")
	}
	if !strings.Contains(err.Error(), "no module directive") {
		t.Errorf("error should mention missing module directive, got: %v", err)
	}
}

func TestResolve(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "example.com/mymod")

	r, err := NewResolver(dir)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}

	tests := []struct {
		name         string
		coveragePath string
		wantRel      string
		wantErr      string
	}{
		{"normal resolution", "example.com/mymod/pkg/foo.go", "pkg/foo.go", ""},
		{"nested package", "example.com/mymod/internal/bar/baz.go", "internal/bar/baz.go", ""},
		{"module root file", "example.com/mymod/main.go", "main.go", ""},
		{"path without module prefix", "other.com/pkg/foo.go", "other.com/pkg/foo.go", ""},
		{"path traversal with dotdot", "example.com/mymod/../../../etc/passwd", "", "path outside source directory"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := r.Resolve(tt.coveragePath)
			if tt.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tt.wantErr)
				}
				if !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("error %q does not contain %q", err.Error(), tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			wantAbs := filepath.Join(r.SrcDir, filepath.FromSlash(tt.wantRel))
			if got != wantAbs {
				t.Errorf("got %q, want %q", got, wantAbs)
			}
		})
	}
}

func TestResolve_PathTraversal(t *testing.T) {
	dir := t.TempDir()
	writeGoMod(t, dir, "example.com/mymod")

	r, err := NewResolver(dir)
	if err != nil {
		t.Fatalf("NewResolver: %v", err)
	}

	for _, path := range []string{
		"example.com/mymod/../../secret",
		"../../../etc/passwd",
	} {
		_, err := r.Resolve(path)
		if err == nil {
			t.Errorf("Resolve(%q): expected error, got nil", path)
		}
	}
}

func writeGoMod(t *testing.T, dir, modulePath string) {
	t.Helper()
	content := "module " + modulePath + "\n\ngo 1.21\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSource = `package coverage
import "internal/coverage/cfile"
func initHook(istest bool) { cfile.InitHook(istest) }
`

func TestInitializeTests(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		valid        bool
	}{
		{"supported", testSource, true},
		{"wrong parameter", strings.Replace(testSource, "istest bool", "istest int", 1), false},
		{"wrong import", strings.Replace(testSource, "internal/coverage/cfile", "example.org/cfile", 1), false},
		{"changed hook", strings.Replace(testSource, "cfile.InitHook(istest)", "panic(istest)", 1), false},
		{"additional work", strings.Replace(testSource, "cfile.InitHook(istest)", "cfile.InitHook(istest); println(istest)", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := initializeTests([]byte(tc.source))
			if !tc.valid {
				if err == nil {
					t.Fatal("accepted unknown initialization hook")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Replace(testSource, "cfile.InitHook(istest)", "cfile.InitHook(false)", 1)
			if string(got) != want {
				t.Fatalf("changed more than the initialization argument: %s", got)
			}
		})
	}
}

func TestGenerateProtectsToolchain(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "src", "runtime", "coverage")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "coverage.go")
	if err := os.WriteFile(source, []byte(testSource), 0644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{dir, filepath.Join(root, "new"), filepath.Join(alias, "new")} {
		if _, err := generate(root, out); err == nil || !strings.Contains(err.Error(), "outside GOROOT") {
			t.Fatalf("output %s: %v", out, err)
		}
	}
	got, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != testSource {
		t.Fatal("toolchain source changed")
	}
	if _, err := os.Stat(filepath.Join(root, "new")); !os.IsNotExist(err) {
		t.Fatalf("created output in toolchain: %v", err)
	}
	out := t.TempDir()
	if err := os.Symlink(source, filepath.Join(out, "coverage.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := generate(root, out); err == nil {
		t.Fatal("accepted symlink output file")
	}
}

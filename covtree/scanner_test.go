package covtree

import (
	"os"
	"path/filepath"
	"testing"
)

func TestContainsCoverageFilesMetaOnly(t *testing.T) {
	dir := t.TempDir()

	// Empty directory — no coverage files.
	if containsCoverageFiles(dir) {
		t.Error("empty dir should not contain coverage files")
	}

	// Directory with only a meta file (synthetic pod).
	metaPath := filepath.Join(dir, "covmeta.abc123")
	if err := os.WriteFile(metaPath, []byte("meta"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !containsCoverageFiles(dir) {
		t.Error("dir with covmeta should contain coverage files")
	}
}

func TestScanForCoverageDirectoriesMetaOnly(t *testing.T) {
	root := t.TempDir()

	// Create a nested directory with only a meta file.
	podDir := filepath.Join(root, "pod1")
	if err := os.MkdirAll(podDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(podDir, "covmeta.abc123"), []byte("meta"), 0o644); err != nil {
		t.Fatal(err)
	}

	dirs, err := ScanForCoverageDirectories(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 1 {
		t.Fatalf("got %d dirs, want 1", len(dirs))
	}
	if dirs[0] != podDir {
		t.Errorf("got %q, want %q", dirs[0], podDir)
	}
}

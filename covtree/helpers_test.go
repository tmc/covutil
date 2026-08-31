package covtree

import "testing"

func TestOpenFileMissing(t *testing.T) {
	file, err := openFile("testdata/no-such-counter-file")
	if err == nil {
		file.Close()
		t.Fatal("openFile succeeded for missing file")
	}
}

func TestReadFileMissing(t *testing.T) {
	data, err := readFile("testdata/no-such-meta-file")
	if err == nil {
		t.Fatalf("readFile succeeded with %d bytes", len(data))
	}
	if data != nil {
		t.Fatalf("readFile returned data %q, want nil", data)
	}
}

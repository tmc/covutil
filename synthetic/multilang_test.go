package synthetic

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/tools/txtar"
	"rsc.io/script"
)

func TestMultilangFixtureSyntheticCoverage(t *testing.T) {
	fixtureDir := filepath.Join("..", "internal", "testdata", "multilang")
	tracker := NewScriptTracker(
		WithTestName("multilang-fixture"),
		WithLabels(map[string]string{"fixture": "internal/testdata/multilang"}),
	)

	type artifact struct {
		language string
		path     string
		typ      string
		content  string
	}
	workflowPath := filepath.Join(fixtureDir, "script", "workflow.txtar")
	workflow, err := txtar.ParseFile(workflowPath)
	if err != nil {
		t.Fatalf("parsing workflow txtar: %v", err)
	}

	artifacts := []artifact{
		{language: "go", path: "go/hello/main.go", typ: "go"},
		{language: "scripttest", path: "script/workflow.txtar", typ: "scripttest"},
		{language: "javascript", path: "javascript/app.js", typ: "javascript"},
		{language: "typescript", path: "typescript/app.ts", typ: "typescript"},
		{language: "python", path: "python/app.py", typ: "python"},
		{language: "bash", path: "bash/app.sh", typ: "bash"},
		{language: "embedded-python", path: "script/workflow.txtar:embedded/generate.py", typ: "python", content: embeddedTxtarFile(workflow, "embedded/generate.py")},
		{language: "embedded-bash", path: "script/workflow.txtar:embedded/setup.sh", typ: "bash", content: embeddedTxtarFile(workflow, "embedded/setup.sh")},
	}
	wantRanges := make(map[string]bool)

	for _, a := range artifacts {
		content := a.content
		if content == "" {
			data, err := os.ReadFile(filepath.Join(fixtureDir, filepath.FromSlash(a.path)))
			if err != nil {
				t.Fatalf("reading %s fixture: %v", a.language, err)
			}
			content = string(data)
		}
		if err := tracker.ParseAndTrack(content, a.path, a.typ, "multilang-fixture"); err != nil {
			t.Fatalf("parsing %s fixture: %v", a.language, err)
		}

		parser, ok := tracker.registry.Get(a.typ)
		if !ok {
			t.Fatalf("parser %s is not registered", a.typ)
		}
		commands := parser.ParseScript(content)
		if len(commands) == 0 {
			t.Fatalf("%s fixture produced no coverable units", a.language)
		}
		for line := range commands {
			tracker.TrackExecution(a.path, "multilang-fixture", line)
		}
		if a.typ != "scripttest" {
			wantRanges[a.path] = true
		}
	}

	pod, err := tracker.GeneratePod()
	if err != nil {
		t.Fatalf("GeneratePod failed: %v", err)
	}
	if pod.Profile == nil {
		t.Fatal("generated pod has nil profile")
	}

	found := make(map[string]bool)
	foundRanges := make(map[string]bool)
	for _, pkg := range pod.Profile.Meta.Packages {
		for _, a := range artifacts {
			if strings.Contains(pkg.Path, a.path) && len(pkg.Functions) > 0 {
				found[a.language] = true
			}
		}
		for _, fn := range pkg.Functions {
			if !wantRanges[fn.SrcFile] {
				continue
			}
			for _, unit := range fn.Units {
				if unit.StartLine == 0 {
					t.Fatalf("%s has zero start line in %+v", fn.SrcFile, unit)
				}
				if unit.EndLine < unit.StartLine {
					t.Fatalf("%s has inverted line range in %+v", fn.SrcFile, unit)
				}
				if unit.StartCol == 0 {
					t.Fatalf("%s has zero start column in %+v", fn.SrcFile, unit)
				}
				if unit.EndLine == unit.StartLine && unit.EndCol <= unit.StartCol {
					t.Fatalf("%s has empty column range in %+v", fn.SrcFile, unit)
				}
				foundRanges[fn.SrcFile] = true
			}
		}
	}
	for _, a := range artifacts {
		if !found[a.language] {
			t.Fatalf("generated synthetic coverage missing %s surface %s", a.language, a.path)
		}
		if wantRanges[a.path] && !foundRanges[a.path] {
			t.Fatalf("generated synthetic coverage missing source ranges for %s surface %s", a.language, a.path)
		}
	}
}

func embeddedTxtarFile(a *txtar.Archive, name string) string {
	for _, f := range a.Files {
		if f.Name == name {
			return string(f.Data)
		}
	}
	return ""
}

func TestMultilangWorkflowRuns(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash not found")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not found")
	}

	fixtureDir := filepath.Join("..", "internal", "testdata", "multilang")
	workflowPath := filepath.Join(fixtureDir, "script", "workflow.txtar")
	workflow, err := txtar.ParseFile(workflowPath)
	if err != nil {
		t.Fatalf("parsing workflow txtar: %v", err)
	}

	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "go.mod"), []byte("module example.com/multilang\n\ngo 1.23\n"), 0644); err != nil {
		t.Fatalf("writing go.mod: %v", err)
	}
	copyFixtureFile(t, filepath.Join(fixtureDir, "go", "hello", "main.go"), filepath.Join(workDir, "go", "hello", "main.go"))
	for _, f := range workflow.Files {
		path := filepath.Join(workDir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("creating %s: %v", filepath.Dir(path), err)
		}
		mode := os.FileMode(0644)
		if strings.HasSuffix(f.Name, ".sh") {
			mode = 0755
		}
		if err := os.WriteFile(path, f.Data, mode); err != nil {
			t.Fatalf("writing %s: %v", f.Name, err)
		}
	}

	engine := script.NewEngine()
	var log bytes.Buffer
	state, err := script.NewState(context.Background(), workDir, []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + os.Getenv("HOME"),
		"GOCACHE=" + filepath.Join(t.TempDir(), "gocache"),
	})
	if err != nil {
		t.Fatalf("creating script state: %v", err)
	}
	defer state.CloseAndWait(&log)

	if err := engine.Execute(state, "workflow.txtar", bufio.NewReader(bytes.NewReader(workflow.Comment)), &log); err != nil {
		t.Fatalf("workflow failed: %v\n%s", err, log.String())
	}
	if !strings.Contains(log.String(), "hello covutil") {
		t.Fatalf("workflow output missing greeting:\n%s", log.String())
	}
}

func copyFixtureFile(t *testing.T, src, dst string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("reading %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(dst), err)
	}
	if err := os.WriteFile(dst, data, 0644); err != nil {
		t.Fatalf("writing %s: %v", dst, err)
	}
}

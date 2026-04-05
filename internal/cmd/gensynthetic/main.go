// Gensynthetic generates demo synthetic coverage data for bash and gotemplate
// artifacts, writing text coverage profiles loadable by covtree-web.
//
// Usage:
//
//	go run ./internal/cmd/gensynthetic -o /tmp/demo-coverage
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/tmc/covutil/synthetic"
)

func main() {
	outDir := flag.String("o", "", "output directory for coverage profiles")
	flag.Parse()
	if *outDir == "" {
		log.Fatal("must specify -o flag")
	}

	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		log.Fatal(err)
	}

	bashProfile := generateBashProfile()
	bashPath := filepath.Join(*outDir, "deploy.sh.cov")
	if err := os.WriteFile(bashPath, bashProfile, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote bash profile: %s\n", bashPath)

	tmplProfile := generateTemplateProfile()
	tmplPath := filepath.Join(*outDir, "report.tmpl.cov")
	if err := os.WriteFile(tmplPath, tmplProfile, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote template profile: %s\n", tmplPath)
}

func generateBashProfile() []byte {
	tracker := synthetic.NewScriptTracker(
		synthetic.WithLabels(map[string]string{
			"artifact_type": "bash",
			"artifact_name": "deploy.sh",
		}),
	)

	script := `#!/bin/bash
# Deploy script for the application

set -euo pipefail

# Build the binary
echo "Building..."
go build -o /tmp/myapp ./cmd/myapp

# Run tests
echo "Running tests..."
go test ./...

# Deploy to staging
echo "Deploying to staging..."
scp /tmp/myapp staging:/opt/myapp/bin/

# Health check
echo "Checking health..."
curl -sf http://staging:8080/health || exit 1

# Deploy to production
echo "Deploying to production..."
scp /tmp/myapp prod:/opt/myapp/bin/

echo "Done."`

	if err := tracker.ParseAndTrack(script, "deploy.sh", "bash", "deploy-test"); err != nil {
		log.Fatalf("parse bash: %v", err)
	}

	// Simulate: build and test succeed (lines 1-13), deploy to staging not reached
	executedLines := []int{1, 4, 7, 8, 9, 11, 12, 13}
	for _, line := range executedLines {
		tracker.TrackExecution("deploy.sh", "deploy-test", line)
	}

	profile, err := tracker.GenerateProfile("text")
	if err != nil {
		log.Fatalf("bash profile: %v", err)
	}
	return profile
}

func generateTemplateProfile() []byte {
	tracker := synthetic.NewScriptTracker(
		synthetic.WithLabels(map[string]string{
			"artifact_type": "gotemplate",
			"artifact_name": "report.tmpl",
		}),
	)

	tmpl := `{{/* Coverage report template */}}
<!DOCTYPE html>
<html>
<head><title>{{.Title}}</title></head>
<body>
  <h1>{{.Title}}</h1>
  {{range .Packages}}
  <div class="package">
    <h2>{{.ImportPath}}</h2>
    <p>Coverage: {{printf "%.1f%%" .Rate}}</p>
    {{if .Functions}}
    <ul>
      {{range .Functions}}
      <li>{{.Name}}: {{printf "%.1f%%" .Rate}}</li>
      {{end}}
    </ul>
    {{end}}
  </div>
  {{end}}
  {{if not .Packages}}
  <p>No coverage data available.</p>
  {{end}}
</body>
</html>`

	if err := tracker.ParseAndTrack(tmpl, "report.tmpl", "gotemplate", "render-test"); err != nil {
		log.Fatalf("parse tmpl: %v", err)
	}

	// Simulate: header + body rendered (1-16), empty-packages branch not taken
	for line := 1; line <= 16; line++ {
		tracker.TrackExecution("report.tmpl", "render-test", line)
	}

	profile, err := tracker.GenerateProfile("text")
	if err != nil {
		log.Fatalf("tmpl profile: %v", err)
	}
	return profile
}

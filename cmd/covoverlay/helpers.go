package main

const runtimeHelpers = `package coverage

import (
 "fmt"
 "os"
 "path/filepath"
 "strings"
)

var covutilInitialDir = os.Getenv("GOCOVERDIR")
var covutilInitialFiles, covutilInitialError = covutilFiles(covutilInitialDir)

func covutilFiles(dir string) (map[string]bool, error) {
 files := make(map[string]bool)
 if dir == "" { return files, nil }
 entries, err := os.ReadDir(dir)
 if os.IsNotExist(err) { return files, nil }
 if err != nil { return nil, err }
 for _, entry := range entries {
  if !entry.IsDir() && (strings.HasPrefix(entry.Name(), "covmeta.") || strings.HasPrefix(entry.Name(), "covcounters.")) {
   files[entry.Name()] = true
  }
 }
 return files, nil
}

// ForceWriteCoverageData writes metadata and a counter snapshot to GOCOVERDIR.
// The program must be instrumented in atomic mode and the directory must exist.
func ForceWriteCoverageData() error {
 dir := os.Getenv("GOCOVERDIR")
 if dir == "" { return fmt.Errorf("GOCOVERDIR is not set") }
 if err := WriteMetaDir(dir); err != nil { return err }
 return WriteCountersDir(dir)
}

// IsIntegrationMode reports whether integration coverage was explicitly enabled.
func IsIntegrationMode() bool { return os.Getenv("GO_INTEGRATION_COVERAGE") == "1" }

// GetNewCoverageFiles lists coverage files added since process initialization.
// When GOCOVERDIR changes, all coverage files in the new directory are returned.
// An absent initial directory is an empty baseline. Other startup listing errors
// remain errors: the set of files present at startup cannot be reconstructed.
func GetNewCoverageFiles() ([]string, error) {
 dir := os.Getenv("GOCOVERDIR")
 if dir == "" { return nil, fmt.Errorf("GOCOVERDIR is not set") }
 if dir == covutilInitialDir && covutilInitialError != nil { return nil, covutilInitialError }
 entries, err := os.ReadDir(dir)
 if err != nil { return nil, err }
 var files []string
 for _, entry := range entries {
  name := entry.Name()
  if entry.IsDir() || (!strings.HasPrefix(name, "covmeta.") && !strings.HasPrefix(name, "covcounters.")) { continue }
  if dir != covutilInitialDir || !covutilInitialFiles[name] { files = append(files, filepath.Join(dir, name)) }
 }
 return files, nil
}
`

const testingHelpers = `package testing

import (
 "context"
 "fmt"
 "os"
 "os/exec"
 "path/filepath"
 "runtime/coverage"
 "strings"
)

// RunWithIntegrationCoverage runs a serial subtest with its own coverage directory.
// It requires atomic coverage and GOCOVERDIR. Counters are cumulative; it does
// not reset process-wide counters or alter go test's own coverage summary.
// Coverage directories are retained for collection with covutil or go tool covdata.
func (t *T) RunWithIntegrationCoverage(name string, f func(*T)) bool {
 t.Helper()
 return t.Run(name, func(sub *T) {
  sub.Helper()
  parent := os.Getenv("GOCOVERDIR")
  if parent == "" { sub.Fatal("GOCOVERDIR is not set") }
  if CoverMode() != "atomic" { sub.Fatal("integration coverage requires -covermode=atomic") }
  dir, err := os.MkdirTemp(parent, "test-")
  if err != nil { sub.Fatal(err) }
  sub.Setenv("GOCOVERDIR", dir)
  sub.Setenv("GO_INTEGRATION_COVERAGE", "1")
  sub.Logf("coverage directory: %s", dir)
  sub.Cleanup(func() {
   if err := coverage.ForceWriteCoverageData(); err != nil { sub.Errorf("write coverage: %v", err) }
  })
  f(sub)
 })
}

// ExecuteBinaryWithCoverage runs an instrumented binary in a new coverage
// directory beneath GOCOVERDIR. It reports execution and missing-output errors,
// and retains output even when the binary fails. It does not merge the child
// binary's counters into the test binary's own coverage summary.
func (t *T) ExecuteBinaryWithCoverage(binary string, args ...string) error {
 t.Helper()
 parent := os.Getenv("GOCOVERDIR")
 if parent == "" { return fmt.Errorf("GOCOVERDIR is not set") }
 dir, err := os.MkdirTemp(parent, "binary-")
 if err != nil { return err }
 ctx := context.Background()
 if deadline, ok := t.Deadline(); ok {
  var cancel context.CancelFunc
  ctx, cancel = context.WithDeadline(ctx, deadline)
  defer cancel()
 }
 cmd := exec.CommandContext(ctx, binary, args...)
 cmd.Env = append(os.Environ(), "GOCOVERDIR="+dir)
 output, runErr := cmd.CombinedOutput()
 if len(output) > 0 { t.Logf("%s", output) }
 t.Logf("binary coverage directory: %s", dir)
 if runErr != nil { return fmt.Errorf("execute %s: %w", binary, runErr) }
 entries, err := os.ReadDir(dir)
 if err != nil { return err }
 var meta, counters bool
 for _, entry := range entries {
  info, err := entry.Info()
  if err != nil { return err }
  if !info.Mode().IsRegular() || info.Size() == 0 { continue }
  meta = meta || strings.HasPrefix(entry.Name(), "covmeta.")
  counters = counters || strings.HasPrefix(entry.Name(), "covcounters.")
 }
 if !meta || !counters { return fmt.Errorf("%s produced no complete coverage pod in %s", filepath.Base(binary), dir) }
 return nil
}
`

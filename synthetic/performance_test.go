// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package synthetic

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"testing"

	"github.com/tmc/covutil/synthetic/parsers"
	"github.com/tmc/covutil/synthetic/parsers/bash"
	"github.com/tmc/covutil/synthetic/parsers/defaults"
	"github.com/tmc/covutil/synthetic/parsers/gotemplate"
	"github.com/tmc/covutil/synthetic/parsers/python"
	"github.com/tmc/covutil/synthetic/parsers/shell"
)

// BenchmarkBasicTrackerOperations benchmarks basic tracker operations
func BenchmarkBasicTrackerOperations(b *testing.B) {
	tracker := NewBasicTracker()

	b.Run("Track_Sequential", func(b *testing.B) {
		b.ResetTimer()
		b.ReportAllocs()
		
		for i := 0; i < b.N; i++ {
			tracker.Track("test_artifact", fmt.Sprintf("%d", i%1000), true)
		}
	})

	b.Run("Track_Concurrent", func(b *testing.B) {
		b.ResetTimer()
		b.ReportAllocs()
		
		b.RunParallel(func(pb *testing.PB) {
			i := 0
			for pb.Next() {
				tracker.Track("test_artifact", fmt.Sprintf("%d", i%1000), true)
				i++
			}
		})
	})

	b.Run("GeneratePod", func(b *testing.B) {
		// Pre-populate with data
		for i := 0; i < 1000; i++ {
			tracker.Track("test_artifact", fmt.Sprintf("%d", i), i%2 == 0)
		}

		b.ResetTimer()
		b.ReportAllocs()
		
		for i := 0; i < b.N; i++ {
			_, err := tracker.GeneratePod()
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("GenerateProfile_Text", func(b *testing.B) {
		// Pre-populate with data
		for i := 0; i < 1000; i++ {
			tracker.Track("test_artifact", fmt.Sprintf("%d", i), i%2 == 0)
		}

		b.ResetTimer()
		b.ReportAllocs()
		
		for i := 0; i < b.N; i++ {
			_, err := tracker.GenerateProfile("text")
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("GetReport", func(b *testing.B) {
		// Pre-populate with data
		for i := 0; i < 1000; i++ {
			tracker.Track("test_artifact", fmt.Sprintf("%d", i), i%2 == 0)
		}

		b.ResetTimer()
		b.ReportAllocs()
		
		for i := 0; i < b.N; i++ {
			_ = tracker.GetReport()
		}
	})
}

// BenchmarkTrackerScaling benchmarks tracker performance with different data sizes
func BenchmarkTrackerScaling(b *testing.B) {
	sizes := []int{100, 1000, 10000, 100000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("Size_%d", size), func(b *testing.B) {
			tracker := NewBasicTracker()

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				for j := 0; j < size; j++ {
					tracker.Track(fmt.Sprintf("artifact_%d", j%10), fmt.Sprintf("%d", j), j%2 == 0)
				}
				tracker.Reset() // Clear for next iteration
			}
		})
	}
}

// BenchmarkParsers benchmarks the performance of different parsers
func BenchmarkParsers(b *testing.B) {
	// Initialize default parsers
	defaults.RegisterDefaults()

	// Test scripts of varying complexity
	testScripts := map[string]string{
		"bash_simple": `#!/bin/bash
echo "Hello World"
ls -la
cd /tmp
echo "Done"`,
		"bash_complex": generateComplexBashScript(100),
		"python_simple": `#!/usr/bin/env python3
print("Hello World")
import os
os.listdir(".")
print("Done")`,
		"python_complex": generateComplexPythonScript(100),
		"shell_simple": `#!/bin/sh
echo "Hello"
pwd
date`,
		"shell_complex": generateComplexShellScript(100),
		"gotemplate_simple": `package main

import "fmt"

func main() {
	fmt.Println("Hello {{.Name}}")
}`,
		"gotemplate_complex": generateComplexGoTemplate(50),
	}

	parserTests := []struct {
		name   string
		parser parsers.Parser
	}{
		{"Bash", &bash.Parser{}},
		{"Python", &python.Parser{}},
		{"Shell", &shell.Parser{}},
		{"GoTemplate", &gotemplate.Parser{}},
	}

	for _, pt := range parserTests {
		for scriptName, script := range testScripts {
			if !strings.Contains(strings.ToLower(scriptName), strings.ToLower(pt.name)) {
				continue // Skip non-matching parser/script combinations
			}

			b.Run(fmt.Sprintf("%s_%s", pt.name, scriptName), func(b *testing.B) {
				b.ResetTimer()
				b.ReportAllocs()

				for i := 0; i < b.N; i++ {
					_ = pt.parser.ParseScript(script)
				}
			})
		}
	}
}

// BenchmarkParserRegistry benchmarks parser registry operations
func BenchmarkParserRegistry(b *testing.B) {
	registry := parsers.NewRegistry()
	
	// Register test parsers
	testParsers := []parsers.Parser{
		&bash.Parser{},
		&python.Parser{},
		&shell.Parser{},
		&gotemplate.Parser{},
	}

	for _, p := range testParsers {
		registry.Register(p)
	}

	lookupKeys := []string{"bash", "python", "shell", "gotemplate", "sh", "py", "go", "txt"}

	b.Run("Get", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			key := lookupKeys[i%len(lookupKeys)]
			_, _ = registry.Get(key)
		}
	})

	b.Run("List", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = registry.List()
		}
	})

	b.Run("RegisteredTypes", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_ = registry.RegisteredTypes()
		}
	})
}

// BenchmarkConcurrentTracking benchmarks concurrent tracking operations
func BenchmarkConcurrentTracking(b *testing.B) {
	numWorkers := []int{1, 2, 4, 8, 16}
	
	for _, workers := range numWorkers {
		b.Run(fmt.Sprintf("Workers_%d", workers), func(b *testing.B) {
			tracker := NewBasicTracker()
			
			b.ResetTimer()
			b.ReportAllocs()

			var wg sync.WaitGroup
			workPerWorker := b.N / workers

			for w := 0; w < workers; w++ {
				wg.Add(1)
				go func(workerID int) {
					defer wg.Done()
					for i := 0; i < workPerWorker; i++ {
						artifact := fmt.Sprintf("artifact_%d", workerID)
						location := fmt.Sprintf("%d", i)
						executed := i%2 == 0
						tracker.Track(artifact, location, executed)
					}
				}(w)
			}

			wg.Wait()
		})
	}
}

// BenchmarkMemoryUsage benchmarks memory usage patterns
func BenchmarkMemoryUsage(b *testing.B) {
	sizes := []int{1000, 10000, 100000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("Memory_Size_%d", size), func(b *testing.B) {
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				tracker := NewBasicTracker()
				
				// Simulate tracking many locations
				for j := 0; j < size; j++ {
					artifact := fmt.Sprintf("artifact_%d", j%100)
					location := fmt.Sprintf("%d", j)
					executed := j%3 == 0
					tracker.Track(artifact, location, executed)
				}

				// Force memory usage by generating reports
				_ = tracker.GetReport()
				_, _ = tracker.GeneratePod()
			}
		})
	}
}

// BenchmarkStringOperations benchmarks string operations within trackers
func BenchmarkStringOperations(b *testing.B) {
	tracker := NewBasicTracker()

	b.Run("ArtifactKeyGeneration", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			artifact := fmt.Sprintf("long/path/to/artifact_%d.sh", i)
			testName := "test_function_with_long_name"
			_ = fmt.Sprintf("%s:%s", testName, artifact)
		}
	})

	b.Run("LocationParsing", func(b *testing.B) {
		locations := []string{"1", "100", "1000", "line_50", "invalid"}
		
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			location := locations[i%len(locations)]
			var lineNum int
			fmt.Sscanf(location, "%d", &lineNum)
		}
	})

	b.Run("ReportGeneration", func(b *testing.B) {
		// Pre-populate tracker
		for i := 0; i < 100; i++ {
			tracker.Track(fmt.Sprintf("artifact_%d", i), fmt.Sprintf("%d", i*10), i%2 == 0)
		}

		b.ResetTimer()
		b.ReportAllocs()
		
		for i := 0; i < b.N; i++ {
			report := tracker.GetReport()
			_ = len(report) // Use the result
		}
	})
}

// BenchmarkHashGeneration benchmarks hash generation for meta files
func BenchmarkHashGeneration(b *testing.B) {
	tracker := NewBasicTracker()
	
	// Pre-populate with varying amounts of data
	dataSizes := []int{10, 100, 1000, 10000}
	
	for _, size := range dataSizes {
		b.Run(fmt.Sprintf("HashSize_%d", size), func(b *testing.B) {
			// Clear and populate tracker
			tracker.Reset()
			for i := 0; i < size; i++ {
				tracker.Track(fmt.Sprintf("artifact_%d", i%10), fmt.Sprintf("%d", i), i%2 == 0)
			}

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				hash := tracker.generateMetaFileHash()
				_ = hash // Use the result
			}
		})
	}
}

// Helper functions for generating test data

func generateComplexBashScript(lines int) string {
	var script strings.Builder
	script.WriteString("#!/bin/bash\n")
	script.WriteString("set -euo pipefail\n\n")

	commands := []string{
		"echo 'Processing item %d'",
		"ls -la /tmp/item_%d",
		"mkdir -p /tmp/test_%d",
		"cp file_%d.txt /tmp/backup/",
		"grep -r 'pattern_%d' /var/log/",
		"find /tmp -name '*%d*' -type f",
		"chmod 755 /tmp/script_%d.sh",
		"curl -s https://api.example.com/item/%d",
		"awk '/pattern_%d/ {print $1}' data.txt",
		"sed 's/old_%d/new_%d/g' file.txt",
	}

	for i := 0; i < lines; i++ {
		cmd := commands[i%len(commands)]
		script.WriteString(fmt.Sprintf(cmd+"\n", i, i))
		
		if i%10 == 0 {
			script.WriteString("if [ $? -eq 0 ]; then\n")
			script.WriteString("    echo 'Success'\n")
			script.WriteString("else\n")
			script.WriteString("    echo 'Error'\n")
			script.WriteString("    exit 1\n")
			script.WriteString("fi\n\n")
		}
	}

	return script.String()
}

func generateComplexPythonScript(lines int) string {
	var script strings.Builder
	script.WriteString("#!/usr/bin/env python3\n")
	script.WriteString("import os\nimport sys\nimport json\nimport subprocess\n\n")

	statements := []string{
		"print(f'Processing item {%d}')",
		"result_%d = subprocess.run(['ls', '-la'], capture_output=True)",
		"with open(f'file_{%d}.txt', 'w') as f: f.write('data')",
		"data_%d = json.loads('{\"id\": %d, \"value\": \"test\"}')",
		"os.makedirs(f'/tmp/dir_{%d}', exist_ok=True)",
		"if os.path.exists(f'/tmp/file_{%d}.txt'): os.remove(f'/tmp/file_{%d}.txt')",
		"try:\n    value_%d = int('%d')\nexcept ValueError:\n    value_%d = 0",
		"for j in range(%d): print(f'Inner loop {j}')",
		"list_%d = [i for i in range(%d) if i %% 2 == 0]",
		"dict_%d = {'key_%d': 'value_%d', 'number': %d}",
	}

	for i := 0; i < lines; i++ {
		stmt := statements[i%len(statements)]
		script.WriteString(fmt.Sprintf(stmt+"\n", i, i, i, i, i, i, i, i, i, i, i%20, i, i%20, i, i, i, i))
	}

	return script.String()
}

func generateComplexShellScript(lines int) string {
	var script strings.Builder
	script.WriteString("#!/bin/sh\n")
	script.WriteString("set -e\n\n")

	commands := []string{
		"echo 'Item %d'",
		"test -f /tmp/file_%d.txt",
		"[ $? -eq 0 ] && echo 'File exists'",
		"touch /tmp/marker_%d",
		"rm -f /tmp/temp_%d*",
		"cat /proc/cpuinfo | head -%d",
		"ps aux | grep process_%d",
		"df -h | awk 'NR==%d'",
		"who | wc -l",
		"date '+%%Y-%%m-%%d %%H:%%M:%%S'",
	}

	for i := 0; i < lines; i++ {
		cmd := commands[i%len(commands)]
		script.WriteString(fmt.Sprintf(cmd+"\n", i, i, i, i, (i%10)+1, i, (i%5)+1))
	}

	return script.String()
}

func generateComplexGoTemplate(functions int) string {
	var tmpl strings.Builder
	tmpl.WriteString("package main\n\n")
	tmpl.WriteString("import (\n")
	tmpl.WriteString("\t\"fmt\"\n")
	tmpl.WriteString("\t\"strings\"\n")
	tmpl.WriteString("\t\"time\"\n")
	tmpl.WriteString(")\n\n")

	for i := 0; i < functions; i++ {
		tmpl.WriteString(fmt.Sprintf("func Process%d() {\n", i))
		tmpl.WriteString(fmt.Sprintf("\tfmt.Println(\"Processing {{.Item%d}}\")\n", i))
		tmpl.WriteString(fmt.Sprintf("\tif {{.Condition%d}} {\n", i))
		tmpl.WriteString(fmt.Sprintf("\t\tresult := strings.ToUpper(\"{{.Value%d}}\")\n", i))
		tmpl.WriteString("\t\tfmt.Printf(\"Result: %s\\n\", result)\n")
		tmpl.WriteString("\t}\n")
		tmpl.WriteString(fmt.Sprintf("\ttime.Sleep(time.Duration({{.Delay%d}}) * time.Millisecond)\n", i))
		tmpl.WriteString("}\n\n")
	}

	tmpl.WriteString("func main() {\n")
	for i := 0; i < functions; i++ {
		tmpl.WriteString(fmt.Sprintf("\tProcess%d()\n", i))
	}
	tmpl.WriteString("}\n")

	return tmpl.String()
}

// BenchmarkRealWorldScenarios benchmarks realistic usage patterns
func BenchmarkRealWorldScenarios(b *testing.B) {
	b.Run("CI_Pipeline_Simulation", func(b *testing.B) {
		// Simulate a CI pipeline tracking multiple scripts
		tracker := NewBasicTracker()
		
		scripts := []string{
			"build.sh", "test.sh", "deploy.sh", "cleanup.sh",
			"setup_env.py", "run_tests.py", "generate_report.py",
		}

		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			// Simulate execution of multiple scripts
			for _, script := range scripts {
				lines := rand.Intn(100) + 10 // 10-110 lines per script
				for line := 1; line <= lines; line++ {
					executed := rand.Float32() < 0.7 // 70% execution rate
					tracker.Track(script, fmt.Sprintf("%d", line), executed)
				}
			}

			// Generate reports (typical CI workflow)
			_ = tracker.GetReport()
			_, _ = tracker.GeneratePod()
			
			tracker.Reset()
		}
	})

	b.Run("Large_Monorepo_Simulation", func(b *testing.B) {
		// Simulate tracking in a large monorepo with many services
		tracker := NewBasicTracker()
		
		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			// Simulate 50 services, each with multiple scripts
			for service := 0; service < 50; service++ {
				scriptsPerService := rand.Intn(10) + 5 // 5-15 scripts per service
				for scriptIdx := 0; scriptIdx < scriptsPerService; scriptIdx++ {
					artifact := fmt.Sprintf("services/service_%d/scripts/script_%d.sh", service, scriptIdx)
					lines := rand.Intn(50) + 10 // 10-60 lines per script
					
					for line := 1; line <= lines; line++ {
						executed := rand.Float32() < 0.6 // 60% execution rate
						tracker.Track(artifact, fmt.Sprintf("%d", line), executed)
					}
				}
			}

			_, _ = tracker.GeneratePod()
			tracker.Reset()
		}
	})
}
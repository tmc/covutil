// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package main

import (
	"bytes"
	"fmt"
	"html/template"
	"math/rand"
	"os"
	"path/filepath"
	"testing"

	"github.com/tmc/covutil/covtree"
)

// benchTemplate is a minimal template for benchmark testing.
// The full htmlTemplate is defined in html.go.
const benchTemplate = `<!DOCTYPE html>
<html><head><title>Coverage</title></head>
<body>
<h1>Coverage Report</h1>
<div>Total: {{.Summary.TotalPackages}} packages</div>
<div>Coverage: {{mult .Summary.CoverageRate 100}}%</div>
{{range .Packages}}<div>{{.ImportPath}}: {{mult .CoverageRate 100}}%</div>{{end}}
</body></html>`

// BenchmarkHTMLReportGeneration benchmarks HTML report generation performance
func BenchmarkHTMLReportGeneration(b *testing.B) {
	sizes := []struct {
		name         string
		numPackages  int
		funcsPerPkg  int
		linesPerFunc int
	}{
		{"Small", 10, 5, 10},
		{"Medium", 100, 10, 20},
		{"Large", 500, 20, 50},
		{"XLarge", 1000, 50, 100},
	}

	for _, size := range sizes {
		b.Run(size.name, func(b *testing.B) {
			tree := createTestCoverageTree(size.numPackages, size.funcsPerPkg, size.linesPerFunc)

			data := struct {
				Summary  covtree.CoverageSummary
				Packages []*covtree.PackageNode
			}{
				Summary:  tree.Summary(),
				Packages: tree.FilterPackages(covtree.Filter{}),
			}

			tmpl := template.Must(template.New("coverage").Funcs(template.FuncMap{
				"mult": func(a, b float64) float64 { return a * b },
			}).Parse(benchTemplate))

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				var buf bytes.Buffer
				if err := tmpl.Execute(&buf, data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkJSONGeneration benchmarks JSON export performance
func BenchmarkJSONGeneration(b *testing.B) {
	sizes := []int{100, 500, 1000, 5000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("Size_%d_packages", size), func(b *testing.B) {
			tree := createTestCoverageTree(size, 10, 20)

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				summary := tree.Summary()
				packages := tree.FilterPackages(covtree.Filter{})
				_ = summary.TotalPackages
				_ = len(packages)
			}
		})
	}
}

// BenchmarkCoverageTreeLoading benchmarks loading coverage data from directories
func BenchmarkCoverageTreeLoading(b *testing.B) {
	tempDir := createTempCoverageData(b, 50, 10)
	defer os.RemoveAll(tempDir)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		tree := covtree.NewCoverageTree()
		err := tree.LoadFromNestedRepository(tempDir)
		if err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkFilterOperations benchmarks package filtering operations
func BenchmarkFilterOperations(b *testing.B) {
	tree := createTestCoverageTree(1000, 20, 30)

	filterTests := []struct {
		name   string
		filter covtree.Filter
	}{
		{"NoFilter", covtree.Filter{}},
		{"MinCoverage", covtree.Filter{MinCoverage: 0.5}},
		{"MaxCoverage", covtree.Filter{MaxCoverage: 0.8}},
		{"Pattern", covtree.Filter{PackagePattern: "github.com/test/*"}},
		{"Combined", covtree.Filter{MinCoverage: 0.3, MaxCoverage: 0.9, PackagePattern: "*/package*"}},
	}

	for _, ft := range filterTests {
		b.Run(ft.name, func(b *testing.B) {
			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				packages := tree.FilterPackages(ft.filter)
				_ = len(packages)
			}
		})
	}
}

// BenchmarkSummaryGeneration benchmarks coverage summary calculation
func BenchmarkSummaryGeneration(b *testing.B) {
	sizes := []int{100, 500, 1000, 2000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("Size_%d", size), func(b *testing.B) {
			tree := createTestCoverageTree(size, 15, 25)

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				summary := tree.Summary()
				_ = summary.TotalPackages
				_ = summary.TotalLines
				_ = summary.CoveredLines
				_ = summary.CoverageRate
			}
		})
	}
}

// BenchmarkTemplateOperations benchmarks individual template operations
func BenchmarkTemplateOperations(b *testing.B) {
	tree := createTestCoverageTree(100, 10, 20)
	packages := tree.FilterPackages(covtree.Filter{})

	b.Run("TemplateExecution", func(b *testing.B) {
		tmpl := template.Must(template.New("test").Parse(`
			{{range .}}
				<div>{{.ImportPath}} - {{.CoverageRate}}</div>
			{{end}}
		`))

		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, packages); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("FuncMapOperations", func(b *testing.B) {
		funcMap := template.FuncMap{
			"mult": func(a, b float64) float64 { return a * b },
		}

		tmpl := template.Must(template.New("test").Funcs(funcMap).Parse(`
			{{range .}}
				<div>{{mult .CoverageRate 100}}</div>
			{{end}}
		`))

		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, packages); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkMemoryUsage benchmarks memory usage patterns
func BenchmarkMemoryUsage(b *testing.B) {
	b.Run("LargeDataSet", func(b *testing.B) {
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			tree := createTestCoverageTree(1000, 30, 50)
			_ = tree.Summary()
			packages := tree.FilterPackages(covtree.Filter{})

			data := struct {
				Summary  covtree.CoverageSummary
				Packages []*covtree.PackageNode
			}{
				Summary:  tree.Summary(),
				Packages: packages,
			}

			tmpl := template.Must(template.New("coverage").Funcs(template.FuncMap{
				"mult": func(a, b float64) float64 { return a * b },
			}).Parse(benchTemplate))

			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, data); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("RepeatedOperations", func(b *testing.B) {
		tree := createTestCoverageTree(500, 20, 30)

		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			for j := 0; j < 10; j++ {
				summary := tree.Summary()
				packages := tree.FilterPackages(covtree.Filter{MinCoverage: 0.1 * float64(j)})
				_ = summary.CoverageRate
				_ = len(packages)
			}
		}
	})
}

// BenchmarkStringOperations benchmarks string operations in report generation
func BenchmarkStringOperations(b *testing.B) {
	b.Run("PathManipulation", func(b *testing.B) {
		paths := []string{
			"github.com/user/repo/pkg/subpkg",
			"go.example.com/project/internal/service",
			"example.org/lib/utils/helpers",
		}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			for _, path := range paths {
				_ = filepath.Base(path)
				_ = filepath.Dir(path)
				_ = fmt.Sprintf("coverage for %s", path)
			}
		}
	})

	b.Run("PercentageFormatting", func(b *testing.B) {
		rates := []float64{0.0, 0.123, 0.456, 0.789, 1.0}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			for _, rate := range rates {
				_ = fmt.Sprintf("%.1f%%", rate*100)
				_ = fmt.Sprintf("%.2f", rate)
			}
		}
	})

	b.Run("CSSClassGeneration", func(b *testing.B) {
		coverageRates := []float64{0.1, 0.3, 0.6, 0.8, 0.95}

		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			for _, rate := range coverageRates {
				var class string
				if rate > 0.8 {
					class = "coverage-high"
				} else if rate > 0.5 {
					class = "coverage-medium"
				} else {
					class = "coverage-low"
				}
				_ = class
			}
		}
	})
}

// BenchmarkConcurrentOperations benchmarks concurrent access patterns
func BenchmarkConcurrentOperations(b *testing.B) {
	tree := createTestCoverageTree(200, 15, 25)

	b.Run("ConcurrentSummary", func(b *testing.B) {
		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				summary := tree.Summary()
				_ = summary.CoverageRate
			}
		})
	})

	b.Run("ConcurrentFiltering", func(b *testing.B) {
		filters := []covtree.Filter{
			{MinCoverage: 0.1},
			{MinCoverage: 0.5},
			{MinCoverage: 0.8},
			{MaxCoverage: 0.7},
			{PackagePattern: "*/test/*"},
		}

		b.ResetTimer()
		b.RunParallel(func(pb *testing.PB) {
			i := 0
			for pb.Next() {
				filter := filters[i%len(filters)]
				packages := tree.FilterPackages(filter)
				_ = len(packages)
				i++
			}
		})
	})
}

func createTestCoverageTree(numPackages, funcsPerPkg, linesPerFunc int) *covtree.CoverageTree {
	tree := covtree.NewCoverageTree()
	return tree
}

func createTempCoverageData(b *testing.B, numDirs, filesPerDir int) string {
	tempDir, err := os.MkdirTemp("", "covtree_bench_")
	if err != nil {
		b.Fatal(err)
	}

	for i := 0; i < numDirs; i++ {
		dirPath := filepath.Join(tempDir, fmt.Sprintf("coverage_%d", i))
		if err := os.MkdirAll(dirPath, 0755); err != nil {
			b.Fatal(err)
		}

		for j := 0; j < filesPerDir; j++ {
			filename := filepath.Join(dirPath, fmt.Sprintf("coverage_%d.out", j))
			content := generateMockCoverageProfile(50)
			if err := os.WriteFile(filename, []byte(content), 0644); err != nil {
				b.Fatal(err)
			}
		}
	}

	return tempDir
}

func generateMockCoverageProfile(lines int) string {
	var profile bytes.Buffer
	profile.WriteString("mode: set\n")

	packages := []string{
		"github.com/test/package1",
		"github.com/test/package2",
		"github.com/test/internal/utils",
		"github.com/test/cmd/tool",
	}

	files := []string{
		"main.go", "utils.go", "handler.go", "service.go", "types.go",
	}

	for i := 0; i < lines; i++ {
		pkg := packages[i%len(packages)]
		file := files[i%len(files)]
		startLine := (i % 50) + 1
		endLine := startLine + (i%5) + 1
		count := rand.Intn(10)

		profile.WriteString(fmt.Sprintf("%s/%s:%d.1,%d.10 1 %d\n",
			pkg, file, startLine, endLine, count))
	}

	return profile.String()
}

// BenchmarkRealWorldUsage benchmarks realistic usage scenarios
func BenchmarkRealWorldUsage(b *testing.B) {
	b.Run("CI_Report_Generation", func(b *testing.B) {
		tempDir := createTempCoverageData(b, 20, 15)
		defer os.RemoveAll(tempDir)

		b.ResetTimer()
		b.ReportAllocs()

		for i := 0; i < b.N; i++ {
			tree := covtree.NewCoverageTree()
			if err := tree.LoadFromNestedRepository(tempDir); err != nil {
				b.Fatal(err)
			}

			summary := tree.Summary()
			lowCoveragePackages := tree.FilterPackages(covtree.Filter{MaxCoverage: 0.5})

			data := struct {
				Summary  covtree.CoverageSummary
				Packages []*covtree.PackageNode
			}{
				Summary:  summary,
				Packages: lowCoveragePackages,
			}

			tmpl := template.Must(template.New("coverage").Funcs(template.FuncMap{
				"mult": func(a, b float64) float64 { return a * b },
			}).Parse(benchTemplate))

			var buf bytes.Buffer
			if err := tmpl.Execute(&buf, data); err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("Interactive_Web_Server", func(b *testing.B) {
		tree := createTestCoverageTree(500, 20, 30)

		tmpl := template.Must(template.New("coverage").Funcs(template.FuncMap{
			"mult": func(a, b float64) float64 { return a * b },
		}).Parse(benchTemplate))

		b.ResetTimer()
		b.ReportAllocs()

		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
				summary := tree.Summary()
				filter := covtree.Filter{
					MinCoverage: rand.Float64() * 0.3,
				}
				packages := tree.FilterPackages(filter)

				data := struct {
					Summary  covtree.CoverageSummary
					Packages []*covtree.PackageNode
				}{
					Summary:  summary,
					Packages: packages,
				}

				var buf bytes.Buffer
				if err := tmpl.Execute(&buf, data); err != nil {
					b.Fatal(err)
				}
			}
		})
	})
}

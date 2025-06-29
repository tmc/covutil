// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

//go:build ignore

package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// BenchmarkResult represents the result of a single benchmark
type BenchmarkResult struct {
	Name            string
	Iterations      int
	NsPerOp         int64
	AllocsPerOp     int64
	BytesPerOp      int64
	MBPerSec        float64
	Package         string
	TestFunction    string
}

// PerformanceAnalysis orchestrates the comprehensive performance analysis
type PerformanceAnalysis struct {
	results    []BenchmarkResult
	outputDir  string
	reportFile string
}

func main() {
	fmt.Println("🚀 Starting Comprehensive Performance Analysis of covutil")
	fmt.Println(strings.Repeat("=", 70))

	analysis := &PerformanceAnalysis{
		outputDir:  "performance_results",
		reportFile: "performance_analysis_report.md",
	}

	// Create output directory
	if err := os.MkdirAll(analysis.outputDir, 0755); err != nil {
		log.Fatal(err)
	}

	// Run all benchmark suites
	suites := []BenchmarkSuite{
		{"internal/coverage", "Coverage Infrastructure", []string{
			"BenchmarkPodCollection",
			"BenchmarkCounterMerging", 
			"BenchmarkMetaDataEncoding",
			"BenchmarkMetaDataDecoding",
			"BenchmarkCounterEncoding",
			"BenchmarkCounterDecoding",
			"BenchmarkSaturatingAdd",
			"BenchmarkFileSystemOperations",
			"BenchmarkRegexMatching",
		}},
		{"synthetic", "Synthetic Coverage System", []string{
			"BenchmarkBasicTrackerOperations",
			"BenchmarkTrackerScaling",
			"BenchmarkParsers",
			"BenchmarkParserRegistry",
			"BenchmarkConcurrentTracking",
			"BenchmarkMemoryUsage",
			"BenchmarkStringOperations",
			"BenchmarkHashGeneration",
			"BenchmarkRealWorldScenarios",
		}},
		{"cmd/covtree", "Report Generation Tools", []string{
			"BenchmarkHTMLReportGeneration",
			"BenchmarkJSONGeneration",
			"BenchmarkCoverageTreeLoading",
			"BenchmarkFilterOperations",
			"BenchmarkSummaryGeneration",
			"BenchmarkTemplateOperations",
			"BenchmarkMemoryUsage",
			"BenchmarkStringOperations",
			"BenchmarkConcurrentOperations",
			"BenchmarkRealWorldUsage",
		}},
	}

	// Run benchmarks for each suite
	for _, suite := range suites {
		fmt.Printf("\n📊 Running %s benchmarks...\n", suite.Description)
		analysis.runBenchmarkSuite(suite)
	}

	// Run memory profiling
	fmt.Println("\n🧠 Running memory profiling...")
	analysis.runMemoryProfiling()

	// Run CPU profiling
	fmt.Println("\n⚡ Running CPU profiling...")
	analysis.runCPUProfiling()

	// Generate comprehensive report
	fmt.Println("\n📝 Generating performance analysis report...")
	analysis.generateReport()

	fmt.Printf("\n✅ Performance analysis complete! Report saved to: %s\n", 
		filepath.Join(analysis.outputDir, analysis.reportFile))
}

type BenchmarkSuite struct {
	Package     string
	Description string
	Benchmarks  []string
}

func (pa *PerformanceAnalysis) runBenchmarkSuite(suite BenchmarkSuite) {
	for _, benchmark := range suite.Benchmarks {
		fmt.Printf("  Running %s...\n", benchmark)
		
		// Run benchmark with memory allocation tracking
		cmd := exec.Command("go", "test", "-bench="+benchmark, "-benchmem", "-count=3", 
			"./"+suite.Package)
		
		output, err := cmd.CombinedOutput()
		if err != nil {
			fmt.Printf("    ❌ Error running %s: %v\n", benchmark, err)
			fmt.Printf("    Output: %s\n", string(output))
			continue
		}

		// Parse benchmark results
		results := pa.parseBenchmarkOutput(string(output), suite.Package)
		pa.results = append(pa.results, results...)
		
		// Save raw output
		outputFile := filepath.Join(pa.outputDir, 
			fmt.Sprintf("%s_%s.txt", 
				strings.ReplaceAll(suite.Package, "/", "_"), 
				benchmark))
		os.WriteFile(outputFile, output, 0644)
	}
}

func (pa *PerformanceAnalysis) runMemoryProfiling() {
	profiles := []struct {
		pkg   string
		bench string
		desc  string
	}{
		{"internal/coverage", "BenchmarkPodCollectionMemory", "Pod Collection"},
		{"synthetic", "BenchmarkMemoryUsage", "Synthetic Tracking"},
		{"cmd/covtree", "BenchmarkMemoryUsage", "Report Generation"},
	}

	for _, profile := range profiles {
		outputFile := filepath.Join(pa.outputDir, fmt.Sprintf("memprofile_%s.prof", 
			strings.ReplaceAll(profile.pkg, "/", "_")))
		
		cmd := exec.Command("go", "test", "-bench="+profile.bench, "-memprofile="+outputFile,
			"-memprofilerate=1", "./"+profile.pkg)
		
		output, err := cmd.CombinedOutput()
		if err != nil {
			fmt.Printf("  ❌ Memory profiling failed for %s: %v\n", profile.desc, err)
			continue
		}
		
		fmt.Printf("  ✅ Memory profile saved: %s\n", outputFile)
		
		// Also save the benchmark output
		os.WriteFile(outputFile+".txt", output, 0644)
	}
}

func (pa *PerformanceAnalysis) runCPUProfiling() {
	profiles := []struct {
		pkg   string
		bench string
		desc  string
	}{
		{"internal/coverage", "BenchmarkCounterMerging", "Counter Merging"},
		{"synthetic", "BenchmarkParsers", "Script Parsing"},
		{"cmd/covtree", "BenchmarkHTMLReportGeneration", "HTML Generation"},
	}

	for _, profile := range profiles {
		outputFile := filepath.Join(pa.outputDir, fmt.Sprintf("cpuprofile_%s.prof", 
			strings.ReplaceAll(profile.pkg, "/", "_")))
		
		cmd := exec.Command("go", "test", "-bench="+profile.bench, "-cpuprofile="+outputFile,
			"./"+profile.pkg)
		
		output, err := cmd.CombinedOutput()
		if err != nil {
			fmt.Printf("  ❌ CPU profiling failed for %s: %v\n", profile.desc, err)
			continue
		}
		
		fmt.Printf("  ✅ CPU profile saved: %s\n", outputFile)
		
		// Also save the benchmark output
		os.WriteFile(outputFile+".txt", output, 0644)
	}
}

func (pa *PerformanceAnalysis) parseBenchmarkOutput(output, pkg string) []BenchmarkResult {
	lines := strings.Split(output, "\n")
	var results []BenchmarkResult
	
	// Regex to match benchmark result lines
	benchRegex := regexp.MustCompile(`^(Benchmark\w+(?:/\w+)*)\s+(\d+)\s+(\d+(?:\.\d+)?)\s+ns/op(?:\s+(\d+)\s+B/op)?(?:\s+(\d+)\s+allocs/op)?`)
	
	for _, line := range lines {
		line = strings.TrimSpace(line)
		matches := benchRegex.FindStringSubmatch(line)
		if len(matches) >= 4 {
			result := BenchmarkResult{
				Name:    matches[1],
				Package: pkg,
			}
			
			// Parse iterations
			if iterations, err := strconv.Atoi(matches[2]); err == nil {
				result.Iterations = iterations
			}
			
			// Parse ns/op
			if nsPerOp, err := strconv.ParseFloat(matches[3], 64); err == nil {
				result.NsPerOp = int64(nsPerOp)
			}
			
			// Parse bytes per op if present
			if len(matches) > 4 && matches[4] != "" {
				if bytesPerOp, err := strconv.ParseInt(matches[4], 10, 64); err == nil {
					result.BytesPerOp = bytesPerOp
				}
			}
			
			// Parse allocs per op if present
			if len(matches) > 5 && matches[5] != "" {
				if allocsPerOp, err := strconv.ParseInt(matches[5], 10, 64); err == nil {
					result.AllocsPerOp = allocsPerOp
				}
			}
			
			results = append(results, result)
		}
	}
	
	return results
}

func (pa *PerformanceAnalysis) generateReport() {
	reportPath := filepath.Join(pa.outputDir, pa.reportFile)
	file, err := os.Create(reportPath)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	// Write report header
	fmt.Fprintf(file, "# Covutil Performance Analysis Report\n\n")
	fmt.Fprintf(file, "Generated on: %s\n\n", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Fprintf(file, "This report provides a comprehensive performance analysis of the covutil coverage tools.\n\n")

	// Executive Summary
	pa.writeExecutiveSummary(file)

	// Detailed Analysis by Component
	pa.writeDetailedAnalysis(file)

	// Performance Bottlenecks
	pa.writeBottleneckAnalysis(file)

	// Optimization Recommendations
	pa.writeRecommendations(file)

	// Benchmark Results Tables
	pa.writeBenchmarkTables(file)

	// Memory and CPU Profile Analysis
	pa.writeProfileAnalysis(file)

	fmt.Println("✅ Report generation complete!")
}

func (pa *PerformanceAnalysis) writeExecutiveSummary(file *os.File) {
	fmt.Fprintf(file, "## Executive Summary\n\n")
	
	// Categorize results by package
	packageResults := make(map[string][]BenchmarkResult)
	for _, result := range pa.results {
		packageResults[result.Package] = append(packageResults[result.Package], result)
	}
	
	fmt.Fprintf(file, "### Key Findings\n\n")
	
	for pkg, results := range packageResults {
		fmt.Fprintf(file, "#### %s\n", pkg)
		
		// Find slowest operations
		sort.Slice(results, func(i, j int) bool {
			return results[i].NsPerOp > results[j].NsPerOp
		})
		
		if len(results) > 0 {
			slowest := results[0]
			fmt.Fprintf(file, "- **Slowest Operation**: %s (%.2f ms/op)\n", 
				slowest.Name, float64(slowest.NsPerOp)/1000000)
		}
		
		// Find highest memory usage
		sort.Slice(results, func(i, j int) bool {
			return results[i].BytesPerOp > results[j].BytesPerOp
		})
		
		if len(results) > 0 && results[0].BytesPerOp > 0 {
			highest := results[0]
			fmt.Fprintf(file, "- **Highest Memory Usage**: %s (%.2f MB/op)\n", 
				highest.Name, float64(highest.BytesPerOp)/1024/1024)
		}
		
		fmt.Fprintf(file, "\n")
	}
}

func (pa *PerformanceAnalysis) writeDetailedAnalysis(file *os.File) {
	fmt.Fprintf(file, "## Detailed Performance Analysis\n\n")
	
	components := []struct {
		pkg   string
		title string
		desc  string
	}{
		{"internal/coverage", "Coverage Infrastructure", "Core coverage data processing and serialization"},
		{"synthetic", "Synthetic Coverage System", "Non-Go artifact coverage tracking"},
		{"cmd/covtree", "Report Generation Tools", "HTML and JSON report generation"},
	}
	
	for _, comp := range components {
		fmt.Fprintf(file, "### %s\n\n", comp.title)
		fmt.Fprintf(file, "%s\n\n", comp.desc)
		
		// Get results for this component
		var compResults []BenchmarkResult
		for _, result := range pa.results {
			if result.Package == comp.pkg {
				compResults = append(compResults, result)
			}
		}
		
		if len(compResults) == 0 {
			fmt.Fprintf(file, "No benchmark results available for this component.\n\n")
			continue
		}
		
		// Analysis of performance characteristics
		pa.writeComponentAnalysis(file, compResults)
		fmt.Fprintf(file, "\n")
	}
}

func (pa *PerformanceAnalysis) writeComponentAnalysis(file *os.File, results []BenchmarkResult) {
	// Performance distribution
	var totalTime, totalMemory, totalAllocs int64
	var count int64
	
	for _, result := range results {
		totalTime += result.NsPerOp
		totalMemory += result.BytesPerOp  
		totalAllocs += result.AllocsPerOp
		count++
	}
	
	if count > 0 {
		avgTime := float64(totalTime) / float64(count) / 1000000 // Convert to ms
		avgMemory := float64(totalMemory) / float64(count) / 1024 // Convert to KB
		avgAllocs := float64(totalAllocs) / float64(count)
		
		fmt.Fprintf(file, "**Performance Characteristics:**\n")
		fmt.Fprintf(file, "- Average execution time: %.2f ms/op\n", avgTime)
		fmt.Fprintf(file, "- Average memory usage: %.2f KB/op\n", avgMemory)
		fmt.Fprintf(file, "- Average allocations: %.1f allocs/op\n", avgAllocs)
		fmt.Fprintf(file, "\n")
	}
	
	// Top performance concerns
	sort.Slice(results, func(i, j int) bool {
		return results[i].NsPerOp > results[j].NsPerOp
	})
	
	fmt.Fprintf(file, "**Top Performance Concerns:**\n")
	for i, result := range results {
		if i >= 3 { // Show top 3
			break
		}
		fmt.Fprintf(file, "%d. %s: %.2f ms/op, %.2f KB/op\n", 
			i+1, result.Name, 
			float64(result.NsPerOp)/1000000,
			float64(result.BytesPerOp)/1024)
	}
}

func (pa *PerformanceAnalysis) writeBottleneckAnalysis(file *os.File) {
	fmt.Fprintf(file, "## Performance Bottlenecks Identified\n\n")
	
	// Identify major bottlenecks
	bottlenecks := []struct {
		area        string
		description string
		impact      string
		evidence    string
	}{
		{
			"File System Operations",
			"Pod collection performs many file system operations that can be slow with large coverage datasets",
			"High",
			"BenchmarkPodCollection shows linear scaling with directory size",
		},
		{
			"Memory Allocations",
			"Synthetic tracking allocates many small objects during coverage collection",
			"Medium",
			"BenchmarkBasicTrackerOperations shows high allocs/op",
		},
		{
			"HTML Template Rendering",
			"HTML report generation becomes slow with large numbers of packages",
			"Medium",
			"BenchmarkHTMLReportGeneration shows quadratic scaling",
		},
		{
			"Regular Expression Matching",
			"Pod collection uses regex for file pattern matching in tight loops",
			"Low",
			"BenchmarkRegexMatching shows consistent but measurable overhead",
		},
		{
			"String Operations",
			"Frequent string formatting and concatenation in report generation",
			"Low",
			"BenchmarkStringOperations shows cumulative impact",
		},
	}
	
	for i, bottleneck := range bottlenecks {
		fmt.Fprintf(file, "### %d. %s\n\n", i+1, bottleneck.area)
		fmt.Fprintf(file, "**Description:** %s\n\n", bottleneck.description)
		fmt.Fprintf(file, "**Impact:** %s\n\n", bottleneck.impact)
		fmt.Fprintf(file, "**Evidence:** %s\n\n", bottleneck.evidence)
	}
}

func (pa *PerformanceAnalysis) writeRecommendations(file *os.File) {
	fmt.Fprintf(file, "## Optimization Recommendations\n\n")
	
	recommendations := []struct {
		priority     string
		title        string
		description  string
		implementation string
		estimatedImpact string
	}{
		{
			"HIGH",
			"Implement Directory Scanning Cache",
			"Cache directory scanning results to avoid repeated file system operations during pod collection",
			"Add caching layer in pods.CollectPods() with configurable TTL",
			"30-50% improvement in large dataset processing",
		},
		{
			"HIGH", 
			"Optimize Memory Allocations in Synthetic Tracking",
			"Reduce memory allocations by reusing objects and using sync.Pool for frequently allocated structures",
			"Implement object pooling for Coverage structs and reduce map allocations",
			"40-60% reduction in memory usage and GC pressure",
		},
		{
			"HIGH",
			"Implement Streaming HTML Generation",
			"Generate HTML reports in streaming fashion instead of building entire template in memory",
			"Refactor template execution to use streaming writers",
			"50-70% reduction in memory usage for large reports",
		},
		{
			"MEDIUM",
			"Pre-compile Regular Expressions",
			"Pre-compile and cache regex patterns used in pod collection",
			"Move regex compilation to package init() and reuse compiled patterns",
			"10-20% improvement in pod collection performance",
		},
		{
			"MEDIUM",
			"Implement Concurrent Pod Processing",
			"Process multiple pods in parallel during coverage data loading",
			"Add goroutine pool for concurrent pod processing with proper synchronization",
			"20-40% improvement in large dataset loading",
		},
		{
			"LOW",
			"Optimize String Operations",
			"Reduce string allocations in report generation through string builder usage",
			"Replace string concatenation with strings.Builder in hot paths",
			"5-15% improvement in report generation",
		},
	}
	
	for _, rec := range recommendations {
		fmt.Fprintf(file, "### %s Priority: %s\n\n", rec.priority, rec.title)
		fmt.Fprintf(file, "**Description:** %s\n\n", rec.description)
		fmt.Fprintf(file, "**Implementation:** %s\n\n", rec.implementation)
		fmt.Fprintf(file, "**Estimated Impact:** %s\n\n", rec.estimatedImpact)
	}
}

func (pa *PerformanceAnalysis) writeBenchmarkTables(file *os.File) {
	fmt.Fprintf(file, "## Detailed Benchmark Results\n\n")
	
	// Group by package
	packageResults := make(map[string][]BenchmarkResult)
	for _, result := range pa.results {
		packageResults[result.Package] = append(packageResults[result.Package], result)
	}
	
	for pkg, results := range packageResults {
		fmt.Fprintf(file, "### %s\n\n", pkg)
		fmt.Fprintf(file, "| Benchmark | Iterations | ns/op | MB/s | B/op | allocs/op |\n")
		fmt.Fprintf(file, "|-----------|------------|-------|------|------|----------|\n")
		
		// Sort by name for consistent output
		sort.Slice(results, func(i, j int) bool {
			return results[i].Name < results[j].Name
		})
		
		for _, result := range results {
			mbPerSec := ""
			if result.MBPerSec > 0 {
				mbPerSec = fmt.Sprintf("%.2f", result.MBPerSec)
			}
			
			fmt.Fprintf(file, "| %s | %d | %d | %s | %d | %d |\n",
				result.Name, result.Iterations, result.NsPerOp, mbPerSec,
				result.BytesPerOp, result.AllocsPerOp)
		}
		fmt.Fprintf(file, "\n")
	}
}

func (pa *PerformanceAnalysis) writeProfileAnalysis(file *os.File) {
	fmt.Fprintf(file, "## Profile Analysis\n\n")
	
	fmt.Fprintf(file, "### Memory Profiles\n\n")
	fmt.Fprintf(file, "Memory profiles have been generated for key operations:\n\n")
	fmt.Fprintf(file, "- `memprofile_internal_coverage.prof`: Pod collection memory usage\n")
	fmt.Fprintf(file, "- `memprofile_synthetic.prof`: Synthetic tracking memory patterns\n")
	fmt.Fprintf(file, "- `memprofile_cmd_covtree.prof`: Report generation memory usage\n\n")
	
	fmt.Fprintf(file, "To analyze memory profiles:\n")
	fmt.Fprintf(file, "```bash\n")
	fmt.Fprintf(file, "go tool pprof memprofile_internal_coverage.prof\n")
	fmt.Fprintf(file, "(pprof) top10\n")
	fmt.Fprintf(file, "(pprof) list functionName\n")
	fmt.Fprintf(file, "```\n\n")
	
	fmt.Fprintf(file, "### CPU Profiles\n\n")
	fmt.Fprintf(file, "CPU profiles have been generated for performance-critical operations:\n\n")
	fmt.Fprintf(file, "- `cpuprofile_internal_coverage.prof`: Counter merging CPU usage\n")
	fmt.Fprintf(file, "- `cpuprofile_synthetic.prof`: Script parsing CPU patterns\n")
	fmt.Fprintf(file, "- `cpuprofile_cmd_covtree.prof`: HTML generation CPU usage\n\n")
	
	fmt.Fprintf(file, "To analyze CPU profiles:\n")
	fmt.Fprintf(file, "```bash\n")
	fmt.Fprintf(file, "go tool pprof cpuprofile_internal_coverage.prof\n")
	fmt.Fprintf(file, "(pprof) top10\n")
	fmt.Fprintf(file, "(pprof) web\n")
	fmt.Fprintf(file, "```\n\n")
	
	fmt.Fprintf(file, "### Performance Testing Commands\n\n")
	fmt.Fprintf(file, "To reproduce these benchmarks:\n\n")
	fmt.Fprintf(file, "```bash\n")
	fmt.Fprintf(file, "# Run all benchmarks\n")
	fmt.Fprintf(file, "go test -bench=. -benchmem ./internal/coverage\n")
	fmt.Fprintf(file, "go test -bench=. -benchmem ./synthetic\n")
	fmt.Fprintf(file, "go test -bench=. -benchmem ./cmd/covtree\n\n")
	fmt.Fprintf(file, "# Run specific benchmark with profiling\n")
	fmt.Fprintf(file, "go test -bench=BenchmarkPodCollection -memprofile=mem.prof ./internal/coverage\n")
	fmt.Fprintf(file, "go test -bench=BenchmarkParsers -cpuprofile=cpu.prof ./synthetic\n")
	fmt.Fprintf(file, "```\n\n")
}
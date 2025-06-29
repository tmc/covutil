// Copyright 2024 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package coverage_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/tmc/covutil/internal/coverage"
	"github.com/tmc/covutil/internal/coverage/cmerge"
	"github.com/tmc/covutil/internal/coverage/pods"
)

// BenchmarkPodCollection benchmarks the performance of collecting pods from directories
func BenchmarkPodCollection(b *testing.B) {
	sizes := []struct {
		name      string
		numDirs   int
		filesPerDir int
	}{
		{"Small", 5, 10},
		{"Medium", 20, 50},
		{"Large", 100, 100},
		{"XLarge", 500, 200},
	}

	for _, size := range sizes {
		b.Run(size.name, func(b *testing.B) {
			// Create temporary directory structure
			tempDir := createTempCoverageStructure(b, size.numDirs, size.filesPerDir)
			defer os.RemoveAll(tempDir)

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				dirs := []string{tempDir}
				_, err := pods.CollectPods(dirs, false)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkPodCollectionMemory measures memory usage during pod collection
func BenchmarkPodCollectionMemory(b *testing.B) {
	tempDir := createTempCoverageStructure(b, 100, 100)
	defer os.RemoveAll(tempDir)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		dirs := []string{tempDir}
		pods, err := pods.CollectPods(dirs, false)
		if err != nil {
			b.Fatal(err)
		}
		// Force use of pods to prevent optimization
		_ = len(pods)
	}
}

// BenchmarkCounterMerging benchmarks the performance of counter merging operations
func BenchmarkCounterMerging(b *testing.B) {
	sizes := []int{100, 1000, 10000, 100000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("Size_%d", size), func(b *testing.B) {
			// Create test data
			dst := make([]uint32, size)
			src := make([]uint32, size)
			
			// Fill with random data
			rand.Seed(time.Now().UnixNano())
			for i := 0; i < size; i++ {
				dst[i] = rand.Uint32() % 1000
				src[i] = rand.Uint32() % 1000
			}

			merger := &cmerge.Merger{}
			merger.SetModeAndGranularity("test", coverage.CtrModeCount, coverage.CtrGranularityPerBlock)

			b.ResetTimer()
			b.ReportAllocs()

			for i := 0; i < b.N; i++ {
				// Create copies for each iteration
				dstCopy := make([]uint32, size)
				srcCopy := make([]uint32, size)
				copy(dstCopy, dst)
				copy(srcCopy, src)

				_, _ = merger.MergeCounters(dstCopy, srcCopy)
			}
		})
	}
}

// BenchmarkMetaDataOperations benchmarks metadata operations (simplified)
func BenchmarkMetaDataOperations(b *testing.B) {
	// Simplified test without encoder/decoder dependencies
	metaFile := "test_metadata"
	
	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Simulate metadata file processing
		data := fmt.Sprintf("%s_%d", metaFile, i)
		_ = len(data)
	}
}

// BenchmarkSaturatingAdd benchmarks the saturating addition operation
func BenchmarkSaturatingAdd(b *testing.B) {
	testCases := []struct {
		name string
		dst  uint32
		src  uint32
	}{
		{"Small", 100, 200},
		{"Medium", 50000, 75000},
		{"Large", 2000000000, 1000000000},
		{"Overflow", 4000000000, 1000000000},
	}

	for _, tc := range testCases {
		b.Run(tc.name, func(b *testing.B) {
			for i := 0; i < b.N; i++ {
				_, _ = cmerge.SaturatingAdd(tc.dst, tc.src)
			}
		})
	}
}

// Helper functions

func createTempCoverageStructure(b *testing.B, numDirs, filesPerDir int) string {
	tempDir, err := os.MkdirTemp("", "coverage_bench_")
	if err != nil {
		b.Fatal(err)
	}

	// Create directory structure with coverage files
	for i := 0; i < numDirs; i++ {
		dirPath := filepath.Join(tempDir, fmt.Sprintf("dir_%d", i))
		err := os.MkdirAll(dirPath, 0755)
		if err != nil {
			b.Fatal(err)
		}

		// Create meta file
		metaFile := filepath.Join(dirPath, fmt.Sprintf("%s.%x", coverage.MetaFilePref, i))
		f, err := os.Create(metaFile)
		if err != nil {
			b.Fatal(err)
		}
		f.Close()

		// Create counter files
		for j := 0; j < filesPerDir; j++ {
			counterFile := filepath.Join(dirPath, fmt.Sprintf("%s.%x.%d.%d",
				coverage.CounterFilePref, i, j+1000, time.Now().UnixNano()))
			f, err := os.Create(counterFile)
			if err != nil {
				b.Fatal(err)
			}
			f.Close()
		}
	}

	return tempDir
}

// BenchmarkFileSystemOperations benchmarks file system operations during coverage collection
func BenchmarkFileSystemOperations(b *testing.B) {
	// Create a directory with many files
	tempDir := createTempCoverageStructure(b, 50, 50)
	defer os.RemoveAll(tempDir)

	b.Run("ReadDir", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			_, err := os.ReadDir(tempDir)
			if err != nil {
				b.Fatal(err)
			}
		}
	})

	b.Run("WalkDir", func(b *testing.B) {
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			err := filepath.WalkDir(tempDir, func(path string, d os.DirEntry, err error) error {
				return err
			})
			if err != nil {
				b.Fatal(err)
			}
		}
	})
}

// BenchmarkRegexMatching benchmarks regex pattern matching used in pod collection
func BenchmarkRegexMatching(b *testing.B) {
	metaPattern := fmt.Sprintf(`^%s\.(\S+)$`, coverage.MetaFilePref)
	counterPattern := fmt.Sprintf(coverage.CounterFileRegexp, coverage.CounterFilePref)

	testFiles := []string{
		"covmeta.1234567890abcdef",
		"covcounters.1234567890abcdef.12345.1234567890123456789",
		"regular_file.txt",
		"another_file.go",
		"covmeta.fedcba0987654321",
		"covcounters.fedcba0987654321.54321.9876543210987654321",
	}

	b.Run("MetaPattern", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			for _, file := range testFiles {
				_, _ = filepath.Match(metaPattern, file)
			}
		}
	})

	b.Run("CounterPattern", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			for _, file := range testFiles {
				_, _ = filepath.Match(counterPattern, file)
			}
		}
	})
}
package coverage_test

import (
	"fmt"

	"github.com/tmc/covutil/coverage"
)

func ExamplePackageMeta_FunctionKeys() {
	pkg := coverage.PackageMeta{Path: "example.com/p", Functions: []coverage.FuncDesc{
		{FuncName: "init"}, {FuncName: "F"}, {FuncName: "init"},
	}}
	for _, key := range pkg.FunctionKeys() {
		fmt.Println(key.FuncName, key.Instance)
	}
	// Output:
	// init 0
	// F 0
	// init 1
}

func ExampleFuncDesc_NumCounters() {
	fn := coverage.FuncDesc{Units: make([]coverage.CoverableUnit, 2)}
	blocks, _ := fn.NumCounters(coverage.GranularityBlock)
	functions, _ := fn.NumCounters(coverage.GranularityFunc)
	fmt.Println(blocks, functions)
	// Output: 2 1
}

func ExampleMetaFile_ValidateCounters() {
	meta := coverage.MetaFile{Mode: coverage.ModeCount, Granularity: coverage.GranularityBlock,
		Packages: []coverage.PackageMeta{{Path: "example.com/p", Functions: []coverage.FuncDesc{
			{FuncName: "F", Units: make([]coverage.CoverableUnit, 1)},
		}}},
	}
	key := meta.Packages[0].FunctionKeys()[0]
	fmt.Println(meta.ValidateCounters(map[coverage.PkgFuncKey][]uint32{key: {3}}))
	// Output: <nil>
}

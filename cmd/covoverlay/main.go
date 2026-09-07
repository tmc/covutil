// Covoverlay generates a Go build overlay for runtime coverage in tests.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

func main() {
	goroot := flag.String("goroot", runtime.GOROOT(), "GOROOT of the toolchain that will use the overlay")
	out := flag.String("o", "", "output directory (required)")
	flag.Parse()
	if *out == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: covoverlay -o directory [-goroot directory]")
		os.Exit(2)
	}
	path, err := generate(*goroot, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "covoverlay:", err)
		os.Exit(1)
	}
	fmt.Println(path)
}

func generate(goroot, out string) (string, error) {
	goroot, err := filepath.Abs(goroot)
	if err != nil {
		return "", err
	}
	out, err = filepath.Abs(out)
	if err != nil {
		return "", err
	}
	// Resolve existing symlinks before checking the destination, including when
	// the requested output directory has not been created yet.
	realRoot, err := filepath.EvalSymlinks(goroot)
	if err != nil {
		return "", err
	}
	realOut, err := resolveOutput(out)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, realOut)
	if err != nil {
		return "", err
	}
	if rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("output directory must be outside GOROOT")
	}
	for _, name := range []string{"coverage.go", "runtime.go", "testing.go", "overlay.json"} {
		info, err := os.Lstat(filepath.Join(realOut, name))
		if err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err == nil && !info.Mode().IsRegular() {
			return "", fmt.Errorf("output %s is not a regular file", name)
		}
	}
	source := filepath.Join(goroot, "src", "runtime", "coverage", "coverage.go")
	data, err := os.ReadFile(source)
	if err != nil {
		return "", fmt.Errorf("read runtime coverage: %w", err)
	}
	modified, err := initializeTests(data)
	if err != nil {
		return "", err
	}
	files := []struct {
		target, name string
		data         []byte
	}{
		{source, "coverage.go", modified},
		{filepath.Join(goroot, "src", "runtime", "coverage", "covutil.go"), "runtime.go", []byte(runtimeHelpers)},
		{filepath.Join(goroot, "src", "testing", "covutil.go"), "testing.go", []byte(testingHelpers)},
	}
	for i := range files {
		// Never shadow an upstream addition with our helper file.
		if i > 0 {
			if _, err := os.Stat(files[i].target); err == nil || !os.IsNotExist(err) {
				return "", fmt.Errorf("overlay target already exists or is inaccessible: %s", files[i].target)
			}
		}
		files[i].data, err = format.Source(files[i].data)
		if err != nil {
			return "", fmt.Errorf("format %s: %w", files[i].name, err)
		}
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return "", err
	}
	config := struct{ Replace map[string]string }{make(map[string]string)}
	for _, file := range files {
		path := filepath.Join(out, file.name)
		if err := os.WriteFile(path, file.data, 0644); err != nil {
			return "", err
		}
		config.Replace[file.target] = path
	}
	data, err = json.MarshalIndent(config, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(out, "overlay.json")
	if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
		return "", err
	}
	return path, nil
}

// resolveOutput resolves symlinks in the existing prefix of an absolute path.
func resolveOutput(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		return resolved, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return "", err
	}
	resolved, err = resolveOutput(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(resolved, filepath.Base(path)), nil
}

// initializeTests changes only the recognized compiler initialization hook.
// Passing false prepares metadata immediately and preserves the runtime's exit
// hook. The ordinary testing package still writes its final coverage report.
func initializeTests(data []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "coverage.go", data, 0)
	if err != nil {
		return nil, err
	}
	if file.Name.Name != "coverage" {
		return nil, fmt.Errorf("unexpected runtime coverage package %s", file.Name.Name)
	}
	imported := false
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err == nil && path == "internal/coverage/cfile" && (imp.Name == nil || imp.Name.Name == "cfile") {
			imported = true
		}
	}
	if !imported {
		return nil, fmt.Errorf("unsupported runtime/coverage initHook imports")
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "initHook" {
			continue
		}
		if fn.Recv != nil || fn.Type.TypeParams != nil || fn.Type.Results != nil ||
			fn.Type.Params == nil || len(fn.Type.Params.List) != 1 || fn.Body == nil || len(fn.Body.List) != 1 {
			break
		}
		param := fn.Type.Params.List[0]
		typ, ok := param.Type.(*ast.Ident)
		if !ok || typ.Name != "bool" || len(param.Names) != 1 || param.Names[0].Name != "istest" {
			break
		}
		stmt, ok := fn.Body.List[0].(*ast.ExprStmt)
		if !ok {
			break
		}
		call, ok := stmt.X.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			break
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "InitHook" {
			break
		}
		pkg, ok := selector.X.(*ast.Ident)
		if !ok || pkg.Name != "cfile" {
			break
		}
		arg, ok := call.Args[0].(*ast.Ident)
		if !ok || arg.Name != "istest" {
			break
		}
		start, end := fset.Position(arg.Pos()).Offset, fset.Position(arg.End()).Offset
		return []byte(string(data[:start]) + "false" + string(data[end:])), nil
	}
	return nil, fmt.Errorf("unsupported runtime/coverage initHook in this toolchain")
}

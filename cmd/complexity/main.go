// Command complexity prints, as JSON, what scripts/check-complexity.mjs needs to judge the
// cognitive complexity of the Go code: the complexity of every function of the module and which
// functions each one refers to. It is a developer tool, not part of the binary. Test files
// are left out. Run it from the repo root.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	if err := run(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "complexity:", err)
		os.Exit(1)
	}
}

func run(stdout io.Writer) error {
	fset := token.NewFileSet()
	packages, err := load(fset)
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(measure(fset, packages))
}

// load parses and type-checks the packages of the module.
func load(fset *token.FileSet) ([]checkedPackage, error) {
	packages, err := listPackages()
	if err != nil {
		return nil, err
	}
	imports := importer.ForCompiler(fset, "gc", exportData(packages))
	var loaded []checkedPackage
	for _, listed := range packages {
		if listed.Module == nil || !listed.Module.Main {
			continue
		}
		checked, err := check(fset, imports, listed)
		if err != nil {
			return nil, err
		}
		loaded = append(loaded, checked)
	}
	return loaded, nil
}

// listedPackage is the part of `go list -json` the tool reads.
type listedPackage struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
	Module     *struct{ Main bool }
}

// listPackages returns the packages of the module and their dependencies, compiled.
func listPackages() ([]listedPackage, error) {
	list := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,Module", "./...")
	list.Stderr = os.Stderr
	output, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w", err)
	}
	var packages []listedPackage
	decoder := json.NewDecoder(bytes.NewReader(output))
	for {
		var listed listedPackage
		err := decoder.Decode(&listed)
		if errors.Is(err, io.EOF) {
			return packages, nil
		}
		if err != nil {
			return nil, fmt.Errorf("go list output: %w", err)
		}
		packages = append(packages, listed)
	}
}

// exportData opens the compiled type information of a dependency.
func exportData(packages []listedPackage) importer.Lookup {
	files := make(map[string]string, len(packages))
	for _, listed := range packages {
		files[listed.ImportPath] = listed.Export
	}
	return func(path string) (io.ReadCloser, error) { return os.Open(files[path]) }
}

func check(fset *token.FileSet, imports types.Importer, listed listedPackage) (checkedPackage, error) {
	checked := checkedPackage{
		info: &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}},
	}
	for _, name := range listed.GoFiles {
		file, err := parser.ParseFile(fset, filepath.Join(listed.Dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return checkedPackage{}, fmt.Errorf("parse: %w", err)
		}
		checked.files = append(checked.files, file)
	}
	config := types.Config{Importer: imports}
	if _, err := config.Check(listed.ImportPath, fset, checked.files, checked.info); err != nil {
		return checkedPackage{}, fmt.Errorf("type-check: %w", err)
	}
	return checked, nil
}

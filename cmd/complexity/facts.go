package main

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"slices"
)

type facts struct {
	Functions []function `json:"functions"`
	// Outside lists the references made outside any function (package variables).
	Outside []outsideReference `json:"outside"`
	// Methods called through an interface: one with such a name may have callers nobody can see.
	Dynamic []string `json:"dynamic"`
}

type function struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Line int    `json:"line"`
	// Cognitive complexity, closures included, without the point for recursion (a self reference shows it).
	Own int `json:"own"`
	// Nestable counts the structures that cost one more for each level they are nested in.
	Nestable   int         `json:"nestable"`
	Width      int         `json:"width"`
	References []reference `json:"references"`
}

type reference struct {
	To      string `json:"to"`
	Nesting int    `json:"nesting"`
}

type outsideReference struct {
	To   string `json:"to"`
	Path string `json:"path"`
}

type checkedPackage struct {
	files []*ast.File
	info  *types.Info
}

func measure(fset *token.FileSet, packages []checkedPackage) facts {
	measured := facts{Functions: []function{}, Outside: []outsideReference{}}
	dynamic := map[string]bool{}
	for _, checked := range packages {
		maps.Copy(dynamic, interfaceMethods(checked.info))
		for declaration := range declarations(checked.files) {
			at := fset.Position(declaration.Pos())
			if declared, ok := declaration.(*ast.FuncDecl); ok {
				f := measureFunction(checked.info, declared)
				f.Path, f.Line = at.Filename, at.Line
				measured.Functions = append(measured.Functions, f)
				continue
			}
			for _, used := range measureNode(checked.info, declaration).references {
				measured.Outside = append(measured.Outside, outsideReference{To: used.To, Path: at.Filename})
			}
		}
	}
	measured.Dynamic = slices.Sorted(maps.Keys(dynamic))
	return measured
}

func declarations(files []*ast.File) func(yield func(ast.Decl) bool) {
	return func(yield func(ast.Decl) bool) {
		for _, file := range files {
			for _, declaration := range file.Decls {
				if !yield(declaration) {
					return
				}
			}
		}
	}
}

func measureFunction(info *types.Info, declared *ast.FuncDecl) function {
	f := function{ID: declared.Name.Name, Name: declared.Name.Name, References: []reference{}}
	// init functions define no object, so nothing can refer to them.
	if object, ok := info.Defs[declared.Name].(*types.Func); ok {
		f.ID, f.Name = object.FullName(), displayName(object)
		f.Width = width(info, declared, object)
	}
	if declared.Body != nil {
		m := measureNode(info, declared.Body)
		f.Own, f.Nestable, f.References = m.own, m.nestable, m.references
	}
	return f
}

func interfaceMethods(info *types.Info) map[string]bool {
	names := map[string]bool{}
	for _, used := range info.Uses {
		if method, ok := used.(*types.Func); ok && isInterfaceMethod(method) {
			names[method.Name()] = true
		}
	}
	return names
}

func isInterfaceMethod(f *types.Func) bool {
	receiver := f.Signature().Recv()
	return receiver != nil && types.IsInterface(receiver.Type())
}

func displayName(object *types.Func) string {
	receiver := object.Signature().Recv()
	if receiver == nil {
		return object.Name()
	}
	if named, ok := pointee(receiver.Type()).(*types.Named); ok {
		return named.Obj().Name() + "." + object.Name()
	}
	return object.Name()
}

func pointee(t types.Type) types.Type {
	if pointer, ok := t.(*types.Pointer); ok {
		return pointer.Elem()
	}
	return t
}

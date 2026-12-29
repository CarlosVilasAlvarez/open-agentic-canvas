package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"testing"
)

// measureSource measures one file, without loading other packages.
func measureSource(t *testing.T, source string) facts {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "a.go", "package a\n"+source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	config := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	if _, err := config.Check("a", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	return measure(fset, []checkedPackage{{files: []*ast.File{file}, info: info}})
}

func find(t *testing.T, measured facts, name string) function {
	t.Helper()
	index := slices.IndexFunc(measured.Functions, func(f function) bool { return f.Name == name })
	if index < 0 {
		t.Fatalf("no function %s", name)
	}
	return measured.Functions[index]
}

func TestComplexity(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       int
	}{
		{"no structure", `b()`, 0},
		{"if else", `if a { b() } else { b() }`, 2},
		{"else if chain", `if a { b() } else if c { b() } else { b() }`, 3},
		{"nested if", `if a { if c { b() } }`, 3},
		{"loops", `for a { for range 3 { b() } }`, 3},
		{"switch counts once", `switch { case a: b(); case c: b() }`, 1},
		{"type switch", `switch any(a).(type) { case int: if c { b() } }`, 3},
		{"select", `select { default: if c { b() } }`, 3},
		{"labelled jump", `x: for { continue x }`, 2},
		{"same operator", `_ = a && c && a`, 1},
		{"mixed operators", `_ = a && c || a`, 2},
		{"closure goes one level deeper", `func() { if a { b() } }()`, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			measured := measureSource(t, "func b() {}\nfunc f(a, c bool) { "+c.body+" }")
			if got := find(t, measured, "f").Own; got != c.want {
				t.Errorf("complexity = %d, want %d", got, c.want)
			}
		})
	}
}

func TestReferences(t *testing.T) {
	measured := measureSource(t, `
type runner interface{ Run() }
type T[V any] struct{}
func (T[V]) do() {}
func helper() {}
func listed() {}
var table = []func(){listed}
func f(r runner, v T[int]) {
	helper()
	if r != nil { v.do(); r.Run() }
}`)

	want := []reference{{To: "a.helper", Nesting: 0}, {To: "(a.T[V]).do", Nesting: 1}}
	if got := find(t, measured, "f").References; !slices.Equal(got, want) {
		t.Errorf("references = %v, want %v", got, want)
	}
	if want := []outsideReference{{To: "a.listed", Path: "a.go"}}; !slices.Equal(measured.Outside, want) {
		t.Errorf("outside = %v, want %v", measured.Outside, want)
	}
	if want := []string{"Run"}; !slices.Equal(measured.Dynamic, want) {
		t.Errorf("dynamic = %v, want %v", measured.Dynamic, want)
	}
}

func TestWidth(t *testing.T) {
	for _, c := range []struct {
		name, source string
		want         int
	}{
		{"parameters and results", `func f(a, b int) (int, error) { return a, nil }`, 3},
		{"context and error are free", "import \"context\"\nfunc f(ctx context.Context) error { return nil }", 0},
		{"exported struct", "type S struct{ A, B int }\nfunc f(s S) { _, _ = s.A, s.B }", 1},
		{"private struct", "type s struct{ a, b, c int }\nfunc f(v *s) { v.a, v.b = v.b, v.a }", 2},
		{"unused private struct", "type s struct{ a int }\nfunc f(v s) {}", 1},
		{"private receiver", "type s struct{ a, b int }\nfunc (v *s) f(x int) { v.a, v.b = x, x }", 3},
		{"exported receiver", "type S struct{ a, b int }\nfunc (v *S) f(x int) { v.a, v.b = x, x }", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			measured := measureSource(t, c.source)
			if got := measured.Functions[0].Width; got != c.want {
				t.Errorf("width = %d, want %d", got, c.want)
			}
		})
	}
}

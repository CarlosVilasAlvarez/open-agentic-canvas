package main

import (
	"slices"
	"strings"
	"testing"
)

// shapesOf returns the shapes of the tokens of each function of source, by name.
func shapesOf(t *testing.T, source string) map[string]string {
	t.Helper()
	file, err := tokenize("a.go", []byte("package a\n"+source))
	if err != nil {
		t.Fatal(err)
	}
	shapes := map[string]string{}
	for _, fn := range file.Functions {
		var line []string
		for _, at := range fn.Tokens {
			line = append(line, at.Shape)
		}
		shapes[fn.Name] = strings.Join(line, " ")
	}
	return shapes
}

func TestNamesLiteralsAndCommentsDoNotChangeTheShape(t *testing.T) {
	shapes := shapesOf(t, `
func first() { total := 1; print(total, "a") }
func second() {
	// Another comment.
	sum := 2
	show(sum, "b")
}`)

	if shapes["first"] == "" || shapes["first"] != shapes["second"] {
		t.Errorf("shapes differ: %q and %q", shapes["first"], shapes["second"])
	}
}

func TestTokensKeepTheNameAndTheLine(t *testing.T) {
	file, err := tokenize("a.go", []byte("package a\n\nfunc f() {\n\tx := 1\n\tg(x)\n}\n"))
	if err != nil {
		t.Fatal(err)
	}
	tokens := file.Functions[0].Tokens

	at := slices.IndexFunc(tokens, func(at functionToken) bool { return at.Name == "g" })

	if at < 0 || tokens[at].Line != 5 || tokens[at].Shape != nameShape {
		t.Errorf("tokens = %+v", tokens)
	}
}

func TestRawStringsAreComparedWordByWord(t *testing.T) {
	shapes := shapesOf(t, "func f() { a := `select id from users where id = $1`; run(a) }")

	if !strings.Contains(shapes["f"], "select id from users where id = $ 1") {
		t.Errorf("shape = %q", shapes["f"])
	}
}

func TestFunctionsThatOnlyDelegateAreLeftOut(t *testing.T) {
	shapes := shapesOf(t, `
func getter() int { return x.id }
func call() { run(1) }
func empty() {}
func closure() { run(func() { a(); b() }) }
func logic() { a(); b() }`)

	names := make([]string, 0, len(shapes))
	for name := range shapes {
		names = append(names, name)
	}
	slices.Sort(names)

	if !slices.Equal(names, []string{"closure", "logic"}) {
		t.Errorf("functions = %v", names)
	}
}

func TestPlainFieldsAreLeftOutAndComputedOnesAreNot(t *testing.T) {
	shapes := shapesOf(t, `
func plain() { a(); b(T{X: y, Z: w.ID(), V: &v}) }
func computed() { a(); b(T{X: f(y)}) }`)

	if want := "func name ( ) { name ( ) name ( name { } ) }"; shapes["plain"] != want {
		t.Errorf("plain = %q, want %q", shapes["plain"], want)
	}
	if !strings.Contains(shapes["computed"], "name : name ( name )") {
		t.Errorf("computed = %q", shapes["computed"])
	}
}

func TestInvalidSourceIsAnError(t *testing.T) {
	if _, err := tokenize("a.go", []byte("package a\nfunc {")); err == nil {
		t.Error("no error")
	}
}

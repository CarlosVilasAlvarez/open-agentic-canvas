//go:build integration

package server_test

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// design is every file of the design by its path, without what the server keeps for itself.
func (p *project) design() map[string]string {
	p.t.Helper()
	files := map[string]string{}
	root := os.DirFS(filepath.Join(p.root, "design"))
	err := fs.WalkDir(root, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			if path == ".oac" {
				return fs.SkipDir
			}
			return err
		}
		data, err := fs.ReadFile(root, path)
		files[path] = string(data)
		return err
	})
	if err != nil {
		p.t.Fatal(err)
	}
	return files
}

func (p *project) boards() []string {
	p.t.Helper()
	var names []string
	for path := range p.design() {
		if name, ok := strings.CutPrefix(path, "boards/"); ok {
			names = append(names, strings.TrimSuffix(name, ".html"))
		}
	}
	slices.Sort(names)
	return names
}

func TestVariants_areMadeChosenByThePersonKeptAndUndone(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>Plain</h1></main>", "--size", "phone")
	out := p.ok("variants", "cart", "Calm", "Bold")
	for _, want := range []string{"cart-b", "cart-c", "show cart-variants", "notes"} {
		if !strings.Contains(out, want) {
			t.Errorf("variants does not say %q:\n%s", want, out)
		}
	}
	p.ok("write", "cart-b", "<main><h1>Calm</h1></main>")
	p.ok("write", "cart-c", "<main><h1>Bold</h1></main>")
	url := p.url()
	if got := do(t, "GET", url+"/view/canvas", "", nil); !strings.Contains(got.body, `"choose":true`) {
		t.Errorf("the viewer is not asked to choose: %s", got.body)
	}
	if got := do(t, "GET", url+"/compare/cart-variants", "", nil); got.status != 200 || !strings.Contains(got.body, "compare.js") {
		t.Errorf("compare: %d %.200s", got.status, got.body)
	}

	said(t, url, `{"kind":"choice","frame":"cart-b"}`)
	said(t, url, `{"kind":"choice","frame":"cart-c"}`)
	if all := seenByThePerson(t, url); len(all) != 1 || all[0].Frame != "cart-c" || all[0].Section != "cart-variants" {
		t.Fatalf("the last choice is the one: %+v", all)
	}
	if out := p.ok("notes"); !strings.Contains(out, `cart-c: chooses it among those of section cart-variants. Keep it with variants {"keep":"cart-c"}`) {
		t.Fatalf("notes: %s", out)
	}

	choice := strconv.Itoa(seenByThePerson(t, url)[0].ID)
	before := p.design()
	p.ok("variants", "--keep", "cart-c")
	if got := p.boards(); !slices.Equal(got, []string{"cart"}) {
		t.Errorf("boards: %q", got)
	}
	kept := p.design()
	if !strings.Contains(kept["boards/cart.html"], "Bold") || strings.Contains(kept["canvas.json"], "cart-variants") {
		t.Errorf("kept: %q\n%s", kept["boards/cart.html"], kept["canvas.json"])
	}
	p.ok("notes", "--done", choice, "--reply", "Kept the bold one")

	p.ok("undo")
	if after := p.design(); !maps.Equal(after, before) {
		t.Errorf("undo did not bring everything back:\n%q\nwant\n%q", after, before)
	}
	if got := p.boards(); !slices.Equal(got, []string{"cart", "cart-b", "cart-c"}) {
		t.Errorf("boards: %q", got)
	}
	// The design went back; what was said and answered did not.
	if all := seenByThePerson(t, url); len(all) != 1 || !all[0].Done {
		t.Errorf("%+v", all)
	}
}

func TestVariants_refusesWhatItCannotDo(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>Plain</h1></main>", "--size", "phone")
	url := p.url()
	for _, test := range []struct {
		body   string
		status int
		code   string
	}{
		{`{}`, 400, "variants.input"},
		{`{"target":"cart"}`, 400, "variants.input"},
		{`{"target":"nope","labels":["a"]}`, 404, "target.missing"},
		{`{"keep":"cart"}`, 404, "variants.input"},
	} {
		got := do(t, "POST", url+"/api/variants", test.body, p.authorised(asJSON))
		if got.status != test.status || !strings.Contains(got.body, test.code) {
			t.Errorf("%s: %d %s", test.body, got.status, got.body)
		}
	}
}

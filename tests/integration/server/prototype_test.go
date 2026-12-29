//go:build integration

package server_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestExport_ofAPrototypeCarriesThePlayerOfTheBinary(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>Your basket</h1><p>Pictures go in assets/... and never in assets/a//b</p></main>", "--size", "phone")
	out := p.ok("export", "prototype", "cart")
	data, err := os.ReadFile(filepath.Join(p.root, "exports", "cart.html"))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	page := string(data)
	for _, want := range []string{"Your basket", `id="stage"`, `id="oac-shared"`, "#device"} {
		if !strings.Contains(page, want) {
			t.Errorf("the file has no %s", want)
		}
	}
	for _, unwanted := range []string{`src="/_oac/`, `href="/_oac/`} {
		if strings.Contains(page, unwanted) {
			t.Errorf("the file asks the server for something: %s", unwanted)
		}
	}
}

func TestPlay_flowsAtTheSameTimeDoNotWaitForEachOtherForever(t *testing.T) {
	p := newProject(t)
	for _, name := range []string{"one", "two", "three"} {
		p.write("boards/"+name+".html", "<main>"+name+"</main>")
	}
	p.write("flows/f.json", `{"start":"one","steps":[{"wait":200},{"go":"two"},{"wait":200},{"go":"three"},{"expect":"three"}]}`)
	p.url()
	var all sync.WaitGroup
	for range 5 {
		all.Go(func() {
			if out, errs, exit := p.run("", "play", "f"); exit != 0 {
				t.Errorf("exit %d: %s%s", exit, out, errs)
			}
		})
	}
	all.Wait()
}

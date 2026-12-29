package delivering_test

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
)

func TestImport_copiesAPageWithItsFiles(t *testing.T) {
	f := open(t, shop)
	f.answers["oacCapture.page()"] = map[string]any{
		"html": `<div class="oac-page" data-id="page"><img src="oac-asset-0."><img src="oac-asset-1."><img src="oac-asset-2."></div>`,
		"css":  ".oac-page{margin:0}", "imports": []string{"https://fonts.test/f.css"}, "title": "Home page",
		"assets": []map[string]string{
			{"token": "oac-asset-0.", "url": "data:image/png;base64,aGk="},
			{"token": "oac-asset-1.", "url": "data:image/png;base64,aGk="},
			{"token": "oac-asset-2.", "url": "https://gone.test/x.png"},
		},
	}
	out, err := f.service.Import(t.Context(), delivering.ImportInput{From: "http://site.test/", As: "home"})
	if err != nil {
		t.Fatal(err)
	}
	board := f.file("boards/home.html")
	for _, want := range []string{`@import url("https://fonts.test/f.css");`, `src="assets/home/image.png"`, `src="assets/home/image-2.png"`, `src="https://gone.test/x.png"`} {
		if !strings.Contains(board, want) {
			t.Errorf("misses %s in\n%s", want, board)
		}
	}
	if out.Assets != 2 || len(out.Notes) != 1 || !strings.Contains(f.file("canvas.json"), `"Home page"`) {
		t.Error(out.Text())
	}
}

func TestImport_refusesWhatItCannot(t *testing.T) {
	f := open(t, shop)
	for _, in := range []delivering.ImportInput{
		{As: "x"}, {From: "ftp://a", As: "x"}, {From: "http://a", As: "Not A Name"},
	} {
		_, err := f.service.Import(t.Context(), in)
		wantFault(t, err, "import.page")
	}
	f.browser.Failure = errors.New("no answer")
	_, err := f.service.Import(t.Context(), delivering.ImportInput{From: "http://a", As: "x"})
	wantFault(t, err, "import.page")
}

func TestImport_replacesABoardOnlyWhenAsked(t *testing.T) {
	f := open(t, shop)
	f.project.files["p.html"] = "<main>new</main>"
	_, err := f.service.Import(t.Context(), delivering.ImportInput{From: "p.html", As: "done"})
	wantFault(t, err, "import.exists")
	if _, err = f.service.Import(t.Context(), delivering.ImportInput{From: "p.html", As: "done", Overwrite: true}); err != nil {
		t.Fatal(err)
	}
}

func TestImport_refusesAPageThatAnswersWithAnError(t *testing.T) {
	f := open(t, shop)
	f.answers["responseStatus"] = 404
	_, err := f.service.Import(t.Context(), delivering.ImportInput{From: "http://site.test/nope", As: "x"})
	wantFault(t, err, "import.page")
	if !strings.Contains(err.Error(), "404") {
		t.Error(err)
	}
}

func TestImport_copiesOnlyMediaNextToTheFile(t *testing.T) {
	f := open(t, shop)
	f.project.files["site/page.html"] = "<!doctype html><div>x</div>"
	refused := []string{"../secret.png", ".env", "a/.git/x.png", "key.pem", ".hidden.png"}
	allowed := []string{"a.png", "img/b.woff2"}
	var assets []map[string]string
	for i, name := range slices.Concat(refused, allowed) {
		f.project.files[path.Join("site", name)] = "data"
		assets = append(assets, map[string]string{"token": fmt.Sprintf("oac-asset-%d.", i), "url": name})
	}
	f.answers["oacCapture.page()"] = map[string]any{"html": "<div>x</div>", "assets": assets}
	out, err := f.service.Import(t.Context(), delivering.ImportInput{From: "site/page.html", As: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Assets != len(allowed) || len(out.Notes) != len(refused) {
		t.Error(out.Text())
	}
}

package delivering_test

import (
	"archive/zip"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/testdoubles"
)

func TestExport_writesSelfContainedPages(t *testing.T) {
	f := open(t, shop)
	out, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "html"})
	if err != nil {
		t.Fatal(err)
	}
	page := f.project.files["exports/cart.html"]
	for _, want := range []string{"<script>runtime</script>", "data:image/svg+xml;base64,", "@font-face{src:url(data:text/css;base64,", `const files={"cart":"cart","done":"done"}`, "connect-src 'none'"} {
		if !strings.Contains(page, want) {
			t.Errorf("misses %s in\n%s", want, page)
		}
	}
	if len(out.Files) != 2 || len(out.Notes) != 0 || !strings.Contains(out.Text(), "exports/done.html") {
		t.Error(out.Text())
	}
}

func TestExport_packsTheDesignAndItsPages(t *testing.T) {
	f := open(t, shop)
	if _, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "zip", Targets: []string{"main"}, Out: "pack/all.zip"}); err != nil {
		t.Fatal(err)
	}
	data := f.project.files["pack/all.zip"]
	archive, err := zip.NewReader(strings.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	if !slices.Contains(names, "design/boards/cart.html") || !slices.Contains(names, "html/done.html") {
		t.Error(names)
	}
}

func TestExport_picturesAndPaper(t *testing.T) {
	f := open(t, shop)
	out, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "jpeg", Targets: []string{"cart"}})
	if err != nil || len(out.Files) != 1 || out.Files[0].Path != "exports/cart.jpg" {
		t.Fatal(out, err)
	}
	out, err = f.service.Export(t.Context(), delivering.ExportInput{Format: "pdf", Out: "all.pdf"})
	if err != nil || len(out.Files) != 3 || len(out.Notes) != 1 {
		t.Fatal("a file that cannot be read is not joined:", out, err)
	}
	joined := delivering.New(delivering.Deps{
		Workspace: f.design, Browser: printing{painted{&testdoubles.Browser{}}}, BaseURL: func() string { return "" },
		Project: f.project,
	})
	out, err = joined.Export(t.Context(), delivering.ExportInput{Format: "pdf", Out: "all.pdf"})
	if err != nil || len(out.Files) != 1 ||
		!strings.Contains(f.project.files["all.pdf"], "/Count 3/") {
		t.Fatal(out, err, f.project.files["all.pdf"])
	}
}

func TestExport_refusesWhatItCannot(t *testing.T) {
	f := open(t, shop)
	for code, in := range map[string]delivering.ExportInput{
		"export.format":   {Format: "gif"},
		"target.missing":  {Format: "png", Targets: []string{"nope"}},
		"deliver.target":  {Format: "png", Targets: []string{"cart/pay"}},
		"deliver.nothing": {Format: "png"},
	} {
		use := f
		if code == "deliver.nothing" {
			use = open(t, nil)
		}
		_, err := use.service.Export(t.Context(), in)
		wantFault(t, err, code)
	}
	_, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "png", Scale: 9})
	wantFault(t, err, "export.format")
}

func TestExport_neverWritesOverWhatIsThereOrInsideTheDesign(t *testing.T) {
	f := open(t, shop)
	f.project.files["index.html"] = "mine"
	for code, out := range map[string]string{"deliver.exists": "index.html", "deliver.out": "design/boards/cart.html"} {
		_, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "html", Targets: []string{"cart"}, Out: out})
		wantFault(t, err, code)
	}
	for _, out := range []string{"design", "./Design/x"} {
		_, err := f.service.Handoff(t.Context(), delivering.HandoffInput{Out: out, Overwrite: true})
		wantFault(t, err, "deliver.out")
	}
	_, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "png", Targets: []string{"cart", "done"}, Out: "index.html"})
	wantFault(t, err, "deliver.out")
	if f.project.files["index.html"] != "mine" || len(f.project.files) != 1 {
		t.Error("something was written")
	}
	_, err = f.service.Export(t.Context(), delivering.ExportInput{Format: "html", Targets: []string{"cart"}, Out: "index.html", Overwrite: true})
	if err != nil || f.project.files["index.html"] == "mine" {
		t.Error(err)
	}
	if _, err = f.service.Handoff(t.Context(), delivering.HandoffInput{Out: "h"}); err != nil {
		t.Fatal(err)
	}
	_, err = f.service.Handoff(t.Context(), delivering.HandoffInput{Out: "h"})
	wantFault(t, err, "deliver.exists")
}

func TestExport_copiesTheFilesThatAPageNamesAndNoOtherText(t *testing.T) {
	f := open(t, map[string]string{
		"assets/dot.svg": "<svg/>", "assets/my dot.svg": "<svg/>",
		"boards/all.html": `<main><style>.a{background:url(/assets/dot.svg)}</style><p>Kept in assets/dot.svg</p>
<img alt="1" src="/assets/dot.svg?v=2"><img alt="2" src="https://a.test/assets/dot.svg"><img alt="3" src="assets/my%20dot.svg"><img alt="4" srcset="assets/dot.svg 1x, assets/my%20dot.svg 2x"></main>`,
		"canvas.json": `{"pages":[{"id":"main","sections":[{"id":"s","frames":[{"id":"all","board":"all","size":"phone"}]}]}]}`,
	})
	if _, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "html"}); err != nil {
		t.Fatal(err)
	}
	const data = "data:image/svg+xml;base64,PHN2Zy8+"
	page := f.project.files["exports/all.html"]
	for _, want := range []string{
		"url(" + data + ")", "Kept in assets/dot.svg<", `alt="1" src="` + data + `"`, `src="https://a.test/assets/dot.svg"`,
		`alt="3" src="` + data + `"`, `srcset="` + data + " 1x, " + data + ` 2x"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("misses %s in\n%s", want, page)
		}
	}
}

func TestExport_linksOpenTheFileOfAFrame(t *testing.T) {
	f := open(t, map[string]string{
		"boards/cart.html": "<main>a</main>", "boards/done.html": `<a href="board:cart">Back</a>`,
		"canvas.json": `{"pages":[{"id":"main","sections":[{"id":"s","frames":[{"id":"cart-empty","board":"cart","size":"phone"},{"id":"done","board":"done","size":"phone"}]}]}]}`,
	})
	if _, err := f.service.Export(t.Context(), delivering.ExportInput{Format: "html", Targets: []string{"cart-empty", "done"}}); err != nil {
		t.Fatal(err)
	}
	if page := f.project.files["exports/done.html"]; !strings.Contains(page, `"cart":"cart-empty"`) {
		t.Error(page)
	}
}

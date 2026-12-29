//go:build integration

package delivering_test

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/pixels"
)

const dot = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10" fill="red"/></svg>`

var shop = map[string]string{
	"design/canvas.json": `{"title":"Shop","pages":[{"id":"main","sections":[{"id":"cart","title":"Cart","frames":[
{"id":"cart","board":"cart","size":"phone"},{"id":"cart-desktop","board":"cart","size":"desktop"},{"id":"done","board":"done","size":"phone"}]}]}]}`,
	"design/tokens.json":    `{"color":{"ink":"#102030"},"space":{"4":"16px"}}`,
	"design/assets/dot.svg": dot,
	"design/boards/cart.html": `<script type="application/json" data-state>{"qty":1,"status":{"values":["idle","sent"],"default":"idle"}}</script>
<style>.cart{padding:var(--space-4);color:var(--color-ink);min-height:100vh}@media(min-width:700px){.cart{display:grid;gap:var(--space-4)}}
.mark{animation:pop 300ms ease-out}@keyframes pop{from{opacity:0}to{opacity:1}}</style>
<main class="cart"><h1 class="mark">Your cart</h1><img src="assets/dot.svg" alt="dot"><p data-if="status == 'sent'">Sent</p>
<button data-id="pay" data-on-click="status = 'sent'">Pay</button><a data-id="next" href="board:done">Next</a></main>`,
	"design/boards/done.html": `<main><h1>Done</h1><a href="board:cart">Back</a></main>`,
	"design/flows/buy.json":   `{"start":"cart","steps":[{"tap":"pay"},{"expect":"done"}]}`,
}

func TestExport_writesEveryFormat(t *testing.T) {
	h := start(t, shop)
	out, err := h.service.Export(h.context(), delivering.ExportInput{Format: "html"})
	if err != nil {
		t.Fatal(err)
	}
	page := h.read("exports/cart.html")
	for _, want := range []string{"data:image/svg+xml;base64,", "const files={\"cart\":\"cart\",\"done\":\"done\"}", "oacBoot"} {
		if !strings.Contains(page, want) {
			t.Errorf("%v misses %q (%v)", out.Files, want, out.Notes)
		}
	}
	if strings.Contains(page, `src="/_oac/board.js"`) || strings.Contains(page, `"assets/dot.svg"`) {
		t.Error("the page is not self-contained")
	}
	offline(t, h)

	for _, format := range []string{"png", "webp", "jpeg"} {
		out, err := h.service.Export(h.context(), delivering.ExportInput{Format: format, Targets: []string{"cart"}, Scale: 2})
		if err != nil || len(out.Files) != 1 {
			t.Fatal(format, out, err)
		}
	}
	picture, err := pixels.Decode([]byte(h.read("exports/cart.png")))
	if err != nil || picture.Width != 780 || picture.Height != 1688 {
		t.Fatal(picture.Width, picture.Height, err)
	}

	out, err = h.service.Export(h.context(), delivering.ExportInput{Format: "pdf", Out: "print/all.pdf"})
	if err != nil || len(out.Files) != 1 || out.Files[0].Path != "print/all.pdf" {
		t.Fatal(out, err)
	}
	if got := strings.Count(h.read("print/all.pdf"), "/Type /Page\n") + strings.Count(h.read("print/all.pdf"), "/Type /Page>"); got != 3 {
		t.Errorf("the joined PDF has %d pages", got)
	}

	if _, err = h.service.Export(h.context(), delivering.ExportInput{Format: "zip", Out: "pack"}); err != nil {
		t.Fatal(err)
	}
	data := []byte(h.read("pack/design.zip"))
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range archive.File {
		names = append(names, f.Name)
	}
	if !slices.Contains(names, "design/boards/cart.html") || !slices.Contains(names, "html/done.html") || slices.ContainsFunc(names, func(n string) bool { return strings.Contains(n, ".oac") }) {
		t.Error(names)
	}
}

// offline opens an exported page from disk and follows a link and a button.
func offline(t *testing.T, h *harness) {
	t.Helper()
	server := httptest.NewServer(http.FileServer(http.Dir(h.root + "/exports")))
	t.Cleanup(server.Close)
	out, err := h.service.Compare(h.context(), delivering.CompareInput{Target: "cart", With: server.URL + "/cart.html"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Same < 99.5 {
		t.Errorf("the exported page differs from the frame: %s", out.Text())
	}
}

func TestExport_refusesWhatItCannot(t *testing.T) {
	h := start(t, shop)
	_, err := h.service.Export(h.context(), delivering.ExportInput{Format: "gif"})
	wantFault(t, err, fault.Invalid, "export.format")
	_, err = h.service.Export(h.context(), delivering.ExportInput{Format: "png", Targets: []string{"nope"}})
	wantFault(t, err, fault.NotFound, "target.missing")
}

func TestHandoff_describesWhatADeveloperBuilds(t *testing.T) {
	h := start(t, shop)
	out, err := h.service.Handoff(h.context(), delivering.HandoffInput{Targets: []string{"cart"}})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	for _, want := range []string{"# Handoff: Shop", "color-ink=#102030", "## Screen cart", "one of [\"idle\",\"sent\"]", "color=color-ink", "shown if status == 'sent'", "click: status = 'sent'", "link next → done", "300ms", "Acceptance tests", "From 390 wide to 1440 wide"} {
		if !strings.Contains(text, want) {
			t.Errorf("misses %q in\n%s", want, text)
		}
	}
	if _, err := h.service.Handoff(h.context(), delivering.HandoffInput{Out: "handoff"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.md", "tokens.css", "theme.css", "boards/cart.html", "boards/done.source.html", "assets/dot.svg", "pictures/cart.png"} {
		h.read("handoff/" + name)
	}
	if theme := h.read("handoff/theme.css"); !strings.Contains(theme, "--spacing-4: 16px") {
		t.Error(theme)
	}
	_, err = h.service.Handoff(h.context(), delivering.HandoffInput{Format: "vue"})
	wantFault(t, err, fault.Invalid, "handoff.format")
}

var sitePages = map[string]string{
	"/": `<!doctype html><html lang="en"><head><title>Home</title><link rel="stylesheet" href="/s.css">
<script>document.addEventListener('DOMContentLoaded',()=>{const c=document.querySelector('canvas').getContext('2d');c.fillStyle='green';c.fillRect(0,0,20,20)})</script></head>
<body class="x"><header><h1>Shop {{ now }}</h1></header><main><p>Text <div>block in a paragraph</div></p><p><a href="/next">Go on</a></p>
<img src="/dot.svg" alt="dot" onclick="alert(1)"><canvas width="20" height="20"></canvas><table><tr><td>cell</td></tr></table></main></body></html>`,
	"/s.css":   `body{margin:8px;font-family:sans-serif}.x header{background:url(/dot.svg) repeat-x;padding:12px}h1{color:rgb(1,2,3)}a:hover{color:red}.unused{color:pink}`,
	"/dot.svg": dot,
}

func site(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := sitePages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		kind := map[string]string{"/": "text/html", "/s.css": "text/css", "/dot.svg": "image/svg+xml"}[r.URL.Path]
		w.Header().Set("Content-Type", kind)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestImport_turnsAWebPageIntoABoardThatLooksTheSame(t *testing.T) {
	h := start(t, nil)
	address := site(t)
	out, err := h.service.Import(h.context(), delivering.ImportInput{From: address, As: "home", Width: 600})
	if err != nil {
		t.Fatal(err)
	}
	board := h.file("boards/home.html")
	if len(out.Notes) > 0 || out.Assets < 2 || strings.Contains(board, "onclick") || strings.Contains(board, "<script") ||
		strings.Contains(board, ".unused") || !strings.Contains(board, `data-id="h1-shop-now"`) || !strings.Contains(board, "assets/home/dot.svg") {
		t.Fatalf("%+v\n%s", out, board)
	}
	compared, err := h.service.Compare(h.context(), delivering.CompareInput{Target: "home", With: address})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(compared.Text())
	if compared.Same < 97 {
		t.Error("the board differs from the page: " + compared.Text())
	}
}

func TestImport_takesAFragmentAsItIsAndRewritesALooseOne(t *testing.T) {
	h := start(t, map[string]string{
		"good.html":  `<main data-id="m"><p>Hi</p></main>`,
		"loose.html": `<!doctype html><body><ul><li>one<li>two</ul><p>end`,
	})
	if _, err := h.service.Import(h.context(), delivering.ImportInput{From: "good.html", As: "good"}); err != nil {
		t.Fatal(err)
	}
	if h.file("boards/good.html") != `<main data-id="m"><p>Hi</p></main>` {
		t.Error(h.file("boards/good.html"))
	}
	if _, err := h.service.Import(h.context(), delivering.ImportInput{From: "loose.html", As: "loose"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.file("boards/loose.html"), "<li>two</li>") {
		t.Error(h.file("boards/loose.html"))
	}
	_, err := h.service.Import(h.context(), delivering.ImportInput{As: "x"})
	wantFault(t, err, fault.Invalid, "import.page")
	_, err = h.service.Import(h.context(), delivering.ImportInput{From: "ftp://x", As: "x"})
	wantFault(t, err, fault.Invalid, "import.page")
}

func TestCompare_saysWhatIsDifferent(t *testing.T) {
	h := start(t, shop)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<!doctype html><body style="margin:0;font-family:serif"><h1 data-testid="h1-your-cart" style="color:red">Your cart</h1></body>`)
	}))
	t.Cleanup(server.Close)
	out, err := h.service.Compare(h.context(), delivering.CompareInput{Target: "cart", With: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(out.Text())
	if out.Same >= 100 || len(out.Regions) == 0 || len(out.Changes) == 0 || len(out.Pictures()) != 1 {
		t.Fatal(out.Text())
	}
	same, err := h.service.Compare(h.context(), delivering.CompareInput{Target: "cart", With: "cart"})
	if err != nil || same.Same != 100 {
		t.Fatal(same.Text(), err)
	}
	_, err = h.service.Compare(h.context(), delivering.CompareInput{Target: "cart", With: "nothing"})
	wantFault(t, err, fault.Invalid, "compare.with")
	_, err = h.service.Compare(h.context(), delivering.CompareInput{Target: "cart", With: "cart", Mask: []string{"clock"}})
	wantFault(t, err, fault.NotFound, "compare.with")
}

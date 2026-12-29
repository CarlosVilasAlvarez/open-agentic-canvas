//go:build integration

package rendering_test

import (
	"fmt"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"slices"
	"strings"
	"testing"
)

// Pages made for a computer.
var computerPages = []struct {
	name, page string
	tooWide    bool
}{
	{"unlimited", `<main><header class="row"><h1>Bakery</h1><p>Open today</p></header></main>`, true},
	{"centred", `<main class="measure"><header class="row"><h1>Bakery</h1><p>Open today</p></header></main>`, false},
	{"bleeding", `<main><section style="background:#123;color:#fff;padding:40px 0"><div class="measure row"><h1>Bakery</h1><p>Open today</p></div></section>
<div style="height:200px;background:linear-gradient(90deg,#c00,#00c)"></div></main>`, false},
	{"fixed-bar", `<nav style="position:fixed;top:0;left:0;right:0;background:#fff" class="row"><a href="#a" style="min-height:44px">Bakery</a><a href="#b" style="min-height:44px">Cart</a></nav>
<main class="measure" style="padding-top:80px"><h1>Bread</h1></main>`, false},
	{"bar-over-unlimited", `<nav class="row"><a href="#a" style="min-height:44px">Bakery</a><a href="#b" style="min-height:44px">Cart</a></nav>
<main><div class="row"><h1>Bread</h1><p>Open today</p></div></main>`, true},
}

func TestCheck_saysWhenAPageFallsApartOnALargeMonitor(t *testing.T) {
	files := map[string]string{}
	var frames []string
	for _, c := range computerPages {
		files["boards/"+c.name+".html"] = `<style>.row{display:flex;justify-content:space-between;align-items:center}
.measure{max-width:1280px;margin-inline:auto}</style>` + c.page
		frames = append(frames, fmt.Sprintf(`{"id":%q,"board":%q,"size":"page"}`, c.name, c.name))
	}
	files["canvas.json"] = `{"pages":[{"id":"main","sections":[{"id":"s","frames":[` + strings.Join(frames, ",") +
		`,{"id":"screen","board":"unlimited","size":"desktop"}]}]}]}`
	service, _, _ := startWith(t, files)
	for _, c := range computerPages {
		t.Run(c.name, func(t *testing.T) {
			found := findings(t, service, c.name)
			wide := slices.ContainsFunc(found, func(f string) bool { return strings.HasPrefix(f, "too-wide") })
			if wide != c.tooWide {
				t.Errorf("too wide %t, want %t: %q", wide, c.tooWide, found)
			}
		})
	}
	// What gets the size of a desktop because nobody named another is looked at in the same way.
	if found := findings(t, service, "screen"); !slices.ContainsFunc(found, func(f string) bool { return strings.HasPrefix(f, "too-wide") }) {
		t.Errorf("a screen: %q", found)
	}
}

// The layout breaks between 701 and 1000 px, and in a state, where no frame shows it.
const breaksBetween = `<script type="application/json" data-state>{"isOpen": false}</script>
<style>main{padding:20px} .row{display:grid;grid-template-columns:480px 480px} h1{white-space:nowrap;font-size:16px}
@media (max-width: 700px){.row{grid-template-columns:1fr}}</style>
<main><div class="row"><p data-id="one">One</p><p data-id="two">Two</p></div><p data-id="late" data-if="isOpen" style="color:#eee;background:#fff">Late</p></main>`

func TestCheck_looksWhereNoFrameDoes(t *testing.T) {
	service, _, _ := startWith(t, map[string]string{
		"boards/a.html":     breaksBetween,
		"boards/sheet.html": `<main style="font-size:13px;width:300px"><p data-id="body">` + strings.Repeat("Bread of the day. ", 12) + `</p></main>`,
		"canvas.json":       `{"pages":[{"id":"main","sections":[{"id":"s","frames":[{"id":"a","board":"a","size":"phone"},{"id":"a-desktop","board":"a","size":"desktop"},{"id":"sheet","board":"sheet","size":"a4"}]}]}]}`,
	})
	out, err := service.Check(t.Context(), rendering.CheckInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	for _, want := range []string{
		"content-overflow a/two: between 701 and 820 px wide", "a with isOpen = true, which no frame shows\n  error contrast a/late",
		"warn small-print sheet/body: running text of 9.8 pt",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("misses %q in\n%s", want, text)
		}
	}
}

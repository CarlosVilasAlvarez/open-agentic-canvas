//go:build integration

package rendering_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// Pages made for a computer, which grow with their content: only those are looked at on a large
// monitor.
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
	// A screen of a set height is not a page: nothing says how it takes a larger one.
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
	if found := findings(t, service, "screen"); slices.ContainsFunc(found, func(f string) bool { return strings.HasPrefix(f, "too-wide") }) {
		t.Errorf("a screen: %q", found)
	}
}

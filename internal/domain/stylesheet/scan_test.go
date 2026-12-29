package stylesheet_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/stylesheet"
)

type decl struct{ selector, atRule, property, value string }

func TestScan(t *testing.T) {
	tests := []struct {
		name, css string
		want      []decl
	}{
		{"rules", ".a { color: red; gap: 4px } b{x:y}", []decl{{".a", "", "color", "red"}, {".a", "", "gap", "4px"}, {"b", "", "x", "y"}}},
		{"comments and strings", `/* a{b:c} */ .a::after { /* x: y; */ content: "};{/*"; b: c /* ; */ }`,
			[]decl{{".a::after", "", "content", `"};{/*"`}, {".a::after", "", "b", "c"}}},
		{"semicolon in url", `a{background: url(data:image/png;base64,AA/*==) ; c: d}`,
			[]decl{{"a", "", "background", "url(data:image/png;base64,AA/*==)"}, {"a", "", "c", "d"}}},
		{"nesting", ".card { a: 1; .title { b: 2 } &:hover { c: 3 } d: 4 }",
			[]decl{{".card", "", "a", "1"}, {".card .title", "", "b", "2"}, {".card:hover", "", "c", "3"}, {".card", "", "d", "4"}}},
		{"at rules", "@media (min-width:  700px) { .a { b: c } @supports (x) { d { e: f } } }",
			[]decl{{".a", "@media (min-width: 700px)", "b", "c"}, {"d", "@media (min-width: 700px) @supports (x)", "e", "f"}}},
		{"nested media", ".a { @media print { b: c } }", []decl{{".a", "@media print", "b", "c"}}},
		{"keyframes", "@keyframes spin { from { a: 1 } 100% { a: 2 } }",
			[]decl{{"from", "@keyframes spin", "a", "1"}, {"100%", "@keyframes spin", "a", "2"}}},
		{"statements and font face", `@import "a.css"; @font-face { src: url(a) }`, []decl{{"", "@font-face", "src", "url(a)"}}},
		{"tolerant", "} a: b; .a { nothing; : c; d: e", []decl{{".a", "", "d", "e"}}},
		{"unterminated", "a { b: \"x\n; c: d } /* e", []decl{{"a", "", "b", `"x`}, {"a", "", "c", "d"}}},
		{"escapes", `a\{ { b: \; }`, []decl{{`a\{`, "", "b", `\;`}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []decl
			for _, d := range stylesheet.Scan(tt.css) {
				got = append(got, decl{d.Selector, d.AtRule, d.Property, d.Value})
				if !strings.HasPrefix(tt.css[d.Offset:], d.Property) {
					t.Errorf("offset %d is not at %s", d.Offset, d.Property)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestScanInline(t *testing.T) {
	got := stylesheet.ScanInline("color: red; margin: 0")
	want := []stylesheet.Declaration{{Property: "color", Value: "red"}, {Property: "margin", Value: "0", Offset: 12}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestExtractors(t *testing.T) {
	tests := []struct {
		name    string
		extract func(string) []string
		input   string
		want    []string
	}{
		{"variables", stylesheet.Variables, `var( --color-ink, var(--b)) calc(var(--c)*2) "var(--no)" --d`, []string{"color-ink", "b", "c"}},
		{"hex", stylesheet.Colors, "#fff #FFAA0080 #ab #ggg", []string{"#fff", "#FFAA0080"}},
		{"functions", stylesheet.Colors, "rgb(0 0 0 / 0.5) hsla(1,2%,3%,1) oklch(0.5 0.1 20) color(display-p3 1 0 0)",
			[]string{"rgb(0 0 0 / 0.5)", "hsla(1,2%,3%,1)", "oklch(0.5 0.1 20)", "color(display-p3 1 0 0)"}},
		{"named", stylesheet.Colors, "1px solid Red, transparent currentColor inherit reddish", []string{"Red"}},
		{"not colors", stylesheet.Colors, `var(--color-red) var(--red) url(#fff) url("red.png") "red"`, nil},
		{"fallbacks", stylesheet.Colors, "var(--x, red) rgb(var(--y) / 1) color-mix(in srgb, #000 50%, var(--z))", []string{"red", "#000"}},
		{"open function", stylesheet.Colors, "rgb(1 2", []string{"rgb(1 2"}},
		{"lengths", stylesheet.Lengths, "16px 1.5rem -.5em +2PX 0 0px 0.0rem 50% 10vh 1e3 calc(100% - 4px) var(--space-4px) url(1px)",
			[]string{"16px", "1.5rem", "-.5em", "+2PX", "4px"}},
		{"media", stylesheet.MediaQueries, "@media (a) {} @container x (b) {@media  (a) {}} @supports (c) {} /* @media d {} */",
			[]string{"@media (a)", "@container x (b)"}},
		{"urls", stylesheet.URLs, `@import "a.css"; @import url(b.css); a{c: url( 'd e.png' ) URL(f) url() "url(no)"; x: myurl(g)} /* url(h) */`,
			[]string{"a.css", "b.css", "d e.png", "f"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.extract(tt.input); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func FuzzScan(f *testing.F) {
	f.Add("a{b:c}")
	f.Add("@import '")
	f.Add("url(\\")
	f.Add("\\")
	f.Fuzz(func(_ *testing.T, css string) {
		stylesheet.Scan(css)
		stylesheet.ScanInline(css)
		stylesheet.Colors(css)
		stylesheet.Lengths(css)
		stylesheet.Variables(css)
		stylesheet.URLs(css)
	})
}

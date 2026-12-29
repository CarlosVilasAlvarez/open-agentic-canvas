package tokens_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/tokens"
)

const sample = `{
  "color": { "ink": "#17191e", "paper": "#ffffff", "link": "{color.ink}" },
  "space": { "2": "8px", "4": "1rem" },
  "radius": { "control": "8px" },
  "font": { "ui": "'Archivo', sans-serif" },
  "motion": { "fast": "200ms", "gutter": "24px" },
  "text": { "title": { "font": "{font.ui}", "size": "28px", "weight": 700, "line": 1.2, "spacing": "-0.01em" } },
  "themes": { "dark": { "color": { "ink": "#f4f5f2" } } }
}`

func parse(t *testing.T, data string) *tokens.Set {
	t.Helper()
	s, err := tokens.Parse("tokens.json", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func TestParse_readsTokensStylesAndThemes(t *testing.T) {
	s := parse(t, sample)
	link := s.All()[2]
	want := tokens.Token{Path: "color.link", Name: "color-link", Value: "{color.ink}", Resolved: "#17191e"}
	if link != want {
		t.Errorf("got %+v", link)
	}
	style := tokens.TextStyle{Name: "title", Font: "'Archivo', sans-serif", Size: "28px", Weight: "700", Line: "1.2", Spacing: "-0.01em"}
	if got := s.TextStyles(); len(got) != 1 || got[0] != style {
		t.Errorf("got %+v", got)
	}
	if got := s.Themes(); !slices.Equal(got, []string{"dark"}) {
		t.Errorf("got %v", got)
	}
	if empty := parse(t, ""); len(empty.All()) != 0 || string(empty.Encode()) != "{}\n" {
		t.Error("empty data must give an empty set")
	}
}

func TestParse_refusesWrongFiles(t *testing.T) {
	cases := map[string]string{
		`{"a":`:                                 "tokens.syntax",
		`[]`:                                    "tokens.syntax",
		`{"Color":{}}`:                          "tokens.name",
		`{"a":{"b_c":"1"}}`:                     "tokens.name",
		`{"a":{"b":"{a.c}"}}`:                   "tokens.reference",
		`{"a":{"b":"{a.c}","c":"{a.b}"}}`:       "tokens.reference",
		`{"a":{"b":true}}`:                      "tokens.value",
		`{"a":{"b":"red; }"}}`:                  "tokens.value",
		`{"text":{"t":{"font":"x"}}}`:           "tokens.value",
		`{"text":{"t":{"size":"1px","x":"y"}}}`: "tokens.value",
		`{"text":{"t":"1px"}}`:                  "tokens.value",
		`{"themes":{"d":{"a":"{a.a}"}}}`:        "tokens.reference",
		`{"themes":{"d":{"text":{}}}}`:          "tokens.value",
		`{"themes":"dark"}`:                     "tokens.value",
	}
	for data, want := range cases {
		if _, err := tokens.Parse("tokens.json", []byte(data)); code(err) != want {
			t.Errorf("%s: got %v", data, err)
		}
	}
}

func TestCSS_writesVariablesThemesAndClasses(t *testing.T) {
	css := parse(t, sample).CSS()
	for _, want := range []string{
		"--color-ink:#17191e;", "--color-link:var(--color-ink);", `:root[data-theme="dark"]{--color-ink:#f4f5f2;}`,
		"--text-title:700 28px/1.2 var(--font-ui);", "--text-title-size:28px;",
		".text-title{font:var(--text-title);letter-spacing:var(--text-title-spacing)}",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("missing %s in\n%s", want, css)
		}
	}
}

func TestEncode_keepsTheOrderOfTheFile(t *testing.T) {
	s := parse(t, `{"b":{"z":"1","a":2},"a":{}}`)
	want := "{\n  \"b\": {\n    \"z\": \"1\",\n    \"a\": 2\n  },\n  \"a\": {}\n}\n"
	if got := string(s.Encode()); got != want {
		t.Errorf("got %s", got)
	}
}

func TestUpdate_mergesDeletesAndValidates(t *testing.T) {
	s := parse(t, sample)
	next, err := s.Update(map[string]any{
		"color":                  map[string]any{"accent": "#2456e6", "paper": nil},
		"themes.dark.color.link": "#fff",
		"space.8":                32.0,
		"font":                   nil,
		"text.title.font":        "serif",
	})
	if err != nil {
		t.Fatal(err)
	}
	out := string(next.Encode())
	for _, want := range []string{`"accent": "#2456e6"`, `"link": "#fff"`, `"8": 32`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	if strings.Contains(out, "paper") || !strings.Contains(string(s.Encode()), "paper") {
		t.Error("paper must be deleted from the new set only")
	}
	if _, err := s.Update(map[string]any{"color.ink": nil}); code(err) != "tokens.reference" {
		t.Errorf("got %v", err)
	}
	if _, err := s.Update(map[string]any{"color.ink.x": "1"}); code(err) != "tokens.value" {
		t.Errorf("got %v", err)
	}
}

func TestRename_updatesReferencesAndThemeOverrides(t *testing.T) {
	s := parse(t, sample)
	cases := []struct {
		from, to string
		want     []string
	}{
		{"color.ink", "color.text", []string{`"link": "{color.text}"`, `"text": "#f4f5f2"`}},
		{"color", "paint", []string{`"link": "{paint.ink}"`, `"paint": {`}},
		{"font.ui", "type.ui", []string{`"font": "{type.ui}"`}},
	}
	for _, c := range cases {
		next, err := s.Rename(c.from, c.to)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range c.want {
			if !strings.Contains(string(next.Encode()), want) {
				t.Errorf("%s -> %s: missing %s in %s", c.from, c.to, want, next.Encode())
			}
		}
	}
	failures := map[[2]string]string{
		{"color.nope", "color.x"}:   "tokens.missing",
		{"color.ink", "color.link"}: "tokens.exists",
		{"color", "color.x"}:        "tokens.value",
		{"color.ink", "color.A"}:    "tokens.name",
	}
	for names, want := range failures {
		if _, err := s.Rename(names[0], names[1]); code(err) != want {
			t.Errorf("%v: got %v", names, err)
		}
	}
}

func TestMatch_findsTokensByPropertyAndValue(t *testing.T) {
	s := parse(t, sample)
	cases := []struct {
		property, value string
		want            []string
	}{
		{"color", "#17191E", []string{"color-ink", "color-link"}},
		{"background-color", "rgb(255, 255, 255)", []string{"color-paper"}},
		{"border-color", "#FFF", []string{"color-paper"}},
		{"padding-left", "16px", []string{"space-4"}},
		{"gap", "0.5rem", []string{"space-2"}},
		{"border-radius", "8px", []string{"radius-control"}},
		{"margin", "24px", []string{"motion-gutter"}},
		{"font-size", "28px", []string{"text-title-size"}},
		{"font-family", `"Archivo",sans-serif`, []string{"font-ui"}},
		{"transition-duration", "0.2s", nil},
		{"display", "8px", nil},
	}
	for _, c := range cases {
		if got := s.Match(c.property, c.value); !slices.Equal(got, c.want) {
			t.Errorf("Match(%s, %s) = %v, want %v", c.property, c.value, got, c.want)
		}
	}
}

func TestImportCSS_readsRootThemesAndReferences(t *testing.T) {
	got := tokens.ImportCSS(`
/* brand */
@import "tailwindcss";
@theme inline { --color-*: initial; --color-brand: var(--brand); --font-sans: var(--font-sans); --text-xl: 1.25rem }
:root { --brand: #123456; --color-ink-2: var(--color-brand, rgb(0,0,0)); --x_y: "a;}b"; --miss: var(--nope) }
.card { --ignored: 1px }
@media (prefers-color-scheme: dark) { :root { --color-ink-2: #eee } }
[data-theme="high"], .theme-high { --color-ink-2: #000 }
.dark { --brand: #fff }`)
	want := map[string]any{
		"color":     map[string]any{"brand": "{other.brand}", "ink-2": "{color.brand}"},
		"text-size": map[string]any{"xl": "1.25rem"},
		"other":     map[string]any{"brand": "#123456", "miss": "var(--nope)"},
		"themes": map[string]any{
			"dark": map[string]any{"color": map[string]any{"ink-2": "#eee"}, "other": map[string]any{"brand": "#fff"}},
			"high": map[string]any{"color": map[string]any{"ink-2": "#000"}},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	if _, err := parse(t, "").Update(got); err != nil {
		t.Fatal(err)
	}
}

func TestImportDTCG_readsTokensAliasesAndTypography(t *testing.T) {
	got, err := tokens.ImportDTCG([]byte(`{
	  "Color": { "$type": "color", "Ink": { "$value": "#000" }, "link": { "$value": "{Color.Ink}" },
	             "srgb": { "$value": { "colorSpace": "srgb", "components": [0,0,0], "hex": "#010101" } } },
	  "size": { "s": { "$type": "dimension", "$value": { "value": 4, "unit": "px" } } },
	  "font": { "ui": { "$type": "fontFamily", "$value": ["Open Sans", "serif"] } },
	  "ease": { "$type": "cubicBezier", "$value": [0, 0, 1, 1] },
	  "shadow": { "s": { "$type": "shadow", "$value": { "offsetX": "0px", "offsetY": "1px", "blur": "2px", "color": "#000" } } },
	  "typography": { "title": { "$type": "typography", "$value": { "fontFamily": "{font.ui}", "fontSize": "20px", "fontWeight": 700 } } }
	}`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"color":  map[string]any{"ink": "#000", "link": "{color.ink}", "srgb": "#010101"},
		"size":   map[string]any{"s": "4px"},
		"font":   map[string]any{"ui": "'Open Sans', serif"},
		"other":  map[string]any{"ease": "cubic-bezier(0, 0, 1, 1)"},
		"shadow": map[string]any{"s": "0px 1px 2px #000"},
		"text":   map[string]any{"title": map[string]any{"font": "{font.ui}", "size": "20px", "weight": 700.0}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v", got)
	}
	if _, err := parse(t, "").Update(got); err != nil {
		t.Fatal(err)
	}
}

func TestImportDTCG_acceptsPlainValuesAndRefusesOtherShapes(t *testing.T) {
	got, err := tokens.ImportDTCG([]byte(`{"color":{"ink":"#000"}}`))
	if err != nil || !reflect.DeepEqual(got, map[string]any{"color": map[string]any{"ink": "#000"}}) {
		t.Fatalf("got %v, %v", got, err)
	}
	cases := map[string]string{
		`{`:                                "tokens.syntax",
		`[1]`:                              "tokens.value",
		`{"a":[1]}`:                        "tokens.value",
		`{"$value":"1"}`:                   "tokens.value",
		`{"a":{"$value":true}}`:            "tokens.value",
		`{"a":{"$value":{"x":1}}}`:         "tokens.value",
		`{"a":{"$value":"1"},"b":"loose"}`: "tokens.value",
		`{"a":{"$type":"typography","$value":"x"}}`: "tokens.value",
	}
	for data, want := range cases {
		if _, err := tokens.ImportDTCG([]byte(data)); code(err) != want {
			t.Errorf("%s: got %v", data, err)
		}
	}
}

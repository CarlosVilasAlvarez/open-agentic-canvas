package editing_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/editing"
)

const tokenFile = `{"color":{"ink":"#111","link":"{color.ink}"},"radius":"4px","text":{"title":{"size":"28px","weight":700}},"themes":{"dark":{"color":{"ink":"#eee","glow":"#fff"}}}}`

func TestTokens_lists(t *testing.T) {
	f := start(t, map[string]string{"tokens.json": tokenFile})
	out, err := f.service.Tokens(ctx, editing.TokensInput{})
	f.ok(err)
	want := "color: ink=#111, link={color.ink}\nradius=4px\ntext (class text-<name>): title=700 28px\ntheme dark: color: ink=#eee, glow=#fff"
	if out.Text() != want {
		t.Errorf("listing = %q", out.Text())
	}
	empty, err := start(t, nil).service.Tokens(ctx, editing.TokensInput{})
	f.ok(err)
	contains(t, empty.Text(), "no tokens")
}

func TestTokens_sets(t *testing.T) {
	f := start(t, map[string]string{"tokens.json": `{"color":{"ink":"#111"}}`})
	out, err := f.service.Tokens(ctx, editing.TokensInput{Set: map[string]any{"color.paper": "#fff"}})
	f.ok(err)
	f.file("tokens.json", "{\n  \"color\": {\n    \"ink\": \"#111\",\n    \"paper\": \"#fff\"\n  }\n}\n")
	contains(t, out.Text(), "rev 2: tokens.json")
	f.committed(2, "tokens")
}

func TestTokens_renameUpdatesEveryUse(t *testing.T) {
	f := start(t, map[string]string{
		"tokens.json":            tokenFile,
		"styles.css":             ".text-title { color: var(--color-ink, red); font: var(--text-title) } .text-titles{}",
		"boards/cart.html":       `<main class="text-title {{ on ? 'text-title' : '' }}" style="color: var( --color-glow )">x</main>`,
		"components/button.html": `<style>b{color:var(--color-link)}</style><b>x</b>`,
	})
	_, err := f.service.Tokens(ctx, editing.TokensInput{Rename: &editing.TokenRename{From: "color", To: "tone"}})
	f.ok(err)
	f.file("styles.css", ".text-title { color: var(--tone-ink, red); font: var(--text-title) } .text-titles{}")
	f.file("components/button.html", `<style>b{color:var(--tone-link)}</style><b>x</b>`)
	contains(t, f.disk.Text("boards/cart.html"), "var( --tone-glow )")
	contains(t, f.disk.Text("tokens.json"), `"{tone.ink}"`)

	_, err = f.service.Tokens(ctx, editing.TokensInput{Rename: &editing.TokenRename{From: "text.title", To: "text.head"}})
	f.ok(err)
	f.file("styles.css", ".text-head { color: var(--tone-ink, red); font: var(--text-head) } .text-titles{}")
	contains(t, f.disk.Text("boards/cart.html"), `class="text-head {{ on ? 'text-head' : '' }}"`)
}

func TestTokens_imports(t *testing.T) {
	cases := []struct {
		in   editing.TokenImport
		want string
	}{
		{editing.TokenImport{CSS: ":root{--color-ink:#000}"}, "color: paper=#fff, ink=#000"},
		{editing.TokenImport{JSON: `{"space":{"1":"4px"}}`, Merge: ptr(false)}, "space: 1=4px"},
		{editing.TokenImport{Path: "src/a.css"}, "color: paper=#fff, ink=#000"},
		{editing.TokenImport{Path: "src/a.json"}, "color: paper=#fff\nspace: 1=4px"},
	}
	for _, c := range cases {
		f := start(t, map[string]string{"tokens.json": `{"color":{"paper":"#fff"}}`})
		_, err := f.service.Tokens(ctx, editing.TokensInput{Import: &c.in})
		f.ok(err)
		out, err := f.service.Tokens(ctx, editing.TokensInput{})
		f.ok(err)
		if out.Text() != c.want {
			t.Errorf("%+v: %q, want %q", c.in, out.Text(), c.want)
		}
	}
}

func TestTokens_faults(t *testing.T) {
	cases := []struct {
		in   editing.TokensInput
		code string
	}{
		{editing.TokensInput{Set: map[string]any{"color.ink": "{color.none}"}}, "tokens.reference"},
		{editing.TokensInput{Rename: &editing.TokenRename{From: "nope", To: "x"}}, "tokens.missing"},
		{editing.TokensInput{Import: &editing.TokenImport{}}, "tokens.import"},
		{editing.TokensInput{Import: &editing.TokenImport{CSS: "a", JSON: "b"}}, "tokens.import"},
		{editing.TokensInput{Import: &editing.TokenImport{CSS: "a{}"}}, "tokens.import"},
		{editing.TokensInput{Import: &editing.TokenImport{JSON: "{"}}, "tokens.syntax"},
		{editing.TokensInput{Import: &editing.TokenImport{Path: "a.txt"}}, "tokens.import"},
		{editing.TokensInput{Import: &editing.TokenImport{Path: "none.css"}}, "project.missing"},
	}
	for _, c := range cases {
		f := start(t, map[string]string{"tokens.json": `{"color":{"ink":"#111"}}`})
		_, err := f.service.Tokens(ctx, c.in)
		f.fails(err, c.code, "")
		f.file("tokens.json", `{"color":{"ink":"#111"}}`)
	}
	f := start(t, map[string]string{"tokens.json": "["})
	_, err := f.service.Tokens(ctx, editing.TokensInput{})
	f.fails(err, "tokens.syntax", "")
	f = start(t, nil)
	bare := editing.New(editing.Deps{Workspace: f.workspace})
	_, err = bare.Tokens(ctx, editing.TokensInput{Import: &editing.TokenImport{Path: "a.css"}})
	f.fails(err, "tokens.import", "css or json")
}

func TestTokens_doesNotTurnAGroupIntoAValueOrBack(t *testing.T) {
	const written = `{"color":{"ink":"#000000"}}`
	f := start(t, map[string]string{"tokens.json": written})
	for _, set := range []map[string]any{
		{"color": "#000"}, {"color.ink": map[string]any{"a": "#000"}},
	} {
		_, err := f.service.Tokens(ctx, editing.TokensInput{Set: set})
		f.fails(err, "tokens.reshape", "color")
		f.file("tokens.json", written)
	}
	_, err := f.service.Tokens(ctx, editing.TokensInput{Set: map[string]any{"color.ink": nil, "color.ink.a": "#000"}})
	f.ok(err)
}

func TestTokens_renamesWholeClassNamesOnly(t *testing.T) {
	f := start(t, map[string]string{
		"tokens.json":   `{"text":{"title":{"size":"20px"}}}`,
		"boards/a.html": `<main class="my-text-title text-title text-title_x">a</main>`,
		"styles.css":    `.my-text-title{} .text-title{} .text-title_x{}`,
	})
	_, err := f.service.Tokens(ctx, editing.TokensInput{Rename: &editing.TokenRename{From: "text.title", To: "text.head"}})
	f.ok(err)
	f.file("boards/a.html", `<main class="my-text-title text-head text-title_x">a</main>`)
	f.file("styles.css", `.my-text-title{} .text-head{} .text-title_x{}`)
}

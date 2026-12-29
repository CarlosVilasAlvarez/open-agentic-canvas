package adopting_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/adopting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

var ctx = context.Background()

// project is a folder in memory.
type project struct {
	files     map[string]string
	truncated bool
	failure   error
}

func (p project) Files(context.Context) ([]string, bool, error) {
	return slices.Sorted(maps.Keys(p.files)), p.truncated, p.failure
}

func (p project) ReadProject(_ context.Context, name string) ([]byte, error) {
	if text, ok := p.files[name]; ok {
		return []byte(text), nil
	}
	return nil, fault.Newf(fault.Invalid, "file.project", "cannot read %s", name)
}

const starter = `{"color":{"ink":"#000"},"space":{"1":"4px"}}`

func start(t *testing.T, p project) (*adopting.Service, *testdoubles.Disk) {
	t.Helper()
	w, disk, err := testdoubles.Open(map[string]string{"tokens.json": starter})
	if err != nil {
		t.Fatal(err)
	}
	return adopting.New(adopting.Deps{Workspace: w, Project: p}), disk
}

func adopt(t *testing.T, files map[string]string, in adopting.Input) (adopting.Output, string) {
	t.Helper()
	service, disk := start(t, project{files: files})
	out, err := service.Adopt(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	return out, disk.Text(workspace.TokensFile)
}

func contains(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(got, part) {
			t.Errorf("%q is missing from:\n%s", part, got)
		}
	}
}

func lacks(t *testing.T, got string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(got, part) {
			t.Errorf("%q should not be in:\n%s", part, got)
		}
	}
}

func TestAdopt_bringsATailwind3ThemeInBothThemes(t *testing.T) {
	out, saved := adopt(t, map[string]string{
		"src/globals.css": "@tailwind base;\n@layer base{:root{--primary:222 47% 11%;--radius:0.5rem;--chart-1:12 76% 61%}.dark{--primary:210 40% 98%}}",
		"tailwind.config.ts": `export default { theme: { extend: {
  colors: { primary: { DEFAULT: 'hsl(var(--primary))' }, side: 'hsl(var(--sidebar))' },
  borderRadius: { lg: 'var(--radius)', md: 'calc(var(--radius) - 2px)' },
  fontFamily: { sans: ['var(--font-geist-sans)', ...fontFamily.sans] } } } }`,
		"components/ui/button.tsx": `cva("", {variants: {size: {sm: "", lg: ""}}})`,
		"components/hero.tsx":      `export function Hero({ title }) {}`,
	}, adopting.Input{Replace: true})
	contains(t, saved,
		`"primary": "hsl(222 47% 11%)"`, `"primary": "hsl(210 40% 98%)"`, `"lg": "0.5rem"`, `"md": "calc(0.5rem - 2px)"`,
		`"chart-1": "hsl(12 76% 61%)"`, `"sans": "var(--font-geist-sans, sans-serif)"`)
	lacks(t, saved, `"ink"`, `"other"`)
	contains(t, out.Text(),
		"rev 2: tokens.json from src/globals.css, tailwind.config.ts",
		"tokens: color 3, font 1, radius 2", "themes: dark (1 values)",
		"theme.extend.fontFamily.sans (part of the list)", "font.sans (--font-geist-sans)", "color.side (--sidebar)",
		"  button  components/ui/button.tsx  size=sm|lg\n  hero  components/hero.tsx  props: title",
		`next: write a board with var(--color-primary), var(--radius-lg), var(--font-sans)`, `"theme":"dark"`)
}

func TestAdopt_bringsATailwind4ThemeOverTheTokensThatWereThere(t *testing.T) {
	out, saved := adopt(t, map[string]string{
		"app/globals.css": `@import "tailwindcss";
@import "./theme.css";
@custom-variant dark (&:is(.dark *));
@theme inline { --color-background: var(--background); --font-sans: var(--font-sans); }`,
		"app/theme.css":      ":root{--background:oklch(1 0 0)} .dark{--background:oklch(0.1 0 0)}",
		"app/other.css":      ":root{--x:1px}",
		"tailwind.config.js": "module.exports = {theme:{colors:{old:'#000'}}}",
	}, adopting.Input{})
	contains(t, saved, `"ink": "#000"`, `"background": "oklch(1 0 0)"`, `"background": "oklch(0.1 0 0)"`)
	lacks(t, saved, "old")
	contains(t, out.Text(),
		"from app/theme.css, app/globals.css", "left out other style sheets with variables: app/other.css",
		"tailwind.config.js is not used", "font.sans (--font-sans)", "tokens that were there and stay: 2")
}

func TestAdopt_readsPlainCSSAndDesignTokensAsTheyAre(t *testing.T) {
	out, saved := adopt(t, map[string]string{
		"styles/site.css":    ":root{--color-ink:var(--blue);--blue:#00f}@media (prefers-color-scheme: dark){:root{--blue:#88f}}",
		"styles/small.css":   ":root{--a:1px}",
		"brand.tokens.json":  `{"space":{"big":{"$value":"40px"}}}`,
		"design-tokens.json": `{"not":"tokens"}`,
	}, adopting.Input{})
	contains(t, saved, `"ink": "{other.blue}"`, `"blue": "#00f"`, `"blue": "#88f"`, `"big": "40px"`)
	contains(t, out.Text(), "from brand.tokens.json, styles/site.css", "themes: dark (1 values)")
}

func TestAdopt_readsOnlyTheFilesInFrom(t *testing.T) {
	out, saved := adopt(t, map[string]string{
		"a.css": ":root{--color-a:#000}", "b.css": ":root{--color-b:#000}", "t.json": `{"space":{"2":"8px"}}`,
		"conf/tw.ts": "export default {theme:{spacing:{3:'12px'}}}", "bad.js": "nothing", "bad.json": "{",
	}, adopting.Input{From: []string{"./b.css", "t.json", "conf/tw.ts", "bad.js", "bad.json"}, Replace: true})
	contains(t, saved, `"b"`, `"2": "8px"`, `"3": "12px"`)
	lacks(t, saved, `"a"`)
	contains(t, out.Text(), "bad.js was not read", "bad.json was not read")
}

func TestAdopt_saysWhenNothingChanges(t *testing.T) {
	service, _ := start(t, project{files: map[string]string{"a.css": ":root{--color-ink:#000}"}, truncated: true})
	if _, err := service.Adopt(ctx, adopting.Input{}); err != nil {
		t.Fatal(err)
	}
	out, err := service.Adopt(ctx, adopting.Input{})
	if err != nil {
		t.Fatal(err)
	}
	contains(t, out.Text(), "rev 2: nothing changed, tokens.json already holds a.css", "too many files")
}

func TestAdopt_listsTheComponentsOfAProjectWithoutATheme(t *testing.T) {
	files := map[string]string{"src/app.css": `@import "tailwindcss";`}
	for _, letter := range "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRS" {
		files["components/"+string(letter)+".tsx"] = ""
	}
	out, saved := adopt(t, files, adopting.Input{Replace: true})
	if saved != starter {
		t.Errorf("tokens changed: %s", saved)
	}
	contains(t, out.Text(), "rev 1: nothing changed", "no theme variables", "and 5 more", "next: write a board")
}

func TestAdopt_refusesWhatItCannotUse(t *testing.T) {
	files := map[string]string{"empty.css": "a{color:red}", "readme.md": "", "bad.js": "x"}
	tests := []struct {
		name string
		from []string
		kind fault.Kind
		code string
		text string
	}{
		{"nothing found", nil, fault.NotFound, "adopt.nothing", "looked for CSS with @theme"},
		{"nothing in from", []string{"empty.css"}, fault.NotFound, "adopt.nothing", "no tokens in empty.css"},
		{"an unreadable config", []string{"bad.js"}, fault.NotFound, "adopt.nothing", "bad.js was not read"},
		{"missing", []string{"no.css"}, fault.NotFound, "adopt.missing", "no.css"},
		{"outside", []string{"../x.css"}, fault.Invalid, "adopt.outside", "outside the project"},
		{"absolute", []string{"/etc/x.css"}, fault.Invalid, "adopt.outside", "outside the project"},
		{"extension", []string{"readme.md"}, fault.Invalid, "adopt.type", "not a file adopt reads"},
	}
	for _, test := range tests {
		service, _ := start(t, project{files: files})
		_, err := service.Adopt(ctx, adopting.Input{From: test.from})
		found := new(fault.Error)
		if !errors.As(err, &found) || found.Kind != test.kind || found.Code != test.code ||
			!strings.Contains(found.Message, test.text) || found.Fix == "" {
			t.Errorf("%s: %v", test.name, err)
		}
	}
}

func TestAdopt_passesOnAListingThatFails(t *testing.T) {
	broken := fault.New(fault.Unavailable, "x.y", "broken", "")
	service, _ := start(t, project{failure: broken})
	if _, err := service.Adopt(ctx, adopting.Input{}); !errors.Is(err, broken) {
		t.Errorf("got %v", err)
	}
}

// Every theme is worked out whole, so a sheet cannot make as many as it likes.
func TestAdopt_takesNoMoreThemesThanAProjectHas(t *testing.T) {
	var css strings.Builder
	css.WriteString("@theme{--color-ink:#111}")
	for i := range 200 {
		fmt.Fprintf(&css, ".theme-t%03d{--color-ink:#222}", i)
	}
	out, _ := adopt(t, map[string]string{"theme.css": css.String()}, adopting.Input{})
	if len(out.Themes) != 50 {
		t.Errorf("%d themes", len(out.Themes))
	}
	contains(t, out.Text(), "only 50 of the 200 themes")
}

func TestAdopt_readsNoNamedFileLargerThanATheme(t *testing.T) {
	service, _ := start(t, project{files: map[string]string{"big.css": "@theme{--color-ink:#111}" + strings.Repeat(" ", 2<<20)}})
	_, err := service.Adopt(ctx, adopting.Input{From: []string{"big.css"}})
	if broken := new(fault.Error); !errors.As(err, &broken) || broken.Code != "adopt.size" {
		t.Errorf("%v", err)
	}
}

//go:build integration

package server_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (p *project) put(name, text string) {
	p.t.Helper()
	path := filepath.Join(p.root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

const shadcn3CSS = `@tailwind base;
@tailwind components;
@tailwind utilities;
@layer base {
  :root { --background: 0 0% 100%; --primary: 222 47% 11%; --radius: 0.5rem; }
  .dark { --background: 222 84% 5%; --primary: 210 40% 98%; }
}
`

const shadcn3Config = `import type { Config } from "tailwindcss"
const config = {
  content: ["./src/**/*.{ts,tsx}"],
  theme: { extend: {
    colors: { background: "hsl(var(--background))", primary: { DEFAULT: "hsl(var(--primary))" } },
    borderRadius: { lg: "var(--radius)", md: "calc(var(--radius) - 2px)" },
  } },
  plugins: [require("tailwindcss-animate")],
} satisfies Config
export default config
`

const shadcn4CSS = `@import "tailwindcss";
@custom-variant dark (&:is(.dark *));
@theme inline {
  --color-background: var(--background);
  --color-primary: var(--primary);
  --radius-lg: var(--radius);
  --font-sans: var(--font-geist-sans);
}
:root { --radius: 0.625rem; --background: oklch(1 0 0); --primary: oklch(0.55 0.2 260); }
.dark { --background: oklch(0.145 0 0); --primary: oklch(0.75 0.14 260); }
`

const button = `const buttonVariants = cva("x", { variants: { size: { sm: "", lg: "" } } })
function Button({ className, size, asChild = false }: Props) { return null }
`

func quoted(t *testing.T, text string) string {
	t.Helper()
	data, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// paints is what a board measures with the adopted tokens, in the light and the dark theme.
const paints = `<style>.p{background:var(--color-background);color:var(--color-primary);border-radius:var(--radius-lg);min-height:200px}</style>
<main class="p" data-id="page"><p data-id="text">Total</p></main>`

func TestAdopt_startsFromTheLookOfAProject(t *testing.T) {
	tests := []struct {
		name        string
		files       map[string]string
		text        []string
		light, dark string
	}{
		{
			"shadcn on Tailwind 3",
			map[string]string{"src/app/globals.css": shadcn3CSS, "tailwind.config.ts": shadcn3Config},
			[]string{"src/app/globals.css, tailwind.config.ts", "color 2, radius 2", "themes: dark (2 values)"},
			"rgb(255, 255, 255)", "rgb(2, 8, 23)",
		},
		{
			"shadcn on Tailwind 4",
			map[string]string{"src/app/globals.css": shadcn4CSS},
			[]string{"color 2, font 1, radius 1", "font.sans (--font-geist-sans)"},
			"oklch(1 0 0)", "oklch(0.145 0 0)",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			p := newProject(t)
			for name, text := range test.files {
				p.put(name, text)
			}
			p.put("src/components/ui/button.tsx", button)
			p.put("node_modules/x/theme.css", "@theme{--color-no:#000}")
			outside := filepath.Join(t.TempDir(), "outside.css")
			if err := os.WriteFile(outside, []byte("@theme{--color-linked:#000}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, filepath.Join(p.root, "linked.css")); err != nil {
				t.Fatal(err)
			}
			url := p.url()
			call := func(operation, body string, status int, holds ...string) {
				t.Helper()
				headers := p.authorised(map[string]string{"Content-Type": "application/json", "Accept": "text/plain"})
				got := do(t, "POST", url+"/api/"+operation, body, headers)
				for _, part := range append(holds, "") {
					if got.status != status || !strings.Contains(got.body, part) {
						t.Fatalf("%s: %d, wanted %q in:\n%s", operation, got.status, part, got.body)
					}
				}
			}
			call("adopt", `{"replace":true}`, 200, append(test.text, "button  src/components/ui/button.tsx  size=sm|lg  props: asChild")...)
			call("write", `{"target":"page","content":`+quoted(t, paints)+`,"size":"phone"}`, 200)
			// Inspect names the token a measure comes from, in both themes.
			call("inspect", `{"target":"page"}`, 200, "bg background · radius lg · color primary")
			call("inspect", `{"target":"page","theme":"dark"}`, 200, "bg background · radius lg · color primary")
			// What it measured is the value of each theme.
			measured := func(theme, background string) {
				t.Helper()
				headers := p.authorised(map[string]string{"Content-Type": "application/json"})
				got := do(t, "POST", url+"/api/inspect", `{"target":"page"`+theme+`}`, headers)
				if got.status != 200 || !strings.Contains(got.body, background) {
					t.Fatalf("inspect%s: wanted %s in:\n%s", theme, background, got.body)
				}
			}
			measured("", test.light)
			measured(`,"theme":"dark"`, test.dark)
			call("undo", `{}`, 200)
			call("undo", `{}`, 200)
			call("tokens", `{}`, 200, "ink=#17191e")
			call("adopt", `{"from":["linked.css"]}`, 404, "adopt.missing")
			call("adopt", `{"from":["../elsewhere.css"]}`, 400, "adopt.outside")
			call("adopt", `{"from":["src/none.css"]}`, 404, "adopt.missing")
			call("adopt", `{"from":["src/components/ui/button.vue"]}`, 400, "adopt.type")
		})
	}
}

// Only the design folder of the tool is left aside: a project may keep its theme in one of that name.
func TestAdopt_looksInAFolderOfTheProjectThatIsAlsoCalledDesign(t *testing.T) {
	p := newProject(t)
	p.put("src/design/theme.css", "@theme{--color-brand:#123456}")
	got := do(t, "POST", p.url()+"/api/adopt", `{}`, p.authorised(map[string]string{"Content-Type": "application/json", "Accept": "text/plain"}))
	if got.status != 200 || !strings.Contains(got.body, "src/design/theme.css") {
		t.Errorf("%d %s", got.status, got.body)
	}
}

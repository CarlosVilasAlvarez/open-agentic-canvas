package tailwind_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/tailwind"
)

func TestRead_writesTheThemeAsVariables(t *testing.T) {
	const theme = `{
  theme: {
    colors: { brand: { DEFAULT: 'hsl(var(--brand))', 50: '#eef', dark_mode: 'rgb(var(--x) / <alpha-value>)' } },
    extend: {
      spacing: { '0.5': '2px', 18: '4.5rem' },
      borderRadius: { DEFAULT: '4px', lg: 'var(--radius)' },
      fontFamily: { sans: ['Inter Var', 'sans-serif'], mono: 'monospace' },
      fontSize: { xl: ['1.25rem', { lineHeight: '1.75rem' }], huge: '4rem' },
      boxShadow: { card: ['0 1px 2px #000', '0 0 1px #000'] },
      screens: { '3xl': '1800px', tall: { min: '900px' } },
      keyframes: { spin: { to: { transform: 'rotate(1turn)' } } },
    },
  },
}`
	const want = ":root{--color-brand:hsl(var(--brand));--color-brand-50:#eef;--color-brand-dark-mode:rgb(var(--x));" +
		"--spacing-0-5:2px;--spacing-18:4.5rem;--radius-default:4px;--radius-lg:var(--radius);" +
		"--font-sans:'Inter Var', sans-serif;--font-mono:monospace;--text-xl:1.25rem;--text-huge:4rem;" +
		"--shadow-card:0 1px 2px #000, 0 0 1px #000;--breakpoint-3xl:1800px;--breakpoint-tall:900px;}\n"
	wrappers := map[string]string{
		"export default":       "export default " + theme,
		"module.exports":       "/** @type {import('tailwindcss').Config} */\nmodule.exports = " + theme,
		"a typed constant":     "import type { Config } from 'tailwindcss'\nconst config: Config = " + theme + "\nexport default config",
		"satisfies and a call": "export default defineConfig(" + theme + " satisfies Config)",
		"a wrapped constant":   "const c = " + theme + " as const;\nmodule.exports = withUt(c)",
	}
	for name, source := range wrappers {
		got, ok := tailwind.Read(source)
		if !ok || got.CSS != want || len(got.Skipped) != 0 {
			t.Errorf("%s: %v %q %v", name, ok, got.CSS, got.Skipped)
		}
	}
}

func TestRead_namesWhatItWouldHaveToRun(t *testing.T) {
	got, ok := tailwind.Read(`const { fontFamily } = require('tailwindcss/defaultTheme')
module.exports = {
  presets: [require('./preset')],
  theme: {
    spacing: (theme) => ({ a: '1px' }),
    ...shared,
    extend: {
      colors: { ...colors, primary: colors.blue[500], ok: '#0f0', bad: 'a;b' },
      fontFamily: { sans: ['Inter', ...fontFamily.sans] },
      borderRadius: radii,
    },
  },
}`)
	want := []string{
		"presets", "theme.spacing", "theme....shared", "theme.extend.colors....colors", "theme.extend.colors.primary",
		"theme.extend.colors.bad", "theme.extend.fontFamily.sans (part of the list)", "theme.extend.borderRadius",
	}
	if !ok || !slices.Equal(got.Skipped, want) {
		t.Errorf("%v %q", ok, got.Skipped)
	}
	if got.CSS != ":root{--color-ok:#0f0;--font-sans:Inter;}\n" {
		t.Errorf("css %q", got.CSS)
	}
}

func TestRead_saysWhenNoObjectIsExported(t *testing.T) {
	for _, source := range []string{
		"", "export default makeConfig", "module.exports = require('./base')", "export default config",
		"const x const x const x\nexport default x", strings.Repeat("export default a(", 1000),
	} {
		if _, ok := tailwind.Read(source); ok {
			t.Errorf("read %.40q", source)
		}
	}
}

func TestRead_takesManyUnreadableValuesInLinearTime(t *testing.T) {
	var source strings.Builder
	source.WriteString("module.exports={theme:{colors:{")
	for i := range 100_000 {
		fmt.Fprintf(&source, "a%d:x,", i)
	}
	source.WriteString("}}}")
	started := time.Now()
	got, ok := tailwind.Read(source.String())
	if took := time.Since(started); !ok || len(got.Skipped) == 0 || took > 2*time.Second {
		t.Errorf("%v, %d names in %s", ok, len(got.Skipped), took)
	}
}

package uikit_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/uikit"
)

func line(c uikit.Component) string {
	parts := []string{c.Name}
	for _, v := range c.Variants {
		parts = append(parts, v.Name+"="+strings.Join(v.Options, "|"))
	}
	return strings.Join(append(parts, strings.Join(c.Props, ",")), " ")
}

func TestIsFile_takesTheMarkupUnderComponentFolders(t *testing.T) {
	tests := map[string]bool{
		"src/components/ui/button.tsx": true, "components/Card.vue": true, "lib/ui/x.svelte": true,
		"app/components/a.jsx": true, "src/pages/home.tsx": false, "components/util.ts": false,
		"components/a.test.tsx": false, "components/a.stories.tsx": false, "ui.tsx": false,
	}
	for path, want := range tests {
		if uikit.IsFile(path) != want {
			t.Errorf("%s: %v", path, !want)
		}
	}
	if !uikit.Primitive("src/components/ui/a.tsx") || uikit.Primitive("src/components/a.tsx") {
		t.Error("only the ui folder holds base pieces")
	}
}

func TestParse_readsVariantsAndProps(t *testing.T) {
	tests := []struct{ name, file, source, want string }{
		{"cva and a forwarded ref", "ui/button.tsx", `
const styles = cva("a", { variants: { variant: { default: "x", ghost: "y" }, size: { sm: "", "icon-lg": "" } }, defaultVariants: { size: "sm" } })
export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement>, VariantProps<typeof styles> {
  asChild?: boolean
}
const Button = React.forwardRef<HTMLButtonElement, ButtonProps>(({ className, variant, size, asChild = false, ...props }, ref) => <b>Don't</b>)`,
			"button variant=default|ghost size=sm|icon-lg asChild"},
		{"a type alias", "components/tag.tsx", `type TagProps = { label: string; onPick?: (id: string) => void; meta: { a: 1 } }`,
			"tag label,onPick,meta"},
		{"destructured parameters", "components/row/index.tsx", `export function Row({ title, count: total = 0, items = [a, b], children }: Props) {}`,
			"row title,count,items"},
		{"an arrow component", "components/nav.jsx", `export const Nav = ({ links, active }) => links.map(({ href }) => href)`,
			"nav links,active"},
		{"Vue with a type", "components/Dialog.vue", `<template>It's</template><script setup lang="ts">defineProps<{ title: string; open?: boolean }>()</script>`,
			"Dialog title,open"},
		{"Vue with an object", "components/A.vue", `<script setup>const p = defineProps({ size: String, tone: { type: String } })</script>`,
			"A size,tone"},
		{"Vue with a list", "components/B.vue", `<script>defineProps(['a', 'b'])</script>`, "B a,b"},
		{"Svelte 4", "components/C.svelte", `<script>export let value; export let hint = ''</script><p>{value}</p>`, "C value,hint"},
		{"Svelte 5", "components/D.svelte", `<script lang="ts">let { open = $bindable(false), label, ...rest }: Props = $props(); let { x } = other</script>`,
			"D open,label"},
		{"nothing to read", "components/e.tsx", "export default () => null", "e "},
	}
	for _, test := range tests {
		if got := line(uikit.Parse(test.file, test.source)); got != test.want {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}

func TestParse_takesHostileInputInLinearTime(t *testing.T) {
	for _, piece := range []string{
		"const {a} ", "function A({", "type AProps ", "variants: {a: ", "forwardRef(", "defineProps<{", "<script", "let {",
	} {
		source := strings.Repeat(piece, 50_000)
		for _, file := range []string{"components/a.tsx", "components/a.vue"} {
			started := time.Now()
			uikit.Parse(file, source)
			if took := time.Since(started); took > 2*time.Second {
				t.Errorf("%q in %s took %s", piece, file, took)
			}
		}
	}
}

// The listing goes to an agent: a file cannot fill it, nor take for ever to be read.
func TestParse_boundsTheVariantsOfAComponent(t *testing.T) {
	var source strings.Builder
	source.WriteString("const v = cva('', { variants: {")
	for i := range 80_000 {
		fmt.Fprintf(&source, "a%d:{x:1},", i)
	}
	source.WriteString("} })")
	started := time.Now()
	got := uikit.Parse("components/a.tsx", source.String())
	if took := time.Since(started); len(got.Variants) != 12 || took > 2*time.Second {
		t.Errorf("%d variants in %s", len(got.Variants), took)
	}
}

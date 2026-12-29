package editing_test

import (
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"
)

func withVariants(t *testing.T) fixture {
	t.Helper()
	f := start(t, map[string]string{"boards/cart.html": page, "canvas.json": canvasWith(cartFrame)})
	out, err := f.service.Variants(ctx, editing.VariantsInput{Target: "cart", Labels: []string{"Calm", "Bold"}})
	f.ok(err)
	has(t, out.Frames, "cart-a", "cart-b", "cart-c")
	return f
}

func TestVariants_putsCopiesNextToTheBoardForThePersonToChoose(t *testing.T) {
	f := withVariants(t)
	f.file("boards/cart-b.html", page)
	f.file("boards/cart-c.html", page)
	contains(t, f.disk.Text("canvas.json"), `"id": "cart-variants"`, `"choose": true`, `"A · As it was"`, `"B · Calm"`, `"C · Bold"`)
	f.committed(2, "variants")
	_, err := f.service.Variants(ctx, editing.VariantsInput{Target: "cart", Labels: []string{"Loud"}})
	f.ok(err)
	f.file("boards/cart-d.html", page)
	if got := strings.Count(f.disk.Text("canvas.json"), `"cart-variants"`); got != 1 {
		t.Errorf("%d sections of variants", got)
	}
}

func TestVariants_theWinnerTakesTheNameOfTheBoard(t *testing.T) {
	for _, in := range []editing.VariantsInput{{Keep: "cart-b"}, {Target: "cart", Keep: "B"}} {
		f := withVariants(t)
		f.disk.Put("boards/cart-b.html", []byte(`<main>winner</main>`))
		err := f.workspace.CatchUp(ctx)
		f.ok(err)
		_, err = f.service.Variants(ctx, in)
		f.ok(err)
		f.file("boards/cart.html", `<main>winner</main>`)
		f.file("boards/cart-b.html", "")
		f.file("boards/cart-c.html", "")
		if text := f.disk.Text("canvas.json"); strings.Contains(text, "variants") || !strings.Contains(text, `"cart"`) {
			t.Error(text)
		}
	}
}

func TestVariants_whenNothingWasBetterTheBoardStays(t *testing.T) {
	f := withVariants(t)
	_, err := f.service.Variants(ctx, editing.VariantsInput{Keep: "cart-a"})
	f.ok(err)
	f.file("boards/cart.html", page)
	f.file("boards/cart-b.html", "")
}

func TestVariants_faults(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": page, "components/tag.html": "<b>x</b>", "canvas.json": canvasWith(cartFrame)})
	for _, c := range []struct {
		in   editing.VariantsInput
		code string
	}{
		{editing.VariantsInput{}, "variants.input"},
		{editing.VariantsInput{Target: "cart"}, "variants.input"},
		{editing.VariantsInput{Target: "cart", Keep: "b", Labels: []string{"x"}}, "variants.input"},
		{editing.VariantsInput{Target: "c-tag", Labels: []string{"x"}}, "variants.input"},
		{editing.VariantsInput{Target: "cart", Labels: make([]string, 26)}, "variants.input"},
		{editing.VariantsInput{Keep: "cart"}, "variants.input"},
	} {
		_, err := f.service.Variants(ctx, c.in)
		f.fails(err, c.code, "")
	}
	f.file("boards/cart-b.html", "")
}

// The section is named after its board: left behind, keeping a copy would delete the renamed one.
func TestVariants_canBeKeptAfterTheBoardIsRenamed(t *testing.T) {
	f := withVariants(t)
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "cart", To: "basket"})
	f.ok(err)
	contains(t, f.disk.Text("canvas.json"), `"id": "basket-variants"`)
	_, err = f.service.Variants(ctx, editing.VariantsInput{Keep: "cart-b"})
	f.ok(err)
	f.file("boards/basket.html", page)
	f.file("boards/cart.html", "")
	f.file("boards/cart-b.html", "")
	contains(t, f.disk.Text("canvas.json"), `"board": "basket"`)
}

func TestVariants_canBeMadeAfterABoardWithVariantsIsRenamed(t *testing.T) {
	f := withVariants(t)
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "cart", To: "basket"})
	f.ok(err)
	_, err = f.service.Variants(ctx, editing.VariantsInput{Target: "basket", Labels: []string{"Loud"}})
	f.ok(err)
}

func TestVariants_needsTheBoardThatTheWinnerBecomes(t *testing.T) {
	f := start(t, map[string]string{
		"boards/a.html": page, "boards/b.html": page,
		"canvas.json": `{"pages":[{"id":"main","sections":[{"id":"gone-variants","choose":true,"frames":[{"id":"a","board":"a","size":"phone"},{"id":"b","board":"b","size":"phone"}]}]}]}`,
	})
	_, err := f.service.Variants(ctx, editing.VariantsInput{Keep: "b"})
	f.fails(err, "variants.input", "")
	f.file("boards/a.html", page)
}

func TestVariants_leavesABoardThatIsNoVariantAlone(t *testing.T) {
	f := withVariants(t)
	f.disk.Put("boards/promo.html", []byte(page))
	text := f.disk.Text("canvas.json")
	f.disk.Put("canvas.json", []byte(strings.Replace(text, `"id": "cart-b"`, `"id": "promo", "board": "promo", "size": "phone" }, { "id": "cart-b"`, 1)))
	f.ok(f.workspace.CatchUp(ctx))
	_, err := f.service.Variants(ctx, editing.VariantsInput{Keep: "cart-b"})
	f.ok(err)
	f.file("boards/promo.html", page)
	f.file("boards/cart-c.html", "")
}

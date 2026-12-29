package editing_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/editing"
)

const cart = `<style>.a { color: red }</style>
<main>
  <h1>Your cart</h1>
  <ul data-id="list">
    <li data-id="one">One</li>
  </ul>
  <p>Total</p>
  <p>Total</p>
  <img data-id="pic" src="assets/a.png">
  <c-button data-id="pay" label="Pay"></c-button>
</main>
`

const button = `<script type="application/json" data-props>{"label": "Go"}</script>
<button><span data-id="label">{{label}}</span></button>
`

type changes = []editing.Change

func TestEdit_changes(t *testing.T) {
	cases := []struct {
		name, in string
		changes  changes
		want     string
		added    []string
	}{
		{"text pins the derived name",
			"<main>\n  <h1>\n    Your cart\n  </h1>\n</main>",
			changes{{At: "h1-your-cart", Text: ptr("My <bag>")}},
			"<main>\n  <h1 data-id=\"h1-your-cart\">\n    My &lt;bag&gt;\n  </h1>\n</main>", nil},
		{"an insert before pins the shifted sibling",
			"<main>\n  <p>Total</p>\n</main>",
			changes{{At: "p-total", Before: ptr("<p>Total</p>")}},
			"<main>\n  <p>Total</p>\n  <p data-id=\"p-total\">Total</p>\n</main>",
			[]string{"cart/p-total-2"}},
		{"attrs, style and class",
			`<main><a data-id="go" href="x" hidden style="color: red; width: {{w}}px" class="a b">x</a></main>`,
			changes{{At: "go", Attrs: map[string]any{"href": "board:cart", "hidden": nil, "disabled": true, "title": `a "b"`},
				Style: map[string]any{"color": nil, "gap": float64(2), "width": "1px"}, Class: "+c -a"}},
			`<main><a data-id="go" href="board:cart" style="width: 1px; gap: 2" class="b c" disabled title="a &quot;b&quot;">x</a></main>`, nil},
		{"an emptied style and class go away",
			`<main><b data-id="x" style="color: red" class="a">x</b></main>`,
			changes{{At: "x", Style: map[string]any{"color": nil}, Class: "-a"}},
			`<main><b data-id="x">x</b></main>`, nil},
		{"insert inside and around, then use the new names",
			"<main>\n  <ul data-id=\"list\">\n    <li data-id=\"one\">One</li>\n  </ul>\n</main>",
			changes{
				{At: "list", Append: ptr("<li data-id=\"three\">\n  Three\n</li>")},
				{At: "three", Before: ptr(`<li data-id="two">Two</li>`)},
				{At: "list", Prepend: ptr(`<li data-id="zero">Zero</li>`)},
				{At: "one", After: ptr(`<li data-id="half">Half</li>`)},
			},
			"<main>\n  <ul data-id=\"list\">\n    <li data-id=\"zero\">Zero</li>\n    <li data-id=\"one\">One</li>\n    <li data-id=\"half\">Half</li>\n    <li data-id=\"two\">Two</li>\n    <li data-id=\"three\">\n      Three\n    </li>\n  </ul>\n</main>",
			[]string{"cart/zero", "cart/half", "cart/two", "cart/three"}},
		{"append to an empty element and inline content",
			"<main>\n  <ul data-id=\"list\"></ul>\n  <p data-id=\"p\">a<b data-id=\"b\">b</b></p>\n</main>",
			changes{
				{At: "list", Append: ptr(`<li data-id="one">One</li>`)},
				{At: "p", Append: ptr(`<i data-id="i">i</i>`)},
				{At: "b", Before: ptr(`<u data-id="u">u</u>`)},
			},
			"<main>\n  <ul data-id=\"list\">\n    <li data-id=\"one\">One</li>\n  </ul>\n  <p data-id=\"p\">a<u data-id=\"u\">u</u><b data-id=\"b\">b</b><i data-id=\"i\">i</i></p>\n</main>",
			[]string{"cart/one", "cart/u", "cart/i"}},
		{"html keeps the data-id",
			"<main>\n  <p data-id=\"a\">A</p>\n</main>",
			changes{{At: "a", HTML: ptr("<div>\n  <b>B</b>\n</div>")}},
			"<main>\n  <div data-id=\"a\">\n    <b>B</b>\n  </div>\n</main>",
			[]string{"cart/a", "cart/b"}},
		{"remove takes its line",
			"<main>\n  <p data-id=\"a\">A</p>\n  <p data-id=\"b\">B</p><i data-id=\"c\">C</i>\n</main>",
			changes{{At: "a", Remove: true}, {At: "c", Remove: true}},
			"<main>\n  <p data-id=\"b\">B</p>\n</main>", nil},
		{"move keeps the source and the names inside",
			"<main>\n  <div data-id=\"box\">\n    <p>Hi</p>\n  </div>\n  <section data-id=\"s\">\n  </section>\n</main>",
			changes{{At: "box", Move: &editing.Move{Into: "s"}}, {At: "p-hi", Text: ptr("Bye")}},
			"<main>\n  <section data-id=\"s\">\n    <div data-id=\"box\">\n      <p data-id=\"p-hi\">Bye</p>\n    </div>\n  </section>\n</main>", nil},
		{"move before and after",
			"<main>\n  <p data-id=\"a\">A</p>\n  <p data-id=\"b\">B</p>\n  <p data-id=\"c\">C</p>\n</main>",
			changes{{At: "c", Move: &editing.Move{Before: "a"}}, {At: "a", Move: &editing.Move{After: "b"}}},
			"<main>\n  <p data-id=\"c\">C</p>\n  <p data-id=\"b\">B</p>\n  <p data-id=\"a\">A</p>\n</main>", nil},
		{"find and replace keep names valid for later changes",
			"<main><p class=\"x\">Hi</p><p data-id=\"b\">B B</p></main>",
			changes{{Find: `class="x"`, Replace: ptr(`class="y"`)}, {Find: "B", Replace: ptr("C"), All: true}, {At: "p-hi", Attrs: map[string]any{"title": "t"}}},
			"<main><p class=\"y\" title=\"t\" data-id=\"p-hi\">Hi</p><p data-id=\"b\">C C</p></main>", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := start(t, map[string]string{"boards/cart.html": c.in})
			out, err := f.service.Edit(ctx, editing.EditInput{Target: "cart", Changes: c.changes})
			f.ok(err)
			f.file("boards/cart.html", c.want)
			has(t, out.Elements, c.added...)
			f.committed(2, "edit")
		})
	}
}

func TestEdit_usesTheElementOfTheTargetAndAddresses(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": cart, "components/button.html": button})
	out, err := f.service.Edit(ctx, editing.EditInput{Target: "cart/one", Changes: changes{{Text: ptr("Uno")}, {At: "cart/pay:0", Attrs: map[string]any{"label": "Buy"}}}})
	f.ok(err)
	contains(t, out.Text(), "rev 2: boards/cart.html")
	contains(t, f.disk.Text("boards/cart.html"), `<li data-id="one">Uno</li>`, `label="Buy"`)
	_, err = f.service.Edit(ctx, editing.EditInput{Target: "c-button", Changes: changes{{At: "c-button/label", Class: "+big"}}})
	f.ok(err)
	contains(t, f.disk.Text("components/button.html"), `<span data-id="label" class="big">`)
}

func TestEdit_faults(t *testing.T) {
	files := map[string]string{"boards/cart.html": cart, "components/button.html": button, "styles.css": "a{}\nb{}\n"}
	text := ptr("x")
	cases := []struct {
		target  string
		changes changes
		code    string
		says    string
	}{
		{"cart", nil, "edit.change", "no changes"},
		{"cart", changes{{At: "one"}}, "edit.change", "does nothing"},
		{"cart", changes{{Find: "a", Text: text}}, "edit.change", "mixed"},
		{"cart", changes{{Find: "a"}}, "edit.change", "together"},
		{"cart", changes{{At: "one", Remove: true, Text: text}}, "edit.change", "alone"},
		{"cart", changes{{At: "one", HTML: text, Text: text}}, "edit.change", "replaces"},
		{"nope", changes{{Text: text}}, "target.missing", "cart"},
		{"tokens.json", changes{{Find: "a", Replace: text}}, "file.missing", "write tokens.json"},
		{"styles.css", changes{{At: "one", Text: text}}, "edit.not_markup", "find and replace"},
		{"cart", changes{{Text: text}}, "edit.change", "which element"},
		{"cart", changes{{At: "on", Text: text}}, "element.missing", "one"},
		{"cart", changes{{At: "pay/label", Text: text}}, "element.in_component", "c-button/label"},
		{"cart", changes{{At: "one", Remove: true}, {At: "one", Text: text}}, "edit.removed", "earlier change"},
		{"cart", changes{{At: "list", Text: text}}, "edit.has_children", "html"},
		{"cart", changes{{At: "pic", Text: text}}, "edit.no_content", "<img>"},
		{"cart", changes{{At: "pic", Append: text}}, "edit.no_content", "<img>"},
		{"cart", changes{{At: "one", Attrs: map[string]any{"a b": "1"}}}, "edit.attribute", "a b"},
		{"cart", changes{{At: "one", Class: "big"}}, "edit.class", "+big"},
		{"cart", changes{{At: "one", Move: &editing.Move{}}}, "edit.move", "exactly one"},
		{"cart", changes{{At: "list", Move: &editing.Move{Into: "one"}}}, "edit.move", "itself"},
		{"cart", changes{{At: "one", Move: &editing.Move{Into: "gone"}}}, "element.missing", "gone"},
		{"cart", changes{{At: "one", Move: &editing.Move{Into: "pic"}}}, "edit.no_content", "<img>"},
		{"cart", changes{{At: "one", After: ptr("<li>")}}, "markup.unclosed", "html:1:1"},
		{"cart", changes{{At: "one", After: ptr(" ")}}, "edit.change", "empty"},
		{"cart", changes{{At: "one", HTML: ptr("<p>")}}, "markup.unclosed", "html"},
		{"cart", changes{{At: "one", Attrs: map[string]any{"data-id": "pic"}}}, "board.duplicate_id", "pic"},
		{"cart", changes{{Find: "Totals", Replace: text}}, "edit.not_found", "<p>Total</p>"},
		{"cart", changes{{Find: "Total", Replace: text}}, "edit.ambiguous", "2 times in boards/cart.html, on lines 7, 8"},
	}
	for _, c := range cases {
		f := start(t, files)
		_, err := f.service.Edit(ctx, editing.EditInput{Target: c.target, Changes: c.changes})
		f.fails(err, c.code, c.says)
		f.file("boards/cart.html", cart)
	}
}

func TestEdit_repairsABrokenFile(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": "<main><p>x</main>"})
	_, err := f.service.Edit(ctx, editing.EditInput{Target: "cart", Changes: changes{{At: "p-x", Remove: true}}})
	f.fails(err, "markup.unclosed", "boards/cart.html")
	_, err = f.service.Edit(ctx, editing.EditInput{Target: "cart", Changes: changes{{Find: "x", Replace: ptr("x</p>")}}})
	f.ok(err)
	f.file("boards/cart.html", "<main><p>x</p></main>")
}

func TestEdit_refusesAnElementForFindAndReplace(t *testing.T) {
	f := start(t, map[string]string{"boards/a.html": `<main><p data-id="x">A</p><p>B</p></main>`})
	_, err := f.service.Edit(ctx, editing.EditInput{Target: "a", Changes: []editing.Change{{At: "x", Find: "B", Replace: ptr("Q")}}})
	f.fails(err, "edit.change", "at")
}

package editing_test

import (
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"
)

var shop = map[string]string{
	"canvas.json": canvasWith(cartFrame + `,{"id":"cart-error","board":"cart","size":"phone"},{"id":"home","board":"home","size":"phone"}`),
	"boards/cart.html": `<main><c-button data-id="pay" data-on-click="replay('row'); go('cart')"></c-button>` +
		`<p data-id="row" data-on-click="scroll(&quot;row&quot;); focus('row')">x</p></main>`,
	"boards/home.html": `<main><a data-id="open" href="board:cart" data-on-click="x = 1; go('cart', 'fade')">Cart</a>` +
		`</main><script>oac.go("cart")</script>`,
	"components/button.html": `<button data-on-click="go('cart')"><slot>cart</slot></button>`,
	"flows/buy.json":         `{"start":"cart-error","steps":[{"tap":"row"},{"go":"home"},{"tap":"row"},{"tap":"open"},{"scroll":"row"},{"expect":"cart"}]}`,
}

func TestRename_board(t *testing.T) {
	f := start(t, shop)
	out, err := f.service.Rename(ctx, editing.RenameInput{Target: "cart", To: "bag"})
	f.ok(err)
	f.committed(2, "rename")
	f.file("boards/cart.html", "")
	contains(t, f.disk.Text("boards/bag.html"), "go('bag')")
	f.file("boards/home.html", `<main><a data-id="open" href="board:bag" data-on-click="x = 1; go('bag', 'fade')">Cart</a></main><script>oac.go("bag")</script>`)
	f.file("components/button.html", `<button data-on-click="go('bag')"><slot>cart</slot></button>`)
	has(t, out.ChangedFrames, "bag", "bag-error")
	contains(t, f.disk.Text("canvas.json"), `"id": "bag-error"`)
	contains(t, f.disk.Text("flows/buy.json"), `"start": "bag-error"`, `"expect": "bag"`)
}

func TestRename_component(t *testing.T) {
	f := start(t, shop)
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "c-button", To: "c-action"})
	f.ok(err)
	f.file("components/button.html", "")
	f.file("components/action.html", shop["components/button.html"])
	contains(t, f.disk.Text("boards/cart.html"), `<c-action data-id="pay" data-on-click="replay('row'); go('cart')"></c-action>`)
}

func TestRename_flow(t *testing.T) {
	f := start(t, shop)
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "flows/buy.json", To: "purchase"})
	f.ok(err)
	f.file("flows/purchase.json", shop["flows/buy.json"])
	f.file("flows/buy.json", "")
}

func TestRename_element(t *testing.T) {
	f := start(t, shop)
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "cart/row", To: "line"})
	f.ok(err)
	f.file("boards/cart.html", `<main><c-button data-id="pay" data-on-click="replay('line'); go('cart')"></c-button>`+
		`<p data-id="line" data-on-click="scroll(&quot;line&quot;); focus('line')">x</p></main>`)
	contains(t, f.disk.Text("flows/buy.json"), "\"tap\": \"line\"\n    },\n    {\n      \"go\": \"home\"", "\"tap\": \"row\"", `"scroll": "line"`)
}

func TestRename_derivedElementOfAComponent(t *testing.T) {
	f := start(t, map[string]string{"components/card.html": `<div><p>Hi</p></div>`})
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "c-card/p-hi", To: "greeting"})
	f.ok(err)
	f.file("components/card.html", `<div><p data-id="greeting">Hi</p></div>`)
}

func TestRename_faults(t *testing.T) {
	cases := []struct{ target, to, code string }{
		{"nope", "x", "target.missing"},
		{"cart", "home", "rename.exists"},
		{"cart", "c-x", "rename.name"},
		{"cart", "A B", "rename.name"},
		{"cart-error", "x", "rename.target"},
		{"tokens.json", "x", "rename.target"},
		{"cart/nope", "x", "element.missing"},
		{"cart/row", "pay", "rename.exists"},
		{"cart/row", "a b", "rename.name"},
	}
	for _, c := range cases {
		f := start(t, shop)
		_, err := f.service.Rename(ctx, editing.RenameInput{Target: c.target, To: c.to})
		f.fails(err, c.code, "")
		f.file("boards/cart.html", shop["boards/cart.html"])
	}
}

func TestRename_tellsElementsFromBoardsOfTheSameName(t *testing.T) {
	files := map[string]string{
		"boards/a.html":     `<main><p data-id="total">1</p><button data-id="pay" data-on-click="go('pay')">Pay</button></main>`,
		"boards/pay.html":   `<main><button data-id="pay">Pay</button></main>`,
		"flows/f.json":      `{"start":"a","steps":[{"expect":"total","text":"1"},{"tap":"pay"},{"expect":"pay"},{"tap":"pay"}]}`,
		"boards/total.html": `<main>t</main>`,
	}
	f := start(t, files)
	_, err := f.service.Rename(ctx, editing.RenameInput{Target: "total", To: "sum"})
	f.ok(err)
	f.file("flows/f.json", files["flows/f.json"])

	f = start(t, files)
	_, err = f.service.Rename(ctx, editing.RenameInput{Target: "pay/pay", To: "confirm"})
	f.ok(err)
	contains(t, f.disk.Text("flows/f.json"), `"expect": "pay"`, `"tap": "confirm"`)
}

func TestRename_followsRepeatedAndInnerAddresses(t *testing.T) {
	files := map[string]string{
		"boards/a.html": `<main><ul><li data-each="i in app.items"><button data-id="more">+</button></li></ul>` +
			`<c-card data-id="box"></c-card></main>`,
		"components/card.html":   `<div><c-button data-id="pay"></c-button></div>`,
		"components/button.html": `<button><span data-id="label">x</span></button>`,
		"flows/f.json":           `{"start":"a","steps":[{"tap":"more:1"},{"tap":"a/more:0"},{"tap":"box/pay/label"},{"scroll":"box/pay"}]}`,
	}
	for target, want := range map[string][]string{
		"a/more":         {`"tap": "plus:1"`, `"tap": "a/plus:0"`},
		"a/box":          {`"tap": "new/pay/label"`, `"scroll": "new/pay"`},
		"c-card/pay":     {`"tap": "box/new/label"`, `"scroll": "box/new"`},
		"c-button/label": {`"tap": "box/pay/new"`},
	} {
		f := start(t, files)
		to := "new"
		if target == "a/more" {
			to = "plus"
		}
		_, err := f.service.Rename(ctx, editing.RenameInput{Target: target, To: to})
		f.ok(err)
		contains(t, f.disk.Text("flows/f.json"), want...)
	}
}

func TestRename_refusesWhenAFileThatMayReferToItCannotBeRead(t *testing.T) {
	files := map[string]string{
		"boards/a.html":          `<main><c-button></c-button></main>`,
		"boards/bad.html":        `<main><c-button></c-button><p></div></main>`,
		"components/button.html": `<button>x</button>`,
		"flows/f.json":           `{"start":"a","steps":[{"tap":"row"}`,
		"boards/b.html":          `<main><p data-id="row">x</p></main>`,
	}
	for target, path := range map[string]string{"c-button": "boards/bad.html", "a": "", "b/row": "flows/f.json"} {
		f := start(t, files)
		_, err := f.service.Rename(ctx, editing.RenameInput{Target: target, To: "other"})
		if path == "" {
			continue
		}
		f.fails(err, "rename.unreadable", path)
		f.file("boards/a.html", files["boards/a.html"])
	}
}

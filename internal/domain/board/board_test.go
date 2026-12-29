package board_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

func parse(t *testing.T, text string) *board.Board {
	t.Helper()
	b, err := board.Parse("cart", "boards/cart.html", text)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func components(t *testing.T, files map[string]string) map[string]*board.Component {
	t.Helper()
	parsed := map[string]*board.Component{}
	for name, text := range files {
		c, err := board.ParseComponent(name, "components/"+name+".html", text)
		if err != nil {
			t.Fatal(err)
		}
		parsed[name] = c
	}
	return parsed
}

func codeOf(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func TestParse_namesEveryElement(t *testing.T) {
	b := parse(t, `<style>.a{}</style>
<main class="cart wide">
  <h1>Your cart is nearly ready to go</h1>
  <button>Pay</button><button>Pay</button><button data-id="pay">Pay now</button>
  <input name="email"><img alt="A mug" src="assets/mug.png"><p>{{total}}</p>
  <c-button label="Añadir más"></c-button><svg><path d="M0 0"/></svg>
</main>`)
	want := []string{"main-cart", "h1-your-cart-is-nearly", "button-pay", "button-pay-2", "pay",
		"input-email", "img-a-mug", "p", "button-anadir-mas", "svg", "path"}
	if got := b.Names(); !slices.Equal(got, want) {
		t.Errorf("names = %q", got)
	}
	node, ok := b.Element("pay")
	if !ok || node.InnerText() != "Pay now" {
		t.Errorf("pay = %v", node)
	}
}

func TestParse_findsLinks(t *testing.T) {
	b := parse(t, `<main><a data-id="back" href="board:home" data-transition="none">Home</a>
<button data-id="pay" data-on-click="wait(3); go('receipt', 'modal')">Pay</button></main>`)
	want := []board.Link{{Element: "back", Board: "home", Transition: "none"}, {Element: "pay", Board: "receipt", Transition: "modal"}}
	if !slices.Equal(b.Links, want) {
		t.Errorf("links = %+v", b.Links)
	}
}

func TestParse_rejects(t *testing.T) {
	cases := map[string]string{
		`<p data-id="a">x</p><p data-id="a">y</p>`:                     "board.duplicate_id",
		`<p data-id="a b">x</p>`:                                       "board.id",
		`<p>{{1 +}}</p>`:                                               "board.expression",
		`<p data-if="a b">x</p>`:                                       "board.expression",
		`<p data-each="items">x</p>`:                                   "board.expression",
		`<p data-on-click="fly()">x</p>`:                               "board.expression",
		`<script type="application/json" data-state>{</script><p></p>`: "board.state",
		`<script type="application/json" data-state>{"a":{"is":"1+"}}</script><p></p>`: "board.state",
		`<style>p{}</style>`: "board.empty",
	}
	for text, code := range cases {
		_, err := board.Parse("cart", "boards/cart.html", text)
		if codeOf(err) != code {
			t.Errorf("%s: got %v, want %s", text, err, code)
		}
		if err != nil && !strings.Contains(err.Error(), "boards/cart.html") {
			t.Errorf("%s: no file in %q", text, err)
		}
	}
}

const button = `<script type="application/json" data-props>
{"label": "Button", "variant": {"values": ["primary", "quiet"], "default": "primary"}, "disabled": false}</script>
<style>.button{color:red} @keyframes spin{to{rotate:1turn}}</style>
<button class="button {{variant}}" disabled="{{disabled}}"><slot name="icon"></slot><span data-id="label">{{label}}</span><slot>!</slot></button>`

func TestExpand_components(t *testing.T) {
	kit := board.Kit{Components: components(t, map[string]string{
		"button": button,
		"list": `<script type="application/json" data-props>{"items":["a"],"title":"","picked":""}</script>
<ul><li data-id="row" data-each="item, i in items" data-if="item != 'no'">{{i}} {{item}}{{title}}</li><li data-if="title">T</li><li data-each="tag in tags">{{tag}} {{title}}</li><li data-on-click="picked = title; go('{{title}}')">x</li></ul>`,
		"wrap": `<div><c-button label="in"></c-button></div>`,
	})}
	cases := map[string]struct{ text, want string }{
		"defaults and default slot": {`<c-button data-id="b"></c-button>`,
			`<button class="button primary" data-oid="cart/b" data-c="button"><span data-oid="cart/b/label">Button</span>!</button>`},
		"props, slots and root attributes": {`<c-button data-id="b" label="Pay &amp; go" variant="quiet" disabled class="big" data-on-click="n = 1"><i slot="icon">i</i> more</c-button>`,
			`<button class="button quiet big" disabled="" data-oid="cart/b" data-c="button" data-on-click="n = 1"><i data-oid="cart/i">i</i><span data-oid="cart/b/label">Pay &amp; go</span> more</button>`},
		"live props": {`<c-button data-id="b" label="Pay {{total}}" disabled="{{n == 0}}"></c-button>`,
			`<button class="button primary" disabled="{{(n == 0)}}" data-oid="cart/b" data-c="button"><span data-oid="cart/b/label">{{('' + 'Pay ' + (total))}}</span>!</button>`},
		"repeats and conditions": {`<c-list data-id="l" items='["x","no","y"]' title="t"></c-list>`,
			`<ul data-oid="cart/l" data-c="list"><li data-oid="cart/l/row:0">0 xt</li><li data-oid="cart/l/row:2">2 yt</li><li data-oid="cart/l/li-t">T</li>` +
				`<li data-oid="cart/l/li" data-each="tag in tags">{{tag}} t</li><li data-on-click="picked = 't'; go('t')" data-oid="cart/l/li-x">x</li></ul>`},
		"nested": {`<c-wrap data-id="w" data-if="open"></c-wrap>`,
			`<div data-oid="cart/w" data-c="wrap" data-if="open"><button class="button primary" data-oid="cart/w/button-in" data-c="button"><span data-oid="cart/w/button-in/label">in</span>!</button></div>`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			built, err := parse(t, c.text).Expand(kit)
			if err != nil {
				t.Fatal(err)
			}
			if got := markup.Render(built.Content); got != c.want {
				t.Errorf("got\n%s\nwant\n%s", got, c.want)
			}
		})
	}
}

func TestExpand_rejects(t *testing.T) {
	kit := board.Kit{Components: components(t, map[string]string{
		"button": button, "a": `<p><c-b></c-b></p>`, "b": `<i><c-a></c-a></i>`,
	})}
	cases := map[string]string{
		`<c-nope></c-nope>`:                    "component.missing",
		`<c-button size="1"></c-button>`:       "component.unknown_prop",
		`<c-button variant="loud"></c-button>`: "component.prop_value",
		`<c-a></c-a>`:                          "component.circular",
	}
	for text, code := range cases {
		_, err := parse(t, text).Expand(kit)
		if codeOf(err) != code || !strings.Contains(err.Error(), ":1:") {
			t.Errorf("%s: got %v, want %s with its place", text, err, code)
		}
	}
}

func TestBuild_isACompleteDocument(t *testing.T) {
	kit := board.Kit{TokensCSS: ":root{--a:1}", Styles: "p{}", App: map[string]any{"user": "Ana"},
		Components: components(t, map[string]string{"button": button})}
	b := parse(t, `<script type="application/json" data-state>{"n":1}</script><style>.x{}</style><main><c-button></c-button></main><script>oac.go('x')</script>`)
	built, err := b.Build(kit, board.View{Frame: "cart-dark", Theme: "dark", State: map[string]any{"n": 2}, Size: canvas.Size{Width: 794, Auto: true}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<html data-theme="dark" data-oac-loading>`, `<script src="/_oac/board.js"></script>`, `"set":{"n":2}`, `"app":{"user":"Ana"}`,
		`@page{size:794px 1123px;margin:0}`, `:root{--a:1}`, `@keyframes spin`, `:where([data-c~="button"]).button`, `<style>.x{}</style>`,
		"<script>oacBoot()</script>\n<script data-design=\"\">oac.go('x')</script>",
	} {
		if !strings.Contains(built.HTML, want) {
			t.Errorf("no %s in\n%s", want, built.HTML)
		}
	}
	again, err := b.Build(kit, board.View{Frame: "cart-dark", Theme: "dark", State: map[string]any{"n": 2}, Size: canvas.Size{Width: 794, Auto: true}})
	if err != nil || again.HTML != built.HTML {
		t.Error("the same view builds a different document")
	}
}

func TestBuild_refusesChildrenThatNothingShows(t *testing.T) {
	cases := map[string]string{
		"text":       `<c-button>Pay</c-button>`,
		"named slot": `<c-button><i slot="icon">x</i></c-button>`,
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			button, err := board.ParseComponent("button", "components/button.html", `<button><slot name="end"></slot></button>`)
			if err != nil {
				t.Fatal(err)
			}
			b, err := board.Parse("cart", "boards/cart.html", text)
			if err != nil {
				t.Fatal(err)
			}
			_, err = b.Expand(board.Kit{Components: map[string]*board.Component{"button": button}})
			if codeOf(err) != "component.no_slot" {
				t.Errorf("err = %v", err)
			}
		})
	}
}

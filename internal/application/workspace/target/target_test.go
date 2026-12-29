package target_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace/target"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/testdoubles"
)

var design = map[string]string{
	"canvas.json": `{"pages":[{"id":"main","sections":[{"id":"s","frames":[
		{"id":"cart","board":"cart","size":"phone"},{"id":"cart-error","board":"cart","size":"phone"},
		{"id":"lost","board":"gone","size":"phone"}]}]}]}`,
	"boards/cart.html":       `<main><ul><li data-id="row" data-each="i in items">{{i}}</li></ul><c-button data-id="pay"></c-button></main>`,
	"components/button.html": `<button><c-icon data-id="icon"></c-icon><span data-id="label">Go</span></button>`,
	"components/icon.html":   `<svg><path data-id="shape"/></svg>`,
	"flows/buy.json":         `{"title":"Buy","start":"cart","steps":[]}`,
	"assets/logo.svg":        `<svg></svg>`,
}

func snapshot(t *testing.T, files map[string]string) *workspace.Snapshot {
	t.Helper()
	w, _, err := testdoubles.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	return w.Snapshot()
}

func faultOf(t *testing.T, err error) *fault.Error {
	t.Helper()
	f := new(fault.Error)
	if !errors.As(err, &f) {
		t.Fatalf("error = %v, want a fault", err)
	}
	return f
}

func TestResolve_findsFilesAndElements(t *testing.T) {
	s := snapshot(t, design)
	cases := []struct{ in, path, element, frame string }{
		{"cart", "boards/cart.html", "", "cart"},
		{"cart-error", "boards/cart.html", "", "cart-error"},
		{"cart/pay", "boards/cart.html", "pay", "cart"},
		{"c-button", "components/button.html", "", ""},
		{"c-button/label", "components/button.html", "label", ""},
		{"flows/buy.json", "flows/buy.json", "", ""},
		{"boards/cart.html", "boards/cart.html", "", ""},
		{"tokens.json", "tokens.json", "", ""},
		{"styles.css", "styles.css", "", ""},
		{"app.json", "app.json", "", ""},
		{"canvas.json", "canvas.json", "", ""},
		{"assets/logo.svg", "assets/logo.svg", "", ""},
	}
	for _, c := range cases {
		got, err := target.Resolve(s, c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		frame := ""
		if got.Frame != nil {
			frame = got.Frame.ID
		}
		if got.Path != c.path || got.Element != c.element || frame != c.frame {
			t.Errorf("%s = %+v frame %q", c.in, got, frame)
		}
	}
}

func TestResolve_faultsNameTheClosest(t *testing.T) {
	s := snapshot(t, design)
	cases := []struct{ in, code, fix string }{
		{"", "target.name", "cart/pay"},
		{"crt", "target.missing", "Closest names: cart"},
		{"c-buton", "component.missing", "c-button"},
		{"flows/by.json", "flow.missing", "flows/buy.json"},
		{"assets/lago.svg", "file.missing", "assets/logo.svg"},
		{"lost", "board.missing", "cart"},
	}
	for _, c := range cases {
		_, err := target.Resolve(s, c.in)
		if f := faultOf(t, err); f.Code != c.code || !strings.Contains(f.Fix, c.fix) {
			t.Errorf("%s: %s %q", c.in, f.Code, f.Fix)
		}
	}
	_, err := target.Resolve(snapshot(t, nil), "cart")
	if f := faultOf(t, err); !strings.Contains(f.Fix, "write cart") {
		t.Errorf("empty design: %q", f.Fix)
	}
}

func TestResolve_findsBoardsWhenTheCanvasIsBroken(t *testing.T) {
	s := snapshot(t, map[string]string{"canvas.json": "{", "boards/cart.html": "<main></main>"})
	if got, err := target.Resolve(s, "cart"); err != nil || got.Name != "cart" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestResolveNew(t *testing.T) {
	for in, path := range map[string]string{
		"cart": "boards/cart.html", "c-button": "components/button.html", "flows/buy.json": "flows/buy.json",
		"boards/a.html": "boards/a.html", "tokens.json": "tokens.json", "assets/i/a.svg": "assets/i/a.svg",
	} {
		if got, err := target.ResolveNew(in); err != nil || got.Path != path {
			t.Errorf("%s = %+v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "Cart", "cart/pay", "c-", "assets/../x.svg", "assets/a.png", "assets/.h.svg", "boards/A.html", "x.txt"} {
		_, err := target.ResolveNew(in)
		if f := faultOf(t, err); f.Code != "target.name" {
			t.Errorf("%s: %s", in, f.Code)
		}
	}
}

func TestNode_returnsTheElement(t *testing.T) {
	s := snapshot(t, design)
	for in, tag := range map[string]string{"cart/pay": "c-button", "cart/row:0": "li", "cart/row:0:1": "li", "c-button/label": "span"} {
		found, err := target.Resolve(s, in)
		if err != nil {
			t.Fatal(err)
		}
		_, node, err := found.Node(s)
		if err != nil || node.Tag != tag {
			t.Errorf("%s = %v, %v", in, node, err)
		}
	}
	whole, _ := target.Resolve(s, "cart")
	if doc, node, err := whole.Node(s); err != nil || node != nil || doc == nil {
		t.Errorf("whole file = %v %v %v", doc, node, err)
	}
}

func TestNode_faults(t *testing.T) {
	s := snapshot(t, design)
	cases := []struct{ in, code, fix string }{
		{"cart/pya", "element.missing", "pay"},
		{"cart/row/x", "element.missing", "row"},
		{"cart/pay/label", "element.in_component", "Edit c-button/label (changes every use) or pass props on cart/pay"},
		{"cart/pay/icon/shape", "element.in_component", "Edit c-icon/shape"},
		{"cart/pay/nope/shape", "element.in_component", "Edit c-button/shape"},
		{"c-button/icon/shape", "element.in_component", "pass props on c-button/icon"},
		{"flows/buy.json", "element.missing", "Only boards"},
	}
	for _, c := range cases {
		found, err := target.Resolve(s, c.in)
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = found.Node(s)
		if found.Element == "" {
			_, err = found.Find(s, "x")
		}
		if f := faultOf(t, err); f.Code != c.code || !strings.Contains(f.Fix, c.fix) {
			t.Errorf("%s: %s %q", c.in, f.Code, f.Fix)
		}
	}
}

package editing_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/editing"
)

func TestDelete_boardRemovesFramesAndReportsWhatDangles(t *testing.T) {
	f := start(t, shop)
	out, err := f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"cart"}})
	f.ok(err)
	f.committed(2, "delete")
	f.file("boards/cart.html", "")
	has(t, out.RemovedFrames, "cart", "cart-error")
	contains(t, out.Text(), "boards/home.html still goes to cart", "components/button.html still goes to cart",
		"flows/buy.json still uses what was deleted in start, step 6")
}

func TestDelete_componentsInUseNeedForce(t *testing.T) {
	f := start(t, shop)
	_, err := f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"c-button"}})
	f.fails(err, "component.in_use", "boards/cart.html")
	out, err := f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"c-button"}, Force: true})
	f.ok(err)
	contains(t, out.Text(), "there is no component")
	f.file("components/button.html", "")
}

func TestDelete_componentWithItsOnlyUser(t *testing.T) {
	f := start(t, shop)
	_, err := f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"c-button", "boards/cart.html", "flows/buy.json"}})
	f.ok(err)
	f.file("components/button.html", "")
	f.file("flows/buy.json", "")
}

func TestDelete_faults(t *testing.T) {
	cases := []struct {
		targets []string
		code    string
	}{
		{nil, "delete.target"},
		{[]string{"nope"}, "target.missing"},
		{[]string{"cart/pay"}, "delete.target"},
		{[]string{"canvas.json"}, "delete.target"},
		{[]string{"cart-error"}, "delete.target"},
		{[]string{"tokens.json"}, "file.missing"},
		{[]string{"cart", "cart"}, "file.missing"},
	}
	for _, c := range cases {
		f := start(t, shop)
		_, err := f.service.Delete(ctx, editing.DeleteInput{Targets: c.targets})
		f.fails(err, c.code, "")
		f.file("boards/cart.html", shop["boards/cart.html"])
	}
}

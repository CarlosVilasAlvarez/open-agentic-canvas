package editing_test

import (
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"
)

func TestCopy_boardGetsAFrameBesideTheOriginal(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": page,
		"canvas.json": canvasWith(cartFrame + `,{"id":"z","board":"cart","size":"desktop"}`)})
	out, err := f.service.Copy(ctx, editing.CopyInput{Target: "cart", To: "cart-b"})
	f.ok(err)
	f.committed(2, "copy")
	f.file("boards/cart-b.html", page)
	has(t, out.Frames, "cart-b")
	contains(t, f.disk.Text("canvas.json"), "\"size\": \"phone\"\n            },\n            {\n              \"id\": \"cart-b\",\n              \"board\": \"cart-b\",\n              \"size\": \"phone\"")

	out, err = f.service.Copy(ctx, editing.CopyInput{Target: "cart", To: "cart-c", Size: "tablet", Section: "other"})
	f.ok(err)
	has(t, out.Frames, "cart-c")
	contains(t, f.disk.Text("canvas.json"), `"id": "other"`, `"size": "tablet"`)
}

func TestCopy_componentsAndFlows(t *testing.T) {
	f := start(t, shop)
	_, err := f.service.Copy(ctx, editing.CopyInput{Target: "c-button", To: "link"})
	f.ok(err)
	f.file("components/link.html", shop["components/button.html"])
	out, err := f.service.Copy(ctx, editing.CopyInput{Target: "flows/buy.json", To: "buy-2", Size: "phone"})
	f.ok(err)
	f.file("flows/buy-2.json", shop["flows/buy.json"])
	contains(t, out.Text(), "only apply to boards")
}

func TestCopy_faults(t *testing.T) {
	cases := []struct {
		in   editing.CopyInput
		code string
	}{
		{editing.CopyInput{Target: "nope", To: "x"}, "target.missing"},
		{editing.CopyInput{Target: "cart/pay", To: "x"}, "rename.target"},
		{editing.CopyInput{Target: "app.json", To: "x"}, "rename.target"},
		{editing.CopyInput{Target: "cart", To: "home"}, "rename.exists"},
		{editing.CopyInput{Target: "cart", To: "x", Size: "big"}, "canvas.size"},
	}
	for _, c := range cases {
		f := start(t, shop)
		_, err := f.service.Copy(ctx, c.in)
		f.fails(err, c.code, "")
		f.file("boards/x.html", "")
	}
}

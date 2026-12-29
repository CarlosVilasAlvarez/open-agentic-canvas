package editing_test

import (
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/editing"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

func TestCanvas_arrangesFrames(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": page, "canvas.json": canvasWith(cartFrame)})
	out, err := f.service.Canvas(ctx, editing.CanvasInput{Changes: []canvas.Change{
		{Op: "add-frame", Board: "cart", Size: ptr("desktop")},
		{Op: "update-frame", ID: "cart", Title: ptr("Phone")},
	}})
	f.ok(err)
	has(t, out.Frames, "cart-desktop")
	has(t, out.ChangedFrames, "cart")
	contains(t, f.disk.Text("canvas.json"), `"id": "cart-desktop"`, `"title": "Phone"`)
	f.committed(2, "canvas")
	out, err = f.service.Canvas(ctx, editing.CanvasInput{Changes: []canvas.Change{{Op: "remove-frame", ID: "cart"}}})
	f.ok(err)
	has(t, out.RemovedFrames, "cart")
}

func TestCanvas_faults(t *testing.T) {
	cases := []struct {
		canvas  string
		changes []canvas.Change
		code    string
	}{
		{"", nil, "canvas.change"},
		{"", []canvas.Change{{Op: "add-frame", Board: "crt", Size: ptr("phone")}}, "board.missing"},
		{"{", []canvas.Change{{Op: "set-title", Title: ptr("x")}}, "canvas.syntax"},
		{"", []canvas.Change{{Op: "remove-frame", ID: "x"}}, "canvas.missing"},
	}
	for _, c := range cases {
		f := start(t, map[string]string{"boards/cart.html": page, "canvas.json": c.canvas})
		_, err := f.service.Canvas(ctx, editing.CanvasInput{Changes: c.changes})
		f.fails(err, c.code, "")
		f.file("canvas.json", c.canvas)
	}
}

func TestCanvas_saysWhenAFrameSetsStateTheBoardDoesNotTake(t *testing.T) {
	f := start(t, map[string]string{
		"app.json":         `{"user":"ana"}`,
		"boards/cart.html": `<script type="application/json" data-state>{"status":{"values":["idle","sent"],"default":"idle"}}</script><main>x</main>`,
		"canvas.json":      canvasWith(cartFrame),
	})
	out, err := f.service.Canvas(ctx, editing.CanvasInput{Changes: []canvas.Change{
		{Op: "update-frame", ID: "cart", State: map[string]any{"bogus": 1.0, "status": "zzz", "app.user": "eva", "app.nope": 1.0}},
	}})
	f.ok(err)
	contains(t, out.Text(), `no state "bogus"`, `"zzz"`, `"app.nope"`)
	if strings.Contains(out.Text(), "app.user") {
		t.Error(out.Text())
	}
}

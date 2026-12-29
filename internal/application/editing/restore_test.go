package editing_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/editing"
)

func TestUndoAndRestore(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": page})
	_, err := f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"cart"}})
	f.ok(err)
	out, err := f.service.Undo(ctx, editing.UndoInput{})
	f.ok(err)
	has(t, out.Changed, "boards/cart.html")
	f.file("boards/cart.html", page)

	_, err = f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"cart"}})
	f.ok(err)
	_, err = f.service.Restore(ctx, editing.RestoreInput{Rev: 1, Targets: []string{"cart"}})
	f.ok(err)
	f.file("boards/cart.html", page)
	_, err = f.service.Restore(ctx, editing.RestoreInput{Rev: 2, Targets: []string{"boards/cart.html"}})
	f.ok(err)
	f.file("boards/cart.html", "")
	_, err = f.service.Restore(ctx, editing.RestoreInput{Rev: 1})
	f.ok(err)
	f.file("boards/cart.html", page)
}

func TestUndoAndRestore_faults(t *testing.T) {
	f := start(t, map[string]string{"boards/cart.html": page})
	_, err := f.service.Undo(ctx, editing.UndoInput{})
	f.fails(err, "history.nothing_to_undo", "")
	_, err = f.service.Restore(ctx, editing.RestoreInput{Rev: 9})
	f.fails(err, "history.missing", "")
	_, err = f.service.Restore(ctx, editing.RestoreInput{Rev: 1, Targets: []string{"Bad Name"}})
	f.fails(err, "target.name", "")
}

func TestRestore_bringsBackTheFramesOfADeletedBoard(t *testing.T) {
	f := start(t, map[string]string{
		"boards/cart.html": page, "boards/home.html": page,
		"canvas.json": canvasWith(`{"id":"home","board":"home","size":"phone"},` + cartFrame + `,{"id":"cart-b","board":"cart","size":"desktop"}`),
	})
	rev := f.workspace.Snapshot().Rev
	_, err := f.service.Delete(ctx, editing.DeleteInput{Targets: []string{"cart"}})
	f.ok(err)
	before := f.workspace.Snapshot().Rev
	out, err := f.service.Restore(ctx, editing.RestoreInput{Rev: rev, Targets: []string{"cart"}})
	f.ok(err)
	has(t, out.Frames, "cart", "cart-b")
	contains(t, f.disk.Text("canvas.json"), `"id": "cart-b"`)
	f.committed(before+1, "restore")
}

package operations_test

import (
	"context"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/operations"
)

func TestGuard_putsOnlyWhatChangesTheDesignBehindTheGate(t *testing.T) {
	var passed []string
	define := func(name string, edits bool) operations.Operation {
		return operations.Define(operations.Operation{Name: name, Edits: edits},
			func(context.Context, struct{}) (int, error) { return 0, nil })
	}
	inside := false
	guarded := operations.NewRegistry(define("edit", true), define("read", false)).Guard(
		func(ctx context.Context) (context.Context, func(), error) {
			inside = true
			return ctx, func() { inside = false }, nil
		})
	for _, o := range guarded.All() {
		if _, err := o.Run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if inside {
			t.Error("the turn was kept")
		}
		passed = append(passed, o.Name)
	}
	if len(passed) != 2 {
		t.Error(passed)
	}
}

func TestEditing_waitsForItsTurn(t *testing.T) {
	for _, o := range append(operations.Editing(nil), operations.Delivering(nil)...) {
		want := o.Name != "export" && o.Name != "handoff" && o.Name != "compare"
		if o.Edits != want {
			t.Errorf("%s: edits = %v", o.Name, o.Edits)
		}
	}
}

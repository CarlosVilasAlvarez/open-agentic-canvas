package board_test

import (
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
)

func TestBoard_refusesStateItDoesNotTake(t *testing.T) {
	b, err := board.Parse("a", "boards/a.html",
		`<script type="application/json" data-state>{"status":{"values":["idle","error"],"default":"idle"}}</script><main></main>`)
	if err != nil {
		t.Fatal(err)
	}
	app := map[string]any{"user": "Ada"}
	if refused := b.Refused(map[string]any{"status": "error", "app.user": "Eve"}, app); len(refused) != 0 {
		t.Fatal(refused)
	}
	for name, set := range map[string]map[string]any{
		"a value outside values": {"status": "nope"},
		"a name of nothing":      {"bogus": 1},
		"a shared name":          {"app.bogus": 1},
	} {
		if refused := b.Refused(set, app); len(refused) != 1 {
			t.Errorf("%s: %v", name, refused)
		}
	}
}

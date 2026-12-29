package board_test

import (
	"fmt"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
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

func TestBoard_settingsAreTheValuesItDoesNotStartWith(t *testing.T) {
	b, err := board.Parse("a", "boards/a.html", `<script type="application/json" data-state>
{"status":{"values":["idle","error"],"default":"idle"},"open":false,"total":{"is":"1 + 1"},"name":"Ana","rows":[1],"fixed":[1]}</script>
<main><button data-on-click="remove(rows, 0)">{{app.user}}</button></main>`)
	if err != nil {
		t.Fatal(err)
	}
	app := map[string]any{"user": map[string]any{"values": []any{"Ada", "Eve"}, "default": "Ada"}, "unused": true}
	settings := b.Settings(app)
	if got, want := fmt.Sprint(settings), "[{open true} {rows []} {status error} {app.user Eve}]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	for _, set := range settings {
		if b.Shows(nil, app, set) || !b.Shows(map[string]any{set.Name: set.Value}, app, set) {
			t.Errorf("%s: shown wrongly", set.Name)
		}
	}
}

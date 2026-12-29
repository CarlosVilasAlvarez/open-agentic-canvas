package canvas_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

func TestCanvas_listsTheFramesThatABoardLost(t *testing.T) {
	parse := func(frames string) *canvas.Canvas {
		c, err := canvas.Parse("canvas.json",
			[]byte(`{"pages":[{"id":"main","sections":[{"id":"s","frames":[`+frames+`]}]}]}`))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	earlier := parse(`{"id":"a","board":"a","size":"phone"},{"id":"b","board":"b","size":"phone"}`)
	now := parse(`{"id":"a","board":"a","size":"phone"}`)
	changes := now.Lost(earlier, map[string]bool{"b": true})
	if len(changes) != 1 || changes[0].ID != "b" || changes[0].After != "a" || changes[0].Section != "s" {
		t.Fatalf("%+v", changes)
	}
}

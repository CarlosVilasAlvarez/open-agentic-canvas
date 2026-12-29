package delivering

import (
	"maps"
	"slices"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/flow"
)

type reached struct {
	start     *workspace.Document
	names     []string
	documents map[string]*workspace.Document
	notes     []string
}

type walk struct {
	now      *workspace.Snapshot
	canvas   *canvas.Canvas
	playable *flow.Playable
	found    reached
	queue    []string
}

func reachable(now *workspace.Snapshot, playable *flow.Playable) (reached, error) {
	c, err := now.Canvas()
	if err != nil {
		return reached{}, err
	}
	w := &walk{now: now, canvas: c, playable: playable, found: reached{documents: map[string]*workspace.Document{}}}
	w.add(playable.Board)
	for _, step := range playable.Steps {
		w.add(step.Go, step.Expect)
	}
	if w.found.start, err = w.build(playable.Start, playable.State); err != nil {
		return reached{}, err
	}
	for i := 0; i < len(w.queue); i++ {
		if err := w.visit(w.queue[i]); err != nil {
			return reached{}, err
		}
	}
	w.found.names = slices.Sorted(maps.Keys(w.found.documents))
	return w.found, nil
}

// A step may expect an element, so only names of boards are queued.
func (w *walk) add(names ...string) {
	for _, name := range names {
		if _, isBoard := w.playable.Boards[name]; isBoard && !slices.Contains(w.queue, name) {
			w.queue = append(w.queue, name)
		}
	}
}

func (w *walk) visit(name string) error {
	doc, err := w.build(name, nil)
	if err != nil {
		return err
	}
	w.found.documents[name] = doc
	return w.follow(name, doc)
}

func (w *walk) build(target string, state map[string]any) (*workspace.Document, error) {
	frame, err := w.now.Frame(target)
	if err != nil {
		return nil, err
	}
	frame.Size = w.playable.Size
	if w.playable.Theme != "" {
		frame.Theme = w.playable.Theme
	}
	if len(state) > 0 {
		// The frame's own map belongs to the snapshot and must not change.
		merged := map[string]any{}
		maps.Copy(merged, frame.State)
		maps.Copy(merged, state)
		frame.State = merged
	}
	return w.now.Build(frame)
}

// follow queues where a board goes. When that is only known while it runs, any board of its
// canvas page may be meant.
func (w *walk) follow(name string, doc *workspace.Document) error {
	source, err := w.now.Board(name)
	if err != nil {
		return err
	}
	computed := source.ScriptsNavigate()
	for _, root := range doc.Content {
		for node := range root.Elements() {
			boards, unknown := board.Destinations(node)
			computed = computed || unknown
			w.add(boards...)
		}
	}
	if computed {
		w.guess(name)
	}
	return nil
}

func (w *walk) guess(name string) {
	near, where := pageBoards(w.canvas, name), "every board of its canvas page"
	if len(near) == 0 {
		near, where = w.now.Names(workspace.Boards), "every board, as it is not on the canvas,"
	}
	w.add(near...)
	note := name + " chooses where to go while it runs: " + where + " is in the file"
	if !slices.Contains(w.found.notes, note) {
		w.found.notes = append(w.found.notes, note)
	}
}

func pageBoards(c *canvas.Canvas, name string) []string {
	var boards []string
	for _, page := range c.Pages {
		var here []string
		for _, section := range page.Sections {
			for _, frame := range section.Frames {
				here = append(here, frame.Board)
			}
		}
		if slices.Contains(here, name) {
			boards = append(boards, here...)
		}
	}
	return boards
}

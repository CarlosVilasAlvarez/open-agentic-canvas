package editing

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// CopyInput copies a file to try a variant.
type CopyInput struct {
	Target  string `json:"target" required:"true" doc:"board (cart), component (c-button) or flow (flows/buy.json)"`
	To      string `json:"to" required:"true" doc:"name of the copy, without path"`
	Size    string `json:"size,omitempty" doc:"frame size of a board copy; default the original's"`
	Section string `json:"section,omitempty" doc:"section of the new frame; default next to the original"`
}

// CopyOutput says what was copied.
type CopyOutput = Output

// Copy copies a board, component or flow. A board also gets a frame next to the original's.
func (s *Service) Copy(ctx context.Context, in CopyInput) (CopyOutput, error) {
	snapshot := s.workspace.Snapshot()
	found, err := copyable(snapshot, in.Target)
	if err != nil {
		return Output{}, err
	}
	b := newBatch(snapshot)
	name, err := newName(b, found.Kind, in.To)
	if err != nil {
		return Output{}, err
	}
	b.put(found.Kind.Path(name), b.text(found.Path))
	var frames, notes []string
	switch {
	case found.Kind == workspace.Boards:
		current, broken := snapshot.Canvas()
		if broken != nil {
			return Output{}, broken
		}
		change := canvas.Change{Op: "add-frame", Board: name, Section: in.Section, Size: &in.Size}
		beside(current, found.Name, &change)
		frames, err = addFrames(b, current, []canvas.Change{change})
	case in.Size != "" || in.Section != "":
		notes = []string{"size and section only apply to boards"}
	}
	if err != nil {
		return Output{}, err
	}
	out, err := s.commit(ctx, "copy", in.Target+" to "+name, b.changes())
	out.Frames, out.Notes = frames, notes
	return out, err
}

func copyable(s *workspace.Snapshot, sent string) (target.Target, error) {
	found, err := target.Resolve(s, sent)
	if err != nil {
		return found, err
	}
	if found.Element != "" {
		return found, fault.Newf(fault.Invalid, codeRename, "%s is an element", sent).
			WithFix("Copy its board or component, or insert its source with edit")
	}
	return found, whole(sent, found)
}

// beside completes the frame of a copy so that it follows the first one of the original and looks
// like it.
func beside(c *canvas.Canvas, original string, change *canvas.Change) {
	size := defaultSize
	if frames := c.FramesOf(original); len(frames) > 0 {
		like := frames[0]
		size, change.State, change.Theme = like.Size, like.State, &like.Theme
		if section := sectionOf(c, like.ID); change.Section == "" || change.Section == section {
			change.Section, change.After = section, like.ID
		}
	}
	if *change.Size == "" {
		change.Size = &size
	}
}

func sectionOf(c *canvas.Canvas, frame string) string {
	for _, page := range c.Pages {
		for _, section := range page.Sections {
			for _, f := range section.Frames {
				if f.ID == frame {
					return section.ID
				}
			}
		}
	}
	return ""
}

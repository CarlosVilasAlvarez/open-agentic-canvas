package operations

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// Design gives the design as it is now.
type Design interface{ Snapshot() *workspace.Snapshot }

// Viewers are the people watching.
type Viewers interface {
	// Show moves their view to a frame and returns how many there are.
	Show(frame string) int
}

type showInput struct {
	Target string `json:"target" required:"true" doc:"frame, board or section, such as cart or cart-variants"`
}

type shown struct {
	Frame   string `json:"frame"`
	Viewers int    `json:"viewers"`
}

// Text says whether anybody saw it.
func (s shown) Text() string {
	if s.Viewers == 0 {
		return fmt.Sprintf("Nobody is watching. Give them the address of the viewer, which status says: %s is on the canvas.", s.Frame)
	}
	return fmt.Sprintf("Showing %s to %d viewer(s).", s.Frame, s.Viewers)
}

// Show is the operation that moves the person's view.
func Show(design Design, viewers Viewers) Operation {
	return Define(Operation{
		Name: "show", Summary: "Moves the person's view to a frame or a section", Positional: []string{"target"},
		Details: "Use it after making something the person should look at.", Example: `{"target":"cart"}`,
	}, func(_ context.Context, in showInput) (shown, error) {
		frame, err := frameOf(design.Snapshot(), in.Target)
		if err != nil {
			return shown{}, err
		}
		return shown{Frame: frame, Viewers: viewers.Show(frame)}, nil
	})
}

// frameOf finds what to show for a target: a frame, the first one of a board, or a whole section.
func frameOf(snapshot *workspace.Snapshot, target string) (string, error) {
	name, _, _ := strings.Cut(target, "/")
	c, err := snapshot.Canvas()
	if err != nil {
		return "", err
	}
	if _, ok := c.Frame(name); ok {
		return name, nil
	}
	if frames := c.FramesOf(name); len(frames) > 0 {
		return frames[0].ID, nil
	}
	for _, page := range c.Pages {
		if slices.ContainsFunc(page.Sections, func(s canvas.Section) bool { return s.ID == name }) {
			return name, nil
		}
	}
	return "", snapshot.Missing(workspace.Boards, name).WithFix("Show a frame on the canvas: %s", frameList(c))
}

func frameList(c *canvas.Canvas) string {
	var ids []string
	for _, f := range c.Frames() {
		ids = append(ids, f.ID)
	}
	if len(ids) == 0 {
		return "there are none yet, write a board first"
	}
	return strings.Join(ids, ", ")
}

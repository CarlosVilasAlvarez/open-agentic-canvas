package delivering

import (
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeNothing = "deliver.nothing"
	codeTarget  = "deliver.target"
)

// framesFor turns targets (frames, boards, pages or sections) into frames, without repeats. With
// no target it takes everything on the canvas, and the boards that are not on it.
func framesFor(now *workspace.Snapshot, targets []string) ([]canvas.Frame, error) {
	c, err := now.Canvas()
	if err != nil {
		return nil, err
	}
	var found []canvas.Frame
	if len(targets) == 0 {
		found = everything(now, c)
	}
	for _, name := range targets {
		frames, err := framesOf(now, name)
		if err != nil {
			return nil, err
		}
		found = append(found, frames...)
	}
	found = distinctFrames(found)
	if len(found) == 0 {
		return nil, fault.New(fault.NotFound, codeNothing, "there is nothing to deliver",
			"Write a board first, or name one in targets")
	}
	return found, nil
}

func everything(now *workspace.Snapshot, c *canvas.Canvas) []canvas.Frame {
	frames := c.Frames()
	for _, name := range now.Names(workspace.Boards) {
		if len(c.FramesOf(name)) == 0 {
			frames = append(frames, canvas.Frame{ID: name, Board: name, Size: "desktop"})
		}
	}
	return frames
}

func distinctFrames(frames []canvas.Frame) []canvas.Frame {
	seen := map[string]bool{}
	return slices.DeleteFunc(frames, func(f canvas.Frame) bool {
		repeated := seen[f.ID]
		seen[f.ID] = true
		return repeated
	})
}

// framesOf resolves one target: a frame, a page, a section or a board.
func framesOf(now *workspace.Snapshot, name string) ([]canvas.Frame, error) {
	c, err := now.Canvas()
	if err != nil {
		return nil, err
	}
	if frame, ok := c.Frame(name); ok {
		return []canvas.Frame{frame}, nil
	}
	if frames := grouped(c, name); len(frames) > 0 {
		return frames, nil
	}
	return boardFrames(now, name)
}

// boardFrames are the frames of a board, or one made up for a board that is not on the canvas.
func boardFrames(now *workspace.Snapshot, name string) ([]canvas.Frame, error) {
	found, err := target.Resolve(now, name)
	if err != nil {
		return nil, err
	}
	if found.Kind != workspace.Boards || found.Element != "" {
		return nil, fault.Newf(fault.Invalid, codeTarget, "%q is not a frame, board or page", name).
			WithFix("Send frames, boards or pages of the canvas")
	}
	c, err := now.Canvas()
	if err != nil {
		return nil, err
	}
	if frames := c.FramesOf(found.Name); len(frames) > 0 {
		return frames, nil
	}
	frame, err := now.Frame(found.Name)
	return []canvas.Frame{frame}, err
}

// grouped returns the frames of a page or of a section.
func grouped(c *canvas.Canvas, id string) []canvas.Frame {
	var frames []canvas.Frame
	for _, p := range c.Pages {
		for _, s := range p.Sections {
			if p.ID == id || s.ID == id {
				frames = append(frames, s.Frames...)
			}
		}
	}
	return frames
}

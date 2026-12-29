package editing

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeWrite   = "write.input"
	codeContent = "input.required"
)

// defaultSize is the size of the frame of a new board.
const defaultSize = "desktop"

// WriteFile is one file of a write.
type WriteFile struct {
	Target  string `json:"target" required:"true" doc:"board (cart), component (c-button) or path (flows/buy.json, tokens.json, styles.css, app.json, canvas.json, assets/a.svg)"`
	Content string `json:"content" required:"true" doc:"the whole new content of the file"`
}

// WriteInput creates or replaces files.
type WriteInput struct {
	Target  string      `json:"target,omitempty" doc:"board (cart), component (c-button) or path (flows/buy.json, tokens.json, styles.css, app.json, canvas.json, assets/a.svg)"`
	Content *string     `json:"content,omitempty" doc:"the whole new content of the file"`
	Files   []WriteFile `json:"files,omitempty" doc:"several files in one revision, instead of target and content"`
	Size    string      `json:"size,omitempty" doc:"frame size of a new board: phone, tablet, desktop (default), page, a4, <w>x<h>..."`
	Section string      `json:"section,omitempty" doc:"section of the new frame, created when missing; default the board's name"`
	Page    string      `json:"page,omitempty" doc:"page of a new section, created when missing"`
	Title   string      `json:"title,omitempty" doc:"title of the new frame"`
	Place   *bool       `json:"place,omitempty" doc:"false writes a board without putting a frame on the canvas"`
}

// WriteOutput says what was written.
type WriteOutput = Output

func (in WriteInput) files() ([]WriteFile, error) {
	single := in.Target != "" || in.Content != nil
	switch {
	case single && len(in.Files) > 0:
		return nil, fault.New(fault.Invalid, codeWrite, "send either target and content, or files", "Put every file in files")
	case len(in.Files) > 0:
		return in.Files, nil
	case in.Target == "":
		return nil, fault.New(fault.Invalid, codeWrite, "there is nothing to write", "Send target and content, or files")
	case in.Content == nil:
		return nil, fault.Newf(fault.Invalid, codeContent, "content is required to write %s", in.Target).
			WithFix("Send content: the whole new content of the file")
	}
	return []WriteFile{{Target: in.Target, Content: *in.Content}}, nil
}

// Write creates or replaces files, and puts a frame on the canvas for each new board.
func (s *Service) Write(ctx context.Context, in WriteInput) (WriteOutput, error) {
	files, err := in.files()
	if err != nil {
		return Output{}, err
	}
	b := newBatch(s.workspace.Snapshot())
	if err := put(b, files); err != nil {
		return Output{}, err
	}
	summary := summaryOf(b.changes())
	var placed Output
	if err := placeFrames(b, in, &placed); err != nil {
		return Output{}, err
	}
	out, err := s.commit(ctx, "write", summary, b.changes())
	out.Frames, out.Notes = placed.Frames, placed.Notes
	return out, err
}

func summaryOf(changes []workspace.Change) string {
	if len(changes) == 1 {
		return changes[0].Path
	}
	return count(len(changes), "file")
}

// put adds the files to the batch.
func put(b *batch, files []WriteFile) error {
	for _, file := range files {
		to, err := target.ResolveNew(file.Target)
		if err != nil {
			return err
		}
		if _, twice := b.pending[to.Path]; twice {
			return fault.Newf(fault.Invalid, codeWrite, "%s is written twice", to.Path).WithFix("Send it once")
		}
		if err := refuseHollow(to.Path, file.Content); err != nil {
			return err
		}
		b.put(to.Path, closed(file.Content))
	}
	return nil
}

// refuseHollow refuses what would leave the canvas or the tokens with nothing in them by
// accident: both read as their defaults, so nothing else would say so.
func refuseHollow(path, content string) error {
	empty := strings.TrimSpace(content) == ""
	switch path {
	case workspace.TokensFile:
		if empty {
			return fault.Newf(fault.Invalid, codeWrite, "%s cannot be written empty", path).
				WithFix("Send {} to have no tokens")
		}
	case workspace.CanvasFile:
		var canvas struct {
			Pages []any `json:"pages"`
		}
		// What is not JSON is told when the file is read.
		if err := json.Unmarshal([]byte(content), &canvas); empty || err == nil && len(canvas.Pages) == 0 {
			return fault.Newf(fault.Invalid, codeWrite, "%s needs at least one page", path).
				WithFix("Send its pages, or use canvas to remove frames")
		}
	}
	return nil
}

// closed ends a text with one line break, as tools that read lines expect.
func closed(text string) string {
	if text == "" {
		return ""
	}
	return strings.TrimRight(text, "\n") + "\n"
}

// framed tells whether the write says how a new frame looks.
func (in WriteInput) framed() bool {
	return in.Size != "" || in.Section != "" || in.Page != "" || in.Title != ""
}

func (in WriteInput) places() bool { return in.Place == nil || *in.Place }

// placeFrames adds the frames of the written boards that need one, on the canvas as the write
// leaves it, and notes what was ignored.
func placeFrames(b *batch, in WriteInput, out *Output) error {
	boards := b.written(workspace.Boards)
	if len(boards) == 0 {
		if in.framed() || in.Place != nil {
			out.Notes = []string{"size, section, page, title and place only apply to boards"}
		}
		return nil
	}
	if !in.places() {
		return nil
	}
	c, err := canvas.Parse(workspace.CanvasFile, []byte(b.text(workspace.CanvasFile)))
	if err != nil {
		return err
	}
	var frames []canvas.Change
	for _, name := range boards {
		_, existed := b.snapshot.File(workspace.Boards.Path(name))
		switch {
		case len(c.FramesOf(name)) == 0:
			if !existed || in.framed() || in.Place != nil {
				frames = append(frames, newFrame(in, name))
			}
		case existed && in.framed():
			out.Notes = append(out.Notes, name+" keeps its frames: change them with canvas update-frame")
		}
	}
	out.Frames, err = addFrames(b, c, frames)
	return err
}

// addFrames applies the changes to a canvas and saves it in the batch. It returns the new frames.
func addFrames(b *batch, c *canvas.Canvas, changes []canvas.Change) ([]string, error) {
	if len(changes) == 0 {
		return nil, nil
	}
	next := c.Clone()
	applied, err := next.Apply(changes)
	if err != nil {
		return nil, err
	}
	b.put(workspace.CanvasFile, string(next.Encode()))
	return applied.Added, nil
}

func newFrame(in WriteInput, board string) canvas.Change {
	size := defaultSize
	if in.Size != "" {
		size = in.Size
	}
	change := canvas.Change{Op: "add-frame", Board: board, Size: &size, Section: strings.TrimSpace(in.Section), Page: in.Page}
	if in.Title != "" {
		change.Title = &in.Title
	}
	return change
}

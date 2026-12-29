package delivering

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codeHandoff = "handoff.format"

// inlineBoards is how many boards the answer itself describes.
const inlineBoards = 3

// HandoffInput says what to hand to a developer.
type HandoffInput struct {
	Targets []string `json:"targets" doc:"Frames, boards or pages; default everything on the canvas"`
	Out     string   `json:"out" doc:"Project folder, outside design/, to write the full package: spec, tokens, Tailwind theme, clean HTML, assets, pictures"`
	Format  string   `json:"format" enum:"react,html" doc:"react (default) adds hints for React; html does not"`
	// Overwrite is the same word, with the same meaning, in export and import.
	Overwrite bool `json:"overwrite,omitempty" doc:"replace files of out that are already there; without it the handoff is refused"`
}

// HandoffOutput is what a developer needs, as text or as a folder.
type HandoffOutput struct {
	// Spec is the description, empty when it was written to a folder.
	Spec   string     `json:"spec,omitempty"`
	Boards []string   `json:"boards"`
	Files  []Exported `json:"files,omitempty"`
	// More are the boards left out of Spec.
	More []string `json:"more,omitempty"`
}

// Text is the short form.
func (o HandoffOutput) Text() string {
	var b strings.Builder
	b.WriteString(o.Spec)
	if len(o.Files) > 0 {
		fmt.Fprintf(&b, "Wrote %d files. Start with %s: it describes %d board(s); tokens.css and theme.css hold the tokens, boards/ the markup, pictures/ each frame.\n",
			len(o.Files), o.Files[0].Path, len(o.Boards))
	}
	if len(o.More) > 0 {
		fmt.Fprintf(&b, "\n%d more board(s) are not described: %s. Call handoff with targets for them, or with out to write everything.\n",
			len(o.More), listOf(o.More, 20))
	}
	return b.String()
}

func listOf(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:limit], ", ") + ", ..."
}

// Screen is a board with the frames it is handed over in.
type Screen struct {
	board  string
	frames []canvas.Frame
}

func screensOf(frames []canvas.Frame) []Screen {
	var screens []Screen
	for _, frame := range frames {
		i := slices.IndexFunc(screens, func(s Screen) bool { return s.board == frame.Board })
		if i < 0 {
			screens, i = append(screens, Screen{board: frame.Board}), len(screens)
		}
		screens[i].frames = append(screens[i].frames, frame)
	}
	return screens
}

// wholeScreens gives each board all the frames it has: its sizes and states are one screen.
func wholeScreens(now *workspace.Snapshot, frames []canvas.Frame) ([]Screen, error) {
	c, err := now.Canvas()
	if err != nil {
		return nil, err
	}
	screens := screensOf(frames)
	for i := range screens {
		if all := c.FramesOf(screens[i].board); len(all) > 0 {
			screens[i].frames = all
		}
	}
	return screens, nil
}

// Document is what the handoff says and about which screens.
type Document struct {
	Screens []Screen
	Spec    string
}

// Handoff describes boards so that a developer agent can build them for the web.
func (s *Service) Handoff(ctx context.Context, in HandoffInput) (HandoffOutput, error) {
	if err := outside(in.Out); err != nil {
		return HandoffOutput{}, err
	}
	screens, more, err := s.screens(in)
	if err != nil {
		return HandoffOutput{}, err
	}
	out := HandoffOutput{More: more}
	for _, sc := range screens {
		out.Boards = append(out.Boards, sc.board)
	}
	spec, err := s.describe(ctx, screens, in.Format != "html")
	if err != nil {
		return HandoffOutput{}, err
	}
	if in.Out == "" {
		out.Spec = spec
		return out, nil
	}
	out.Files, err = s.writePackage(ctx, Document{screens, spec}, in)
	return out, err
}

// screens are the boards to describe and those left out of an answer without a folder.
func (s *Service) screens(in HandoffInput) ([]Screen, []string, error) {
	if in.Format != "" && in.Format != "react" && in.Format != "html" {
		return nil, nil, fault.Newf(fault.Invalid, codeHandoff, "there is no format %q", in.Format).WithFix("Use react or html")
	}
	now := s.deps.Workspace.Snapshot()
	frames, err := framesFor(now, in.Targets)
	if err != nil {
		return nil, nil, err
	}
	screens, err := wholeScreens(now, frames)
	if err != nil || in.Out != "" {
		return screens, nil, err
	}
	var more []string
	for _, extra := range screens[min(len(screens), inlineBoards):] {
		more = append(more, extra.board)
	}
	return screens[:min(len(screens), inlineBoards)], more, nil
}

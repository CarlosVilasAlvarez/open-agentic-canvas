// Package canvas is canvas.json: pages hold sections, sections hold frames, and a frame shows a
// board at a size, state and theme.
package canvas

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

const (
	codeSyntax    = "canvas.syntax"
	codeID        = "canvas.id"
	codeDuplicate = "canvas.duplicate_id"
	codeSize      = "canvas.size"
	codeChange    = "canvas.change"
	codeMissing   = "canvas.missing"
	codeLastPage  = "canvas.last_page"
)

// Canvas is what is on the canvas.
type Canvas struct {
	Title string `json:"title,omitempty"`
	Pages []Page `json:"pages"`
}

// Page is a tab of the canvas.
type Page struct {
	ID       string    `json:"id"`
	Title    string    `json:"title,omitempty"`
	Sections []Section `json:"sections,omitempty"`
}

// VariantsSuffix ends the id of the section that shows the variants of a board, which starts with
// the name of the board.
const VariantsSuffix = "-variants"

// Section is a titled row of frames.
type Section struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	Note  string `json:"note,omitempty"`
	// Choose asks the person to pick one of the frames.
	Choose bool    `json:"choose,omitempty"`
	Frames []Frame `json:"frames,omitempty"`
}

// Frame shows a board at one size, state and theme.
type Frame struct {
	ID    string         `json:"id"`
	Board string         `json:"board"`
	Size  string         `json:"size"`
	State map[string]any `json:"state,omitempty"`
	Theme string         `json:"theme,omitempty"`
	Title string         `json:"title,omitempty"`
}

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ValidName says whether a string can name a board, frame or other part of a design.
func ValidName(name string) bool { return validName.MatchString(name) }

func empty() []Page { return []Page{{ID: "main", Title: "Main"}} }

// Parse reads and validates canvas.json. Empty data is one empty page.
func Parse(path string, data []byte) (*Canvas, error) {
	c := &Canvas{}
	if len(strings.TrimSpace(string(data))) > 0 {
		if err := jsonfile.Strict(data, c); err != nil {
			return nil, fault.New(fault.Invalid, codeSyntax, fmt.Sprintf("%s: %v", path, err), "")
		}
	}
	if len(c.Pages) == 0 {
		c.Pages = empty()
	}
	c.eachFrame(func(f *Frame) { f.State = plainState(f.State) })
	if err := c.validate(); err != nil {
		return nil, prefixed(path, err)
	}
	return c, nil
}

// prefixed adds where a fault happened to its message.
func prefixed(where string, err error) error {
	var f *fault.Error
	if !errors.As(err, &f) {
		return fmt.Errorf("%s: %w", where, err)
	}
	located := *f
	located.Message = where + ": " + f.Message
	return &located
}

func plainState(state map[string]any) map[string]any {
	if len(state) == 0 {
		return nil
	}
	plain, _ := jsonfile.Plain(state).(map[string]any)
	return plain
}

// seen records the ids of one kind.
type seen map[string]bool

func (s seen) add(kind, id string) error {
	if !ValidName(id) {
		message := fmt.Sprintf("%s id %q is not valid", kind, id)
		return fault.New(fault.Invalid, codeID, message, "Use lowercase letters, digits and -, starting with a letter or digit")
	}
	if s[id] {
		return duplicate(kind, id)
	}
	s[id] = true
	return nil
}

func duplicate(kind, id string) error {
	message := fmt.Sprintf("there are two %ss with the id %q", kind, id)
	return fault.New(fault.Conflict, codeDuplicate, message, "Give each one its own id")
}

func (c *Canvas) validate() error {
	pages, sections, frames := seen{}, seen{}, seen{}
	for _, p := range c.Pages {
		if err := pages.add("page", p.ID); err != nil {
			return err
		}
		for _, s := range p.Sections {
			if err := sections.add("section", s.ID); err != nil {
				return err
			}
			for _, f := range s.Frames {
				if err := errors.Join(frames.add("frame", f.ID), checkFrame(f)); err != nil {
					return first(err)
				}
			}
		}
	}
	return nil
}

// first returns the first of joined errors.
func first(err error) error {
	var joined interface{ Unwrap() []error }
	if errors.As(err, &joined) {
		return joined.Unwrap()[0]
	}
	return err
}

func checkFrame(f Frame) error {
	if !ValidName(f.Board) {
		message := fmt.Sprintf("frame %q shows board %q, which is not a valid name", f.ID, f.Board)
		return fault.New(fault.Invalid, codeID, message, "Set board to the name of a board")
	}
	if _, err := ParseSize(f.Size); err != nil {
		return prefixed(fmt.Sprintf("frame %q", f.ID), err)
	}
	return nil
}

// Encode writes canvas.json.
func (c *Canvas) Encode() []byte { return jsonfile.Encode(c) }

// Clone returns a deep copy.
func (c *Canvas) Clone() *Canvas {
	clone := &Canvas{Title: c.Title, Pages: slices.Clone(c.Pages)}
	for i := range clone.Pages {
		sections := slices.Clone(clone.Pages[i].Sections)
		for j := range sections {
			sections[j].Frames = slices.Clone(sections[j].Frames)
		}
		clone.Pages[i].Sections = sections
	}
	clone.eachFrame(func(f *Frame) { f.State = plainState(f.State) })
	return clone
}

func (c *Canvas) eachFrame(visit func(f *Frame)) {
	for _, p := range c.Pages {
		for _, s := range p.Sections {
			for i := range s.Frames {
				visit(&s.Frames[i])
			}
		}
	}
}

// Frame returns the frame with an id.
func (c *Canvas) Frame(id string) (Frame, bool) {
	for _, f := range c.Frames() {
		if f.ID == id {
			return f, true
		}
	}
	return Frame{}, false
}

// Frames returns every frame in order.
func (c *Canvas) Frames() []Frame {
	var list []Frame
	c.eachFrame(func(f *Frame) { list = append(list, *f) })
	return list
}

// FramesOf returns the frames that show a board.
func (c *Canvas) FramesOf(board string) []Frame {
	return slices.DeleteFunc(c.Frames(), func(f Frame) bool { return f.Board != board })
}

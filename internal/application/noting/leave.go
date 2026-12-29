package noting

import (
	"context"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeInvalid = "note.invalid"
	codeMissing = "note.missing"
	codeFull    = "note.full"
	codeUnread  = "note.unread"
)

const (
	longestText = 2000
	mostNotes   = 500
	// longestAddress is well above any real address of an element.
	longestAddress = 300
)

// Left is what the person leaves on the canvas.
type Left struct {
	Kind    string  `json:"kind"`
	Frame   string  `json:"frame"`
	Element string  `json:"element"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Text    string  `json:"text"`
	Rev     int     `json:"rev"`
}

// Leave keeps what the person says.
func (s *Service) Leave(ctx context.Context, left Left) (Note, error) {
	now := s.deps.Design.Snapshot()
	note, err := noteOf(now, left)
	if err != nil {
		return Note{}, err
	}
	if note.Kind == Comment && note.Element == "" {
		note.Element = s.elementAt(ctx, note)
	}
	note.Time = s.deps.Clock.Now().UTC()
	err = s.change(ctx, func(notes []Note) ([]Note, error) {
		notes = slices.DeleteFunc(notes, note.replaces)
		if len(notes) >= mostNotes {
			return nil, fault.New(fault.Conflict, codeFull, "there are too many notes", "Remove some of the finished ones")
		}
		for _, known := range notes {
			note.ID = max(note.ID, known.ID)
		}
		note.ID++
		return append(notes, note), nil
	})
	if err != nil {
		return Note{}, err
	}
	s.announce()
	return note, nil
}

// Remove forgets a note.
func (s *Service) Remove(ctx context.Context, id int) error {
	return s.change(ctx, func(notes []Note) ([]Note, error) {
		at := slices.IndexFunc(notes, func(n Note) bool { return n.ID == id })
		if at < 0 {
			return nil, missing(id)
		}
		return slices.Delete(notes, at, at+1), nil
	})
}

func missing(id int) error {
	return fault.Newf(fault.NotFound, codeMissing, "there is no note %d", id).WithFix("notes lists them")
}

// announce wakes whoever waits for a note.
func (s *Service) announce() {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	close(s.arrived)
	s.arrived = make(chan struct{})
}

// replaces says whether a note takes the place of an earlier one: a person who chooses or wants to
// go back again has changed their mind.
func (n Note) replaces(old Note) bool {
	if old.Done || old.Kind != n.Kind {
		return false
	}
	return n.Kind == Choice && old.Section == n.Section || n.Kind == Return && old.Frame == n.Frame
}

// noteOf checks what was left. It comes from a page anyone who sees the canvas can use, so only
// what makes sense gets to the agent.
func noteOf(now *workspace.Snapshot, left Left) (Note, error) {
	c, err := now.Canvas()
	if err != nil {
		return Note{}, err
	}
	frame, ok := c.Frame(left.Frame)
	if !ok {
		return Note{}, fault.Newf(fault.NotFound, codeMissing, "there is no frame %q", left.Frame).WithFix("Reload the canvas")
	}
	complete, ok := kinds[left.Kind]
	if !ok {
		return Note{}, fault.New(fault.Invalid, codeInvalid, "that is not a kind of note", "Send comment, choice or return")
	}
	note := Note{Kind: left.Kind, Frame: frame.ID, X: inside(left.X), Y: inside(left.Y), Text: plain(left.Text)}
	err = complete(&note, now, c, left)
	return note, err
}

// kinds fill in what each kind of note needs, or say what is missing.
var kinds = map[string]func(note *Note, now *workspace.Snapshot, c *canvas.Canvas, left Left) error{
	Comment: func(note *Note, now *workspace.Snapshot, c *canvas.Canvas, left Left) error {
		if note.Text == "" {
			return fault.New(fault.Invalid, codeInvalid, "the note is empty", "Write what should change")
		}
		frame, _ := c.Frame(note.Frame)
		note.Element = addressIn(now, frame.Board, left.Element)
		return nil
	},
	Choice: func(note *Note, _ *workspace.Snapshot, c *canvas.Canvas, _ Left) error {
		section, asks := choosing(c, note.Frame)
		if !asks {
			return fault.New(fault.Invalid, codeInvalid, "nothing is to be chosen there", "Reload the canvas")
		}
		note.Section = section
		return nil
	},
	Return: func(note *Note, now *workspace.Snapshot, _ *canvas.Canvas, left Left) error {
		if left.Rev < 1 || left.Rev > now.Rev {
			return fault.New(fault.Invalid, codeInvalid, "there is no such revision", "Reload the page")
		}
		note.Rev = left.Rev
		return nil
	},
}

const farthest = 40000

func inside(at float64) float64 { return math.Round(min(max(at, 0), farthest)) }

// plain cuts a text to its limit and takes out what could move the cursor of a terminal.
func plain(text string) string {
	text = strings.Map(func(r rune) rune {
		// The joiners hold together an emoji of several, and the letters of Persian and Hindi.
		if r == '\n' || r == '\u200c' || r == '\u200d' || unicode.IsPrint(r) {
			return r
		}
		if unicode.IsSpace(r) {
			return ' '
		}
		return -1
	}, text)
	if runes := []rune(text); len(runes) > longestText {
		text = string(runes[:longestText])
	}
	return strings.TrimSpace(text)
}

func choosing(c *canvas.Canvas, frame string) (section string, asks bool) {
	for _, page := range c.Pages {
		for _, s := range page.Sections {
			if slices.ContainsFunc(s.Frames, func(f canvas.Frame) bool { return f.ID == frame }) {
				return s.ID, s.Choose
			}
		}
	}
	return "", false
}

// addressIn returns the address when it is one of the board, else nothing.
func addressIn(now *workspace.Snapshot, name, address string) string {
	if address == "" || len(address) > longestAddress {
		return ""
	}
	doc, err := now.Build(canvas.Frame{ID: name, Board: name, Size: "desktop"})
	if err != nil {
		return ""
	}
	for _, root := range doc.Content {
		for node := range root.Elements() {
			if oid, _ := node.Attr(board.AddressAttr); oid != "" && board.Bare(oid) == board.Bare(address) {
				return address
			}
		}
	}
	return ""
}

// elementAt finds the smallest element that is shown at the place of a note. Without a browser
// the note keeps only its position.
func (s *Service) elementAt(ctx context.Context, note Note) string {
	if s.deps.Boxes == nil {
		return ""
	}
	boxes, err := s.deps.Boxes.Boxes(ctx, note.Frame)
	if err != nil {
		return ""
	}
	found, smallest := "", math.Inf(1)
	for address, box := range boxes {
		size := box.Width * box.Height
		if holds(box, note.X, note.Y) && (size < smallest || size == smallest && address > found) {
			found, smallest = address, size
		}
	}
	return found
}

func holds(box ports.Rect, x, y float64) bool {
	return x >= box.X && x < box.X+box.Width && y >= box.Y && y < box.Y+box.Height
}

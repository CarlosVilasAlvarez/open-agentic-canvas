// Package noting carries what the person says on the canvas to the agent, and what the agent answers.
// Notes are not part of the design: undoing a change never takes back what somebody asked for.
package noting

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// The kinds of note.
const (
	// Comment is something said about a place of a frame.
	Comment = "comment"
	// Choice picks one of the frames of a section that asks for it.
	Choice = "choice"
	// Return asks for a frame to be as it was at a revision.
	Return = "return"
)

// Note is one thing the person said.
type Note struct {
	ID   int       `json:"id"`
	Time time.Time `json:"time"`
	Kind string    `json:"kind"`
	// Frame is where it was said, and Element the address of what it is about, such as cart/pay.
	Frame   string `json:"frame"`
	Element string `json:"element,omitempty"`
	// X and Y are the place, in pixels of the frame.
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Text string  `json:"text,omitempty"`
	// Section is where a choice was made, and Rev the revision to return to.
	Section string `json:"section,omitempty"`
	Rev     int    `json:"rev,omitempty"`
	// Seen says that the agent has read it, Done that it has dealt with it, Reply what it says.
	Seen  bool   `json:"seen,omitempty"`
	Done  bool   `json:"done,omitempty"`
	Reply string `json:"reply,omitempty"`
}

// Store keeps the notes between runs.
type Store interface {
	LoadNotes(ctx context.Context) ([]Note, error)
	SaveNotes(ctx context.Context, notes []Note) error
}

// Design is the live design.
type Design interface{ Snapshot() *workspace.Snapshot }

// Boxes says where the shown elements of a frame are, by address.
type Boxes interface {
	Boxes(ctx context.Context, frameID string) (map[string]ports.Rect, error)
}

// Clock tells the time.
type Clock interface{ Now() time.Time }

// Deps are what the service needs.
type Deps struct {
	Store  Store
	Design Design
	// Boxes may be nil: a note then only knows the place it was left at.
	Boxes Boxes
	Clock Clock
	// Changed is called after every change of the notes.
	Changed func()
}

// Service keeps the notes and wakes the agents that wait for one.
type Service struct {
	deps  Deps
	mutex sync.Mutex
	notes []Note
	// arrived is closed, and made again, when the person says something.
	arrived chan struct{}
	// closed is closed once, when there is no more waiting to do.
	closed chan struct{}
	close  func()
}

// Open reads the notes there are.
func Open(ctx context.Context, deps Deps) (*Service, error) {
	notes, err := deps.Store.LoadNotes(ctx)
	if err != nil {
		return nil, err
	}
	notes = trusted(notes)
	if deps.Changed == nil {
		deps.Changed = func() {}
	}
	closed := make(chan struct{})
	return &Service{deps: deps, notes: notes, arrived: make(chan struct{}), closed: closed, close: sync.OnceFunc(func() { close(closed) })}, nil
}

// trusted leaves the notes that this service could have written. The file comes with the project, which
// can come from anyone, and outside the quotes an agent takes what it reads for the words of the tool.
func trusted(notes []Note) []Note {
	var kept []Note
	last := 0
	for _, note := range notes {
		_, known := kinds[note.Kind]
		named := canvas.ValidName(note.Frame) && (note.Section == "" || canvas.ValidName(note.Section))
		if !known || !named || !addressLike(note.Element) || note.ID <= last || len(kept) == mostNotes {
			continue
		}
		note.Text, note.Reply, last = plain(note.Text), plain(note.Reply), note.ID
		kept = append(kept, note)
	}
	return kept
}

// addressLike says whether a text can be the address of an element: one word.
func addressLike(text string) bool {
	return len(text) <= longestAddress && !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) })
}

// Close ends every wait for the person, so that a server that is leaving can answer and go.
func (s *Service) Close() { s.close() }

// All returns every note, oldest first.
func (s *Service) All() []Note {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]Note{}, s.notes...)
}

// Pending counts the notes the agent has not dealt with, and those of them it has not read.
func (s *Service) Pending() (open, unread int) {
	for _, note := range s.All() {
		if note.Done {
			continue
		}
		open++
		if !note.Seen {
			unread++
		}
	}
	return open, unread
}

// change replaces the notes, once they are kept.
func (s *Service) change(ctx context.Context, next func([]Note) ([]Note, error)) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	notes, err := next(append([]Note{}, s.notes...))
	if err != nil {
		return err
	}
	if err := s.deps.Store.SaveNotes(ctx, notes); err != nil {
		return err
	}
	s.notes = notes
	s.deps.Changed()
	return nil
}

// Package noting carries notes between the person and the agent; they are not part of the design, so undo keeps them.
package noting

import (
	"context"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

const (
	Comment = "comment"
	Choice  = "choice"
	// Return asks for a frame to be as it was at a revision.
	Return = "return"
)

type Note struct {
	ID      int       `json:"id"`
	Time    time.Time `json:"time"`
	Kind    string    `json:"kind"`
	Frame   string    `json:"frame"`
	Element string    `json:"element,omitempty"`
	// In pixels of the frame.
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	Text string  `json:"text,omitempty"`
	// Rev is the revision to return to.
	Section string `json:"section,omitempty"`
	Rev     int    `json:"rev,omitempty"`
	// Seen and Done are set by the agent.
	Seen  bool   `json:"seen,omitempty"`
	Done  bool   `json:"done,omitempty"`
	Reply string `json:"reply,omitempty"`
}

type Store interface {
	LoadNotes(ctx context.Context) ([]Note, error)
	SaveNotes(ctx context.Context, notes []Note) error
}

type Design interface{ Snapshot() *workspace.Snapshot }

// Boxes are keyed by element address.
type Boxes interface {
	Boxes(ctx context.Context, frameID string) (map[string]ports.Rect, error)
}

type Clock interface{ Now() time.Time }

type Deps struct {
	Store  Store
	Design Design
	// Boxes may be nil: a note then only knows its position.
	Boxes Boxes
	Clock Clock
	// Changed may be nil. It runs with the notes locked.
	Changed func()
}

type Service struct {
	deps  Deps
	mutex sync.Mutex
	notes []Note
	// arrived is closed and replaced when a note is left.
	arrived chan struct{}
	closed  chan struct{}
	close   func()
}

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

// The notes file comes with the project, so anyone may have written it, and an agent takes unquoted text as the words of the tool.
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

func addressLike(text string) bool {
	return len(text) <= longestAddress && !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) })
}

// Close ends every pending wait.
func (s *Service) Close() { s.close() }

func (s *Service) All() []Note {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	return append([]Note{}, s.notes...)
}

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

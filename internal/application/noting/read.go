package noting

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const longestWait = 300

// Input says which notes to read, and which are dealt with.
type Input struct {
	Done  []int  `json:"done,omitempty" doc:"Numbers of the notes you have dealt with: the person sees them ticked"`
	Reply string `json:"reply,omitempty" doc:"What you did about them, in a few words for the person; goes with done"`
	All   bool   `json:"all,omitempty" doc:"Also the ones already done"`
	Wait  int    `json:"wait,omitempty" doc:"When there is none, wait this many seconds for the person to leave one (at most 300; some clients give up after 60)"`
}

// Output is the notes, oldest first.
type Output struct {
	Notes []Note `json:"notes"`
	// Finished counts the notes that this call ticked.
	Finished int `json:"finished,omitempty"`
	waited   bool
}

// Notes ticks the notes that are dealt with and returns the others.
func (s *Service) Notes(ctx context.Context, in Input) (Output, error) {
	if in.Reply != "" && len(in.Done) == 0 {
		return Output{}, fault.New(fault.Invalid, codeInvalid, "a reply needs the notes it answers", `Send {"done":[1],"reply":"..."}`)
	}
	if len(in.Done) > 0 {
		if err := s.finish(ctx, in.Done, in.Reply); err != nil {
			return Output{}, err
		}
	}
	waiting := in.Wait > 0
	if waiting {
		s.await(ctx, time.Duration(min(in.Wait, longestWait))*time.Second)
	}
	notes, err := s.read(ctx, in.All)
	return Output{Notes: notes, Finished: len(in.Done), waited: waiting}, err
}

func (s *Service) finish(ctx context.Context, ids []int, reply string) error {
	return s.change(ctx, func(notes []Note) ([]Note, error) {
		for _, id := range ids {
			at := slices.IndexFunc(notes, func(n Note) bool { return n.ID == id })
			if at < 0 {
				return nil, missing(id)
			}
			// The person may have taken a note back and left another with its number.
			if !notes[at].Seen {
				return nil, fault.Newf(fault.Conflict, codeUnread, "note %d is new: you have not read it", id).
					WithFix("Read it with notes, then tick what you have dealt with")
			}
			notes[at].Seen, notes[at].Done, notes[at].Reply = true, true, plain(reply)
		}
		return notes, nil
	})
}

// await returns when there is an open note, or after the time.
func (s *Service) await(ctx context.Context, limit time.Duration) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for {
		s.mutex.Lock()
		arrived := s.arrived
		s.mutex.Unlock()
		if open, _ := s.Pending(); open > 0 {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-s.closed:
			return
		case <-arrived:
		}
	}
}

// read returns the open notes, or all of them, and marks them as read.
func (s *Service) read(ctx context.Context, all bool) ([]Note, error) {
	wanted := func(notes []Note) []Note {
		return slices.DeleteFunc(notes, func(n Note) bool { return n.Done && !all })
	}
	if _, unread := s.Pending(); unread == 0 {
		return wanted(s.All()), nil
	}
	// Those marked are those returned: the person may leave another right after.
	var marked []Note
	err := s.change(ctx, func(notes []Note) ([]Note, error) {
		for i := range notes {
			notes[i].Seen = true
		}
		marked = append(marked, notes...)
		return notes, nil
	})
	return wanted(marked), err
}

// Text lists what the person asks for, each with its number, and how to answer.
func (o Output) Text() string {
	var b strings.Builder
	if o.Finished > 0 {
		fmt.Fprintf(&b, "%d done\n", o.Finished)
	}
	if len(o.Notes) == 0 {
		b.WriteString("no open notes")
		if o.waited {
			b.WriteString(": the person left none meanwhile")
		}
		return b.String() + "\n"
	}
	var open []string
	b.WriteString("what the person says on the canvas:\n")
	for _, note := range o.Notes {
		b.WriteString(note.line() + "\n")
		if !note.Done {
			open = append(open, strconv.Itoa(note.ID))
		}
	}
	if len(open) > 0 {
		fmt.Fprintf(&b, "when each is dealt with: notes {\"done\":[%s],\"reply\":\"what you did\"}\n", strings.Join(open, ","))
	}
	return b.String()
}

func (n Note) line() string {
	// What the person wrote stays apart from what the tool says: always inside quotes, on one line.
	said := strconv.Quote(n.Text)
	line := fmt.Sprintf("%d. ", n.ID)
	switch n.Kind {
	case Choice:
		line += fmt.Sprintf("%s: chooses it among those of section %s", n.Frame, n.Section)
		// Only the variants of a board have one that can be kept.
		if strings.HasSuffix(n.Section, canvas.VariantsSuffix) {
			line += fmt.Sprintf(". Keep it with variants {\"keep\":%q}", n.Frame)
		}
	case Return:
		line += fmt.Sprintf("%s: wants it as it was at revision %d. See history {\"target\":%q} and screenshot {\"target\":%q,\"rev\":%d}, then restore",
			n.Frame, n.Rev, n.Frame, n.Frame, n.Rev)
	default:
		line += n.where() + ": " + said
	}
	if n.Kind != Comment && n.Text != "" {
		line += ". Says " + said
	}
	if n.Done {
		line += " (done" + cmp.Or(replied(n.Reply), ")")
	}
	return line
}

func replied(reply string) string {
	if reply == "" {
		return ""
	}
	return ": " + strconv.Quote(reply) + ")"
}

// where is the element, or the frame and the place in it.
func (n Note) where() string {
	if n.Element == "" {
		return fmt.Sprintf("%s at %.0f,%.0f", n.Frame, n.X, n.Y)
	}
	if board, _, _ := strings.Cut(n.Element, "/"); board != n.Frame {
		return n.Element + " in the frame " + n.Frame
	}
	return n.Element
}

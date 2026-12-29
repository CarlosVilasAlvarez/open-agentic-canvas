package httpapi

import (
	"cmp"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeNoNotes = "note.off"
	codeNoPast  = "history.off"
	codeNote    = "note.syntax"
)

// maxNote is several times the longest note: they also come from other computers.
const maxNote = 64 << 10

// noted refuses when this server keeps no notes.
func (s *Server) noted(w http.ResponseWriter) bool {
	if s.deps.Notes == nil {
		s.fail(w, fault.New(fault.Unavailable, codeNoNotes, "this server keeps no notes", ""))
	}
	return s.deps.Notes != nil
}

func (s *Server) viewNotes(w http.ResponseWriter, _ *http.Request) {
	if s.noted(w) {
		s.json(w, http.StatusOK, map[string]any{"notes": s.deps.Notes.All()})
	}
}

func (s *Server) leaveNote(w http.ResponseWriter, r *http.Request) {
	if !s.noted(w) {
		return
	}
	var left noting.Left
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxNote)).Decode(&left); err != nil {
		s.fail(w, fault.New(fault.Invalid, codeNote, "the note is not a JSON object, or is too large", ""))
		return
	}
	note, err := s.deps.Notes.Leave(r.Context(), left)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.json(w, http.StatusCreated, note)
}

func (s *Server) removeNote(w http.ResponseWriter, r *http.Request) {
	if !s.noted(w) {
		return
	}
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if err := s.deps.Notes.Remove(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type viewHistory struct {
	Frame viewFrame  `json:"frame"`
	Looks []viewLook `json:"looks"`
}

// viewLook is how the frame was from a revision on.
type viewLook struct {
	Rev     int       `json:"rev"`
	Time    time.Time `json:"time"`
	Summary string    `json:"summary"`
	Hash    string    `json:"hash"`
	Width   int       `json:"width"`
	Height  int       `json:"height"`
}

func (s *Server) viewHistory(w http.ResponseWriter, r *http.Request) {
	if s.deps.Past == nil {
		s.fail(w, fault.New(fault.Unavailable, codeNoPast, "this server shows no history", ""))
		return
	}
	frame, looks, err := s.deps.Past.Looks(r.Context(), r.PathValue("frame"))
	if err != nil {
		s.fail(w, err)
		return
	}
	view := viewHistory{Frame: s.frameOf(s.deps.Design.Snapshot(), frame), Looks: []viewLook{}}
	for _, look := range looks {
		size := look.Doc.Size
		view.Looks = append(view.Looks, viewLook{
			Rev: look.Rev, Time: look.Time, Summary: look.Summary, Hash: look.Doc.Hash,
			Width: size.Width, Height: cmp.Or(size.Height, view.Frame.Height),
		})
	}
	s.json(w, http.StatusOK, view)
}

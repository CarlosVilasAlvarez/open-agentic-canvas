package httpapi

import (
	"cmp"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/noting"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const codeNote = "note.syntax"

// Several times the longest note; notes also come from other computers.
const maxNote = 64 << 10

func (s *Server) viewNotes(w http.ResponseWriter, _ *http.Request) {
	s.json(w, http.StatusOK, map[string]any{"notes": s.deps.Notes.All()})
}

func (s *Server) leaveNote(w http.ResponseWriter, r *http.Request) {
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

type viewLook struct {
	Rev     int       `json:"rev"`
	Time    time.Time `json:"time"`
	Summary string    `json:"summary"`
	Hash    string    `json:"hash"`
	Width   int       `json:"width"`
	Height  int       `json:"height"`
}

func (s *Server) viewHistory(w http.ResponseWriter, r *http.Request) {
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

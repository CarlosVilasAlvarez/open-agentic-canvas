package httpapi

import (
	"cmp"
	"net/http"
	"strconv"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codeNoBrowser = "browser.missing"

const (
	defaultThumb = 400
	maxThumb     = 2000
)

type viewCanvas struct {
	Title string     `json:"title"`
	Rev   int        `json:"rev"`
	Pages []viewPage `json:"pages"`
	Flows []viewFlow `json:"flows"`
}

type viewPage struct {
	ID       string        `json:"id"`
	Title    string        `json:"title"`
	Sections []viewSection `json:"sections"`
}

type viewSection struct {
	ID     string      `json:"id"`
	Title  string      `json:"title"`
	Note   string      `json:"note"`
	Choose bool        `json:"choose"`
	Frames []viewFrame `json:"frames"`
}

type viewFrame struct {
	ID     string `json:"id"`
	Board  string `json:"board"`
	Title  string `json:"title"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Auto   bool   `json:"auto"`
	Hash   string `json:"hash"`
	Theme  string `json:"theme"`
}

type viewFlow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Start string `json:"start"`
	Steps int    `json:"steps"`
}

// canvasOf is what the viewer draws.
func (s *Server) canvasOf(snapshot *workspace.Snapshot) (viewCanvas, error) {
	c, err := snapshot.Canvas()
	if err != nil {
		return viewCanvas{}, err
	}
	view := viewCanvas{Title: c.Title, Rev: snapshot.Rev, Pages: []viewPage{}, Flows: flowsOf(snapshot)}
	for _, p := range c.Pages {
		page := viewPage{ID: p.ID, Title: cmp.Or(p.Title, p.ID), Sections: []viewSection{}}
		for _, section := range p.Sections {
			page.Sections = append(page.Sections, s.sectionOf(snapshot, section))
		}
		view.Pages = append(view.Pages, page)
	}
	return view, nil
}

func (s *Server) sectionOf(snapshot *workspace.Snapshot, section canvas.Section) viewSection {
	view := viewSection{ID: section.ID, Title: section.Title, Note: section.Note, Choose: section.Choose, Frames: []viewFrame{}}
	for _, frame := range section.Frames {
		view.Frames = append(view.Frames, s.frameOf(snapshot, frame))
	}
	return view
}

// frameOf describes a frame. One that cannot be built has no hash, and the viewer shows it empty.
func (s *Server) frameOf(snapshot *workspace.Snapshot, frame canvas.Frame) viewFrame {
	// The size was checked when canvas.json was read.
	size, _ := canvas.ParseSize(frame.Size)
	view := viewFrame{
		ID: frame.ID, Board: frame.Board, Title: cmp.Or(frame.Title, frame.Board),
		Width: size.Width, Height: size.Height, Auto: size.Auto, Theme: frame.Theme,
	}
	if size.Auto {
		view.Height = guessHeight(size.Width)
	}
	doc, err := snapshot.Build(frame)
	if err != nil {
		return view
	}
	view.Hash = doc.Hash
	if size.Auto && s.deps.Thumbnails != nil {
		if height, ok := s.deps.Thumbnails.Height(doc); ok {
			view.Height = height
		}
	}
	return view
}

// guessHeight stands in until a document of automatic height has been measured.
func guessHeight(width int) int {
	if width < 600 {
		return 844
	}
	return 900
}

func flowsOf(snapshot *workspace.Snapshot) []viewFlow {
	flows := []viewFlow{}
	for _, name := range snapshot.Names(workspace.Flows) {
		if f, err := snapshot.Flow(name); err == nil {
			flows = append(flows, viewFlow{ID: name, Title: cmp.Or(f.Title, name), Start: f.Start, Steps: len(f.Steps)})
		}
	}
	return flows
}

func (s *Server) viewCanvas(w http.ResponseWriter, _ *http.Request) {
	view, err := s.canvasOf(s.deps.Design.Snapshot())
	if err != nil {
		s.fail(w, err)
		return
	}
	s.json(w, http.StatusOK, view)
}

func (s *Server) viewFlow(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if s.deps.Playable == nil {
		s.fail(w, fault.Newf(fault.Unavailable, "play.missing", "this build cannot play %s", id))
		return
	}
	resolved, err := s.deps.Playable.Playable(id)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.json(w, http.StatusOK, resolved)
}

func (s *Server) viewThumb(w http.ResponseWriter, r *http.Request) {
	if s.deps.Thumbnails == nil {
		s.fail(w, fault.New(fault.Unavailable, codeNoBrowser, "there are no pictures without a browser", "Install Chromium"))
		return
	}
	width, err := strconv.Atoi(r.URL.Query().Get("w"))
	if err != nil || width <= 0 {
		width = defaultThumb
	}
	data, hash, err := s.thumb(r, min(width, maxThumb))
	if err != nil {
		s.fail(w, err)
		return
	}
	cache := revalidate
	// Only the picture that was asked for may be kept: a later one has another address.
	if r.URL.Query().Get("v") == hash {
		cache = immutable
	}
	w.Header().Set("Cache-Control", cache)
	s.file(w, r, types[".webp"], hash, data)
}

// thumb takes the picture of a frame as it is, or as it was after ?rev=.
func (s *Server) thumb(r *http.Request, width int) (data []byte, hash string, err error) {
	frame := r.PathValue("frame")
	rev, err := strconv.Atoi(r.URL.Query().Get("rev"))
	if err != nil || s.deps.Past == nil {
		return s.deps.Thumbnails.Thumb(r.Context(), frame, width)
	}
	return s.deps.Past.ThumbAt(r.Context(), rev, frame, width)
}

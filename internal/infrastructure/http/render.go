package httpapi

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/webfonts"
)

const codeState = "render.state"

// ownFrames keeps other sites from showing a page of this server inside theirs: they could talk to a
// board as the canvas does, or put a button of the canvas under somebody's pointer.
const ownFrames = "frame-ancestors 'self'"

// boardPolicy shuts a design into an opaque origin that can run its own code and show pictures
// and fonts, with no requests from scripts and no forms. It is not a seal: a design may load
// pictures and fonts from any https address, and so tell that address something. What keeps the
// operations from it is the token.
const boardPolicy = "sandbox allow-scripts allow-forms; form-action 'none'; default-src 'none'; script-src 'self' 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline' https:; img-src 'self' data: blob: https:; font-src 'self' data: https:; " +
	"media-src 'self' data: blob: https:; connect-src 'none'; base-uri 'none'; " + ownFrames

func (s *Server) render(w http.ResponseWriter, r *http.Request) {
	s.show(w, r, s.deps.Design.Snapshot())
}

// renderAt shows a frame as it was after a revision.
func (s *Server) renderAt(w http.ResponseWriter, r *http.Request) {
	if then, ok := s.then(w, r); ok {
		s.show(w, r, then)
	}
}

// then is the design at the revision in the address. It answers itself when there is none.
func (s *Server) then(w http.ResponseWriter, r *http.Request) (*workspace.Snapshot, bool) {
	rev, err := strconv.Atoi(r.PathValue("rev"))
	if err != nil {
		http.NotFound(w, r)
		return nil, false
	}
	then, err := s.deps.Design.At(r.Context(), rev)
	if err != nil {
		s.fail(w, err)
	}
	return then, err == nil
}

func (s *Server) show(w http.ResponseWriter, r *http.Request, snapshot *workspace.Snapshot) {
	frame, err := snapshot.Frame(r.PathValue("frame"))
	if err == nil {
		err = override(&frame, r.URL.Query())
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	doc, err := snapshot.Build(frame)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Content-Security-Policy", boardPolicy)
	w.Header().Set("Cache-Control", revalidate)
	page := []byte(webfonts.Localize(doc.HTML))
	// Not the hash of the document: a browser must not keep a page that this version serves otherwise.
	s.file(w, r, types[".html"], contentHash(page), page)
}

// font serves the copy of a web font that boards link.
func (s *Server) font(w http.ResponseWriter, r *http.Request) {
	open(w)
	if s.deps.Fonts == nil {
		http.NotFound(w, r)
		return
	}
	name := strings.TrimPrefix(r.URL.RequestURI(), webfonts.Path)
	data, kind, err := s.deps.Fonts.Get(r.Context(), name)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", immutable)
	s.file(w, r, kind, contentHash(data), data)
}

// override applies ?size=, ?theme= and ?state= on top of how the frame shows its board.
func override(frame *canvas.Frame, query url.Values) error {
	if size := query.Get("size"); size != "" {
		if _, err := canvas.ParseSize(size); err != nil {
			return err
		}
		frame.Size = size
	}
	if query.Has("theme") {
		frame.Theme = query.Get("theme")
	}
	text := query.Get("state")
	if text == "" {
		return nil
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(text), &values); err != nil {
		return fault.New(fault.Invalid, codeState, "state is not a JSON object", `Send state={"name": value}`)
	}
	// The frame's own map belongs to the snapshot and must not change.
	state := maps.Clone(frame.State)
	if state == nil {
		state = map[string]any{}
	}
	maps.Copy(state, values)
	frame.State = state
	return nil
}

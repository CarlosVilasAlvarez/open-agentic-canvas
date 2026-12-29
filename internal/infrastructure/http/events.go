package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

type frameChange struct {
	ID     string `json:"id"`
	Hash   string `json:"hash"`
	Height int    `json:"height"`
}

type frameChanges struct {
	Frames []frameChange `json:"frames"`
}

// seen is what a viewer was last told about.
type seen struct {
	view viewCanvas
	// files are the hashes of what redraws the whole canvas.
	files string
}

func (s *Server) seenNow() seen {
	snapshot := s.deps.Design.Snapshot()
	// A canvas that cannot be read draws as empty; fixing it changes files and redraws.
	view, err := s.canvasOf(snapshot)
	if err != nil {
		view = viewCanvas{}
	}
	var files string
	for _, path := range append(snapshot.Paths(workspace.CanvasFile), snapshot.Paths("flows/")...) {
		file, _ := snapshot.File(path)
		files += path + file.Hash + "\n"
	}
	return seen{view: view, files: files}
}

// difference is the event that brings a viewer from one state to another, if any is needed.
func difference(before, after seen) (event, bool) {
	old, now := before.view.frames(), after.view.frames()
	if before.files != after.files || !reflect.DeepEqual(before.view.layout(), after.view.layout()) {
		return event{"canvas", struct{}{}}, true
	}
	var changes frameChanges
	for i, f := range now {
		if f.Hash != old[i].Hash || f.Height != old[i].Height {
			changes.Frames = append(changes.Frames, frameChange{ID: f.ID, Hash: f.Hash, Height: f.Height})
		}
	}
	return event{"frames", changes}, len(changes.Frames) > 0
}

func (c viewCanvas) frames() []viewFrame {
	var all []viewFrame
	for _, p := range c.Pages {
		for _, s := range p.Sections {
			all = append(all, s.Frames...)
		}
	}
	return all
}

// layout is the canvas without what a `frames` event can change.
func (c viewCanvas) layout() []any {
	all := []any{c.Title, c.Flows}
	for _, p := range c.Pages {
		all = append(all, p.ID, p.Title)
		for _, s := range p.Sections {
			all = append(all, s.ID, s.Title, s.Note, s.Choose)
			for _, f := range s.Frames {
				f.Hash, f.Height = "", 0
				all = append(all, f)
			}
		}
	}
	return all
}

// measured tells viewers the height of a document that grows with its content.
func (s *Server) measured(frameID string, height int) {
	snapshot := s.deps.Design.Snapshot()
	frame, err := snapshot.Frame(frameID)
	if err != nil {
		return
	}
	doc, err := snapshot.Build(frame)
	if err != nil {
		return
	}
	s.deps.Hub.tell(event{"frames", frameChanges{[]frameChange{{ID: frameID, Hash: doc.Hash, Height: height}}}})
}

// follower remembers what one viewer was told, to tell it only what changed since.
type follower struct {
	server *Server
	last   seen
}

// catchUp sends what the viewer is missing.
func (f *follower) catchUp(out *stream) {
	now := f.server.seenNow()
	if e, ok := difference(f.last, now); ok {
		out.send(e)
	}
	f.last = now
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	viewer, leave := s.deps.Hub.join()
	defer leave()
	defer s.deps.Design.Subscribe(func(workspace.Event) { viewer.wake() })()
	if s.deps.Thumbnails != nil {
		s.deps.Thumbnails.Watch()
	}
	follower := &follower{server: s, last: s.seenNow()}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	out := &stream{w: w, control: http.NewResponseController(w)}
	out.write(": connected\n\n")
	heartbeat := time.NewTicker(s.deps.Heartbeat)
	defer heartbeat.Stop()
	for out.err == nil {
		select {
		case <-r.Context().Done():
			return
		case <-s.deps.Hub.done:
			return
		case <-heartbeat.C:
			out.write(": alive\n\n")
		case e := <-viewer.told:
			out.send(e)
		case <-viewer.changed:
			follower.catchUp(out)
		}
	}
}

// stream writes events until one cannot be written.
type stream struct {
	w       io.Writer
	control *http.ResponseController
	err     error
}

func (s *stream) write(text string) {
	if _, err := io.WriteString(s.w, text); err != nil {
		s.err = err
		return
	}
	s.err = s.control.Flush()
}

func (s *stream) send(e event) {
	data, err := json.Marshal(e.data)
	if err != nil {
		s.err = err
		return
	}
	s.write(fmt.Sprintf("event: %s\ndata: %s\n\n", e.name, data))
}

// Package httpapi serves the operations to agents and the viewer to people, on the loopback
// address only.
package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/webfonts"
)

const defaultHeartbeat = 15 * time.Second

// Deps is what the server is made of.
type Deps struct {
	Operations *operations.Registry
	Design     Design
	// Thumbnails may be nil: the viewer then has no pictures.
	Thumbnails Thumbnails
	// Past may be nil: there is then no history to look at.
	Past Past
	// Notes may be nil: the person can then only watch.
	Notes Notes
	// Playable may be nil: nothing can be played then.
	Playable Playable
	// Fonts may be nil: web fonts are then missing.
	Fonts Fonts
	// Bundles are the built browser files.
	Bundles fs.FS
	// Hub carries what is told to viewers.
	Hub *Hub
	// Port is the one the server listens on, which Host and Origin must name.
	Port int
	// Token is what a caller of the operations must send. Without one, none is answered.
	Token   string
	Version string
	// Project identifies the served folder to clients of this server.
	Project string
	// PID is this process, reported by /health.
	PID int
	Log *slog.Logger
	// Heartbeat keeps event streams alive; 15 seconds when zero.
	Heartbeat time.Duration
}

// Server is the HTTP handler. It knows when it was last used.
type Server struct {
	deps     Deps
	handler  http.Handler
	activity *activity
}

// New builds the server.
func New(deps Deps) *Server {
	if deps.Heartbeat <= 0 {
		deps.Heartbeat = defaultHeartbeat
	}
	s := &Server{deps: deps, activity: newActivity(time.Now)}
	if deps.Thumbnails != nil {
		deps.Thumbnails.OnHeight(s.measured)
	}
	s.handler = s.guard(s.routes())
	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/health" {
		defer s.activity.begin()()
	}
	s.handler.ServeHTTP(w, r)
}

// Idle is how long there has been no request and no viewer.
func (s *Server) Idle() time.Duration { return s.activity.idle() }

// Close ends the event streams, which would otherwise hold a shutdown.
func (s *Server) Close() { s.deps.Hub.Close() }

func (s *Server) routes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", s.health)
	// Browsers ask for it on their own; a missing one would be reported as a problem of a board.
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /api", s.reference)
	mux.HandleFunc("GET /api/{operation}", s.call)
	mux.HandleFunc("POST /api/{operation}", s.call)
	mux.HandleFunc("GET /{$}", s.page("viewer.html"))
	mux.HandleFunc("GET /play/{target...}", s.page("player.html"))
	mux.HandleFunc("GET /compare/{section}", s.page("compare.html"))
	mux.HandleFunc("GET /history/{frame}", s.page("compare.html"))
	mux.HandleFunc("GET /_oac/{file...}", s.bundle)
	mux.HandleFunc("GET /render/{frame}", s.render)
	mux.HandleFunc("GET /render/assets/{path...}", s.asset)
	mux.HandleFunc("GET /render/at/{rev}/{frame}", s.renderAt)
	mux.HandleFunc("GET /render/at/{rev}/assets/{path...}", s.assetAt)
	mux.HandleFunc("GET "+webfonts.Path, s.font)
	mux.HandleFunc("GET /assets/{path...}", s.asset)
	mux.HandleFunc("GET /view/canvas", s.viewCanvas)
	mux.HandleFunc("GET /view/flow/{id}", s.viewFlow)
	mux.HandleFunc("GET /view/thumb/{frame}", s.viewThumb)
	mux.HandleFunc("GET /view/history/{frame}", s.viewHistory)
	mux.HandleFunc("GET /view/notes", s.viewNotes)
	mux.HandleFunc("POST /view/notes", s.leaveNote)
	mux.HandleFunc("DELETE /view/notes/{id}", s.removeNote)
	mux.HandleFunc("GET /view/events", s.events)
	return mux
}

type health struct {
	OK      bool   `json:"ok"`
	Version string `json:"version"`
	PID     int    `json:"pid"`
	Project string `json:"project"`
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	s.json(w, http.StatusOK, health{OK: true, Version: s.deps.Version, PID: s.deps.PID, Project: s.deps.Project})
}

// Package httpapi serves the operations to agents and the viewer to people, on loopback only.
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

type Deps struct {
	Operations *operations.Registry
	Design     Design
	// May be nil.
	Thumbnails Thumbnails
	// May be nil.
	Past Past
	// May be nil.
	Notes Notes
	// May be nil.
	Playable Playable
	// May be nil.
	Fonts Fonts
	// The built browser files.
	Bundles fs.FS
	Hub     *Hub
	// Host and Origin must name it.
	Port int
	// Callers of the operations must send it; empty refuses them all.
	Token   string
	Version string
	Project string
	PID     int
	Log     *slog.Logger
	// 0 means defaultHeartbeat.
	Heartbeat time.Duration
}

type Server struct {
	deps     Deps
	handler  http.Handler
	activity *activity
}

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

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/health" {
		defer s.activity.begin()()
	}
	s.handler.ServeHTTP(w, r)
}

func (s *Server) Idle() time.Duration { return s.activity.idle() }

// Event streams would otherwise hold a shutdown.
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

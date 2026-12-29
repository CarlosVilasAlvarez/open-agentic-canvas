package testkit

import (
	"bytes"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/webassets"
)

// Boards serves the frames, assets and bundles of a design as the server of oac does.
func Boards(design *workspace.Workspace) http.Handler {
	asset := func(w http.ResponseWriter, r *http.Request) { serveAsset(design, w, r) }
	mux := http.NewServeMux()
	mux.Handle("/_oac/", http.StripPrefix("/_oac/", http.FileServerFS(webassets.Files())))
	mux.HandleFunc("/assets/{path...}", asset)
	mux.HandleFunc("/render/assets/{path...}", asset)
	mux.HandleFunc("/render/{frame}", func(w http.ResponseWriter, r *http.Request) {
		serveFrame(design.Snapshot(), w, r)
	})
	return mux
}

func serveAsset(design *workspace.Workspace, w http.ResponseWriter, r *http.Request) {
	name := workspace.AssetsDir + r.PathValue("path")
	file, found, err := design.ReadFile(r.Context(), name)
	switch {
	case err != nil:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	case !found:
		http.NotFound(w, r)
	default:
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(file.Data))
	}
}

func serveFrame(snapshot *workspace.Snapshot, w http.ResponseWriter, r *http.Request) {
	frame, err := snapshot.Frame(r.PathValue("frame"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err := override(&frame, r.URL.Query()); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	doc, err := snapshot.Build(frame)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, doc.HTML)
}

func override(frame *canvas.Frame, query url.Values) error {
	if size := query.Get("size"); size != "" {
		frame.Size = size
	}
	if query.Has("theme") {
		frame.Theme = query.Get("theme")
	}
	text := query.Get("state")
	if text == "" {
		return nil
	}
	// The frame's own map belongs to the snapshot and must not change.
	state := maps.Clone(frame.State)
	err := json.Unmarshal([]byte(text), &state)
	frame.State = state
	return err
}

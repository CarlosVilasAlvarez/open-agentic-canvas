package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"path"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codeMissingFile = "file.missing"

const (
	immutable  = "public, max-age=31536000, immutable"
	revalidate = "no-cache"
)

// types is explicit so the answer does not depend on what the machine has registered.
var types = map[string]string{
	".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".css": "text/css; charset=utf-8", ".json": "application/json", ".map": "application/json",
	".txt": "text/plain; charset=utf-8", ".md": "text/plain; charset=utf-8",
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".mp4": "video/mp4", ".webm": "video/webm", ".mp3": "audio/mpeg", ".wav": "audio/wav",
	".ogg": "audio/ogg", ".pdf": "application/pdf",
}

func typeOf(name string) string {
	if known, ok := types[path.Ext(name)]; ok {
		return known
	}
	return "application/octet-stream"
}

// file sends a content with its tag, or says that the client's copy is current.
func (s *Server) file(w http.ResponseWriter, r *http.Request, contentType, hash string, data []byte) {
	tag := `"` + hash + `"`
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", contentType)
	s.send(w, data)
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:16])
}

// open lets sandboxed boards, whose origin is opaque, load fonts and scripts.
func open(w http.ResponseWriter) { w.Header().Set("Access-Control-Allow-Origin", "*") }

func (s *Server) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", ownFrames)
		s.embedded(w, r, name, revalidate)
	}
}

func (s *Server) bundle(w http.ResponseWriter, r *http.Request) {
	open(w)
	cache := revalidate
	if r.URL.Query().Has("v") {
		cache = immutable
	}
	s.embedded(w, r, r.PathValue("file"), cache)
}

func (s *Server) embedded(w http.ResponseWriter, r *http.Request, name, cache string) {
	data, err := fs.ReadFile(s.deps.Bundles, name)
	if err != nil {
		s.fail(w, fault.Newf(fault.NotFound, codeMissingFile, "there is no %s in this build", name).
			WithFix("Build the browser files with `make web`"))
		return
	}
	w.Header().Set("Cache-Control", cache)
	s.file(w, r, typeOf(name), contentHash(data), data)
}

// asset serves a file of the design. It is sandboxed so that opening one, such as an SVG with a
// script, gives it no access to the server.
func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	openToBoards(w, r, name)
	if !fs.ValidPath(name) || name == "." {
		s.fail(w, missingAsset(name))
		return
	}
	file, ok, err := s.deps.Design.ReadFile(r.Context(), workspace.AssetsDir+name)
	if err != nil {
		s.fail(w, err)
		return
	}
	if !ok {
		s.fail(w, missingAsset(name))
		return
	}
	s.sendAsset(w, r, file)
}

// assetAt serves a file of the design as it was after a revision.
func (s *Server) assetAt(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("path")
	openToBoards(w, r, name)
	then, ok := s.then(w, r)
	if !ok {
		return
	}
	file, ok := then.File(workspace.AssetsDir + name)
	if !ok {
		s.fail(w, missingAsset(name))
		return
	}
	data, err := s.deps.Design.Content(r.Context(), file.Hash)
	if err != nil {
		s.fail(w, err)
		return
	}
	file.Data = data
	s.sendAsset(w, r, file)
}

func (s *Server) sendAsset(w http.ResponseWriter, r *http.Request, file workspace.File) {
	w.Header().Set("Cache-Control", revalidate)
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; img-src data:")
	s.file(w, r, typeOf(file.Path), file.Hash, file.Data)
}

func missingAsset(name string) error {
	return fault.Newf(fault.NotFound, codeMissingFile, "there is no asset %s", name).
		WithFix("Put the file in design/assets and link it as assets/<name>")
}

//go:build integration

package delivering_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/prototyping"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/chromium"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/webassets"
)

// project reads and writes a folder; a path may be absolute, to read designs from elsewhere.
type project struct{ root string }

func (p project) at(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(p.root, name)
}

func (p project) ReadProject(_ context.Context, name string) ([]byte, error) {
	data, err := os.ReadFile(p.at(name))
	if err != nil {
		return nil, fault.Newf(fault.NotFound, "file.missing", "cannot read %s", name)
	}
	return data, nil
}

func (p project) SaveProject(_ context.Context, name string, data []byte) error {
	if filepath.IsAbs(name) {
		return fault.Newf(fault.Invalid, "file.outside", "cannot write %s", name)
	}
	if err := os.MkdirAll(filepath.Dir(p.at(name)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p.at(name), data, 0o644)
}

func (p project) SaveShot(ctx context.Context, name string, data []byte) (string, error) {
	saved := "shots/" + name
	return saved, p.SaveProject(ctx, saved, data)
}

type fetcher struct{}

func (f fetcher) FetchFor(ctx context.Context, _, url string) ([]byte, string, error) {
	return f.Fetch(ctx, url)
}

func (fetcher) Fetch(ctx context.Context, url string) ([]byte, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, "", err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return nil, "", err
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	err = errors.Join(err, response.Body.Close())
	if response.StatusCode != http.StatusOK {
		err = errors.Join(err, fault.Newf(fault.NotFound, "fetch.status", "status %d", response.StatusCode))
	}
	return data, response.Header.Get("Content-Type"), err
}

// measurer adapts the inspection of the rendering feature.
type measurer struct{ service *rendering.Service }

func (m measurer) Measure(ctx context.Context, frame string) (delivering.Layout, error) {
	out, err := m.service.Inspect(ctx, rendering.InspectInput{Target: frame})
	if err != nil {
		return delivering.Layout{}, err
	}
	layout := delivering.Layout{Width: out.Width, Height: out.Height, Media: out.Media}
	for _, n := range out.Elements {
		styles := map[string]delivering.Style{}
		for name, s := range n.Styles {
			styles[name] = delivering.Style{Value: s.Value, Token: s.Token}
		}
		layout.Elements = append(layout.Elements, delivering.Measured{
			ID: n.ID, Depth: n.Depth, Tag: n.Tag, Component: n.Component, Role: n.Role, Name: n.Name, Text: n.Text,
			X: n.Box.X, Y: n.Box.Y, Width: n.Box.Width, Height: n.Box.Height, Hidden: n.Hidden,
			Styles: styles, TextStyle: n.TextStyle,
		})
	}
	for _, a := range out.Animations {
		layout.Animations = append(layout.Animations, delivering.Motion{
			ID: a.ID, Name: a.Name, Type: a.Type, Easing: a.Easing, Duration: a.Duration, Delay: a.Delay,
			Iterations: a.Iterations, Properties: a.Properties, Keyframes: a.Keyframes,
		})
	}
	return layout, nil
}

// harness is the feature over a real folder and a real browser.
type harness struct {
	t       *testing.T
	root    string
	base    string
	design  *workspace.Workspace
	service *delivering.Service
	browser *chromium.Browser
}

func script(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(webassets.Files(), name)
	if err != nil {
		t.Fatalf("run `make web` first: %v", err)
	}
	return string(data)
}

// boards serves what the server of the tool would: the built frames and the assets.
func boards(design *workspace.Workspace, runtime string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_oac/board.js" {
			w.Header().Set("Content-Type", "text/javascript")
			_, _ = io.WriteString(w, runtime)
			return
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/assets/"); ok || strings.HasPrefix(r.URL.Path, "/render/assets/") {
			if !ok {
				name = strings.TrimPrefix(r.URL.Path, "/render/assets/")
			}
			file, found, _ := design.ReadFile(r.Context(), "assets/"+name)
			if !found {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(file.Data)
			return
		}
		serveFrame(design, w, r)
	}
}

func serveFrame(design *workspace.Workspace, w http.ResponseWriter, r *http.Request) {
	snapshot := design.Snapshot()
	frame, err := snapshot.Frame(strings.TrimPrefix(r.URL.Path, "/render/"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	override(&frame, r)
	doc, err := snapshot.Build(frame)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, doc.HTML)
}

func override(frame *canvas.Frame, r *http.Request) {
	query := r.URL.Query()
	if size := query.Get("size"); size != "" {
		frame.Size = size
	}
	if theme := query.Get("theme"); theme != "" {
		frame.Theme = theme
	}
	if state := query.Get("state"); state != "" {
		values := map[string]any{}
		if json.Unmarshal([]byte(state), &values) == nil {
			frame.State = values
		}
	}
}

func start(t *testing.T, files map[string]string) *harness {
	t.Helper()
	return startAt(t, t.TempDir(), files)
}

func startAt(t *testing.T, root string, files map[string]string) *harness {
	t.Helper()
	for name, text := range files {
		if err := (project{root}).SaveProject(t.Context(), name, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	folder, err := disk.Open(filepath.Join(root, "design"))
	if err != nil {
		t.Fatal(err)
	}
	design, err := workspace.Open(t.Context(), workspace.Deps{Disk: folder, Journal: folder.Journal(), Clock: clock{}})
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(boards(design, script(t, "board.js")))
	t.Cleanup(server.Close)
	browser := chromium.New(chromium.Options{Binary: os.Getenv("OAC_CHROMIUM"), PageLimit: time.Minute})
	t.Cleanup(func() {
		if err := browser.Close(); err != nil {
			t.Error(err)
		}
	})
	base := func() string { return server.URL }
	store := project{root}
	renderer := rendering.New(rendering.Deps{
		Workspace: design, Browser: browser, BaseURL: base, Scripts: script(t, "inspect.js"),
		Shots: store, Files: store,
	})
	service := delivering.New(delivering.Deps{
		Workspace: design, Browser: browser, BaseURL: base, Project: store, Shots: store,
		Measure: measurer{renderer}, Fetcher: fetcher{},
		CaptureScript: script(t, "capture.js"), RuntimeScript: script(t, "board.js"),
		Prototypes: prototyping.New(prototyping.Deps{Workspace: design}),
		Player: delivering.PlayerFiles{
			Page: script(t, "player.html"), Style: script(t, "player.css"),
			Script: script(t, "player.js"), Icon: script(t, "player.svg"),
		},
	})
	return &harness{t: t, root: root, base: server.URL, design: design, service: service, browser: browser}
}

type clock struct{}

func (clock) Now() time.Time { return time.Now() }

func (h *harness) context() context.Context {
	ctx, cancel := context.WithTimeout(h.t.Context(), 120*time.Second)
	h.t.Cleanup(cancel)
	return ctx
}

func (h *harness) read(name string) string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.root, name))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

func (h *harness) file(name string) string {
	file, _ := h.design.Snapshot().File(name)
	return string(file.Data)
}

func wantFault(t *testing.T, err error, kind fault.Kind, code string) {
	t.Helper()
	found := new(fault.Error)
	if !errors.As(err, &found) || found.Kind != kind || found.Code != code {
		t.Fatalf("error %v, want %s %s", err, kind, code)
	}
}

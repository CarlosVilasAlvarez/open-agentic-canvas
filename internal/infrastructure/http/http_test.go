package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/noting"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/rendering"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	httpapi "github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/http"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/operations"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/testdoubles"
)

const canvasJSON = `{"title":"Shop","pages":[{"id":"main","sections":[{"id":"s","frames":[
{"id":"cart","board":"cart","size":"phone","state":{"n":1}},{"id":"doc","board":"doc","size":"page"}]}]}]}`

var design = map[string]string{
	"canvas.json":      canvasJSON,
	"boards/cart.html": `<script type="application/json" data-state>{"n":0}</script><main data-on-click="n = 1">{{n}}</main>`,
	"boards/doc.html":  `<main><button data-on-click="back()">x</button></main>`,
	"flows/buy.json":   `{"start":"cart","steps":[{"note":"hi"}]}`,
	"assets/a.svg":     `<svg/>`,
	"assets/b.env":     `SECRET`,
}

type input struct {
	Name string `json:"name,omitempty"`
}

type output struct {
	Said string `json:"said"`
}

func (o output) Text() string { return "said " + o.Said }

func (output) Pictures() []ports.Picture {
	return []ports.Picture{{Name: "p", MIME: "image/png", Data: []byte("png"), Path: "p.png"}}
}

var errBoom = errors.New("secret /home/x")

func registry() *operations.Registry {
	return operations.NewRegistry(
		operations.Define(operations.Operation{Name: "say", Summary: "Says", Details: "More"},
			func(_ context.Context, in input) (output, error) {
				switch in.Name {
				case "boom":
					return output{}, errBoom
				case "busy":
					return output{}, fault.New(fault.Conflict, "say.busy", "busy", "wait")
				}
				return output{Said: in.Name}, nil
			}),
		operations.Define(operations.Operation{Name: "change", Writes: true},
			func(context.Context, struct{}) (map[string]int, error) { return map[string]int{"rev": 1}, nil }),
	)
}

type thumbs struct {
	measured func(string, int)
	broken   error
}

func (t *thumbs) Thumb(_ context.Context, id string, width int) ([]byte, string, error) {
	if id != "cart" {
		return nil, "", fault.New(fault.NotFound, "frame.missing", "no", "")
	}
	return []byte("webp"), "h1", t.broken
}
func (t *thumbs) Height(*workspace.Document) (int, bool) { return 1234, true }
func (t *thumbs) Watch()                                 {}
func (t *thumbs) OnHeight(f func(string, int))           { t.measured = f }

type notes struct{ left []noting.Note }

func (n *notes) All() []noting.Note { return n.left }
func (n *notes) Leave(_ context.Context, left noting.Left) (noting.Note, error) {
	if left.Frame != "cart" {
		return noting.Note{}, fault.New(fault.NotFound, "note.missing", "no", "")
	}
	n.left = append(n.left, noting.Note{ID: len(n.left) + 1, Frame: left.Frame, Text: left.Text})
	return n.left[len(n.left)-1], nil
}
func (n *notes) Remove(_ context.Context, id int) error {
	if id != 1 {
		return fault.New(fault.NotFound, "note.missing", "no", "")
	}
	return nil
}
func (n *notes) Pending() (open, unread int) { return len(n.left), len(n.left) }

type past struct{ design *workspace.Workspace }

func (p past) Looks(_ context.Context, id string) (canvas.Frame, []rendering.Look, error) {
	frame, err := p.design.Snapshot().Frame(id)
	if err != nil {
		return frame, nil, err
	}
	doc, err := p.design.Snapshot().Build(frame)
	return frame, []rendering.Look{{Rev: 1, Summary: "first", Doc: doc}}, err
}
func (past) ThumbAt(context.Context, int, string, int) ([]byte, string, error) {
	return []byte("old webp"), "h0", nil
}

type player struct{}

func (player) Playable(id string) (any, error) {
	if id != "buy" {
		return nil, fault.New(fault.NotFound, "flow.missing", "no", "")
	}
	return map[string]string{"id": id}, nil
}

type fonts struct{}

func (fonts) Localize(html string) string { return html }

func (fonts) Get(_ context.Context, name string) (data []byte, contentType string, err error) {
	if name != "key/files/s/a.woff2" {
		return nil, "", fault.New(fault.NotFound, "font.missing", "no", "")
	}
	return []byte("font " + name), "font/woff2", nil
}

type fixture struct {
	server *httpapi.Server
	design *workspace.Workspace
	hub    *httpapi.Hub
	thumbs *thumbs
	notes  *notes
}

func setup(t *testing.T, change func(*httpapi.Deps)) *fixture {
	t.Helper()
	w, _, err := testdoubles.Open(design)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{design: w, hub: httpapi.NewHub(), thumbs: &thumbs{}, notes: &notes{}}
	deps := httpapi.Deps{
		Operations: registry(), Design: w, Hub: f.hub, Port: 4700, Version: "v1", Project: "p", PID: 7, Token: token,
		Thumbnails: f.thumbs, Playable: player{}, Past: past{w}, Notes: f.notes, Fonts: fonts{}, Log: slog.New(slog.DiscardHandler),
		Bundles: fstest.MapFS{"viewer.html": {Data: []byte("<v>")}, "player.html": {Data: []byte("<p>")}, "compare.html": {Data: []byte("<c>")}, "viewer.js": {Data: []byte("js")}},
	}
	if change != nil {
		change(&deps)
	}
	f.server = httpapi.New(deps)
	return f
}

const token = "the-token"

type call struct {
	method, target, body string
	headers              map[string]string
}

func (f *fixture) do(c call) *httptest.ResponseRecorder {
	method := c.method
	if method == "" {
		method = http.MethodGet
	}
	r := httptest.NewRequest(method, "http://127.0.0.1:4700"+c.target, strings.NewReader(c.body))
	if method == http.MethodPost {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Authorization", "Bearer "+token)
	for name, value := range c.headers {
		if name == "Host" {
			r.Host = value
		} else {
			r.Header.Set(name, value)
		}
	}
	w := httptest.NewRecorder()
	f.server.ServeHTTP(w, r)
	return w
}

func TestServer_answersEachRequest(t *testing.T) {
	f := setup(t, nil)
	post := http.MethodPost
	tests := []struct {
		name   string
		call   call
		status int
		body   string
	}{
		{"health", call{target: "/health"}, 200, `{"ok":true,"version":"v1","pid":7,"project":"p"}`},
		{"short reference", call{target: "/api"}, 200, `{"name":"say","summary":"Says","writes":false}`},
		{"full reference", call{target: "/api?full=1"}, 200, `"details":"More","schema":{`},
		{"JSON", call{method: post, target: "/api/say", body: `{"name":"a"}`}, 200, `"pictures":[{"name":"p","mime":"image/png","path":"p.png"}]`},
		{"inline pictures", call{method: post, target: "/api/say?pictures=inline", body: `{}`}, 200, `"data":"cG5n"`},
		{"text", call{method: post, target: "/api/say", body: `{"name":"a"}`, headers: map[string]string{"Accept": "text/plain"}}, 200, "said a"},
		{"bundle", call{method: post, target: "/api/say", body: `{}`, headers: map[string]string{"Accept": httpapi.Bundle}}, 200, `{"text":"said ","pictures":[{"name":"p","mime":"image/png","path":"p.png","data":"cG5n"}]}`},
		{"no pictures", call{method: post, target: "/api/change", body: `{}`}, 200, `{"rev":1}`},
		{"query", call{target: "/api/say?name=q", headers: map[string]string{"Accept": "text/plain"}}, 200, "said q"},
		{"repeated query", call{target: "/api/say?name=q&name=r"}, 400, "input.type"},
		{"write with GET", call{target: "/api/change"}, 405, "http.method"},
		{"unknown", call{method: post, target: "/api/nope", body: `{}`}, 404, `The operations are say, change`},
		{"bad input", call{method: post, target: "/api/say", body: `{"x":1}`}, 400, "input.unknown_field"},
		{"fault", call{method: post, target: "/api/say", body: `{"name":"busy"}`}, 409, `{"code":"say.busy","message":"busy","fix":"wait"}`},
		{"internal", call{method: post, target: "/api/say", body: `{"name":"boom"}`}, 500, `"code":"internal"`},
		{"too large", call{method: post, target: "/api/say", body: strings.Repeat(" ", 33<<20)}, 413, "http.too_large"},
		{"foreign host", call{target: "/health", headers: map[string]string{"Host": "evil.test:4700"}}, 403, "http.host"},
		{"wrong port", call{target: "/", headers: map[string]string{"Host": "127.0.0.1:80"}}, 403, "http.host"},
		{"localhost", call{target: "/health", headers: map[string]string{"Host": "localhost:4700"}}, 200, "ok"},
		{"ipv6", call{target: "/health", headers: map[string]string{"Host": "[::1]:4700"}}, 200, "ok"},
		{"null origin", call{target: "/api", headers: map[string]string{"Origin": "null"}}, 403, "http.origin"},
		{"foreign origin on view", call{target: "/view/canvas", headers: map[string]string{"Origin": "http://evil.test"}}, 403, "http.origin"},
		{"own origin", call{target: "/api", headers: map[string]string{"Origin": "http://localhost:4700"}}, 200, "say"},
		{"sandbox may load bundles", call{target: "/_oac/viewer.js", headers: map[string]string{"Origin": "null"}}, 200, "js"},
		{"no token", call{method: post, target: "/api/say", body: `{}`, headers: map[string]string{"Authorization": ""}}, 401, "http.token"},
		{"wrong token", call{target: "/api/say", headers: map[string]string{"Authorization": "Bearer nope"}}, 401, "server.json"},
		{"reference needs it too", call{target: "/api", headers: map[string]string{"Authorization": ""}}, 401, "http.token"},
		{"viewing needs none", call{target: "/view/canvas", headers: map[string]string{"Authorization": ""}}, 200, "{"},
		{"tailnet looks", call{target: "/", headers: map[string]string{"Host": "pc.tail1.ts.net:4700", "Sec-Fetch-Site": "same-origin"}}, 200, "<v>"},
		{"tailnet own origin", call{target: "/view/canvas", headers: map[string]string{"Host": "pc.tail1.ts.net", "Sec-Fetch-Site": "same-origin", "Origin": "https://pc.tail1.ts.net"}}, 200, "{"},
		{"tailnet foreign origin", call{target: "/view/canvas", headers: map[string]string{"Host": "pc.tail1.ts.net", "Sec-Fetch-Site": "same-origin", "Origin": "https://evil.test"}}, 403, "http.origin"},
		{"tailnet reads no operation", call{target: "/api/say?name=q", headers: map[string]string{"Host": "pc.tail1.ts.net", "Sec-Fetch-Site": "same-origin"}}, 403, "http.view_only"},
		{"tailnet runs no operation", call{method: post, target: "/api/change", body: "{}", headers: map[string]string{"Host": "pc.tail1.ts.net", "Sec-Fetch-Site": "same-origin"}}, 403, "http.view_only"},
		{"tailnet name that a hostile network points here", call{target: "/view/canvas", headers: map[string]string{"Host": "pc.tail1.ts.net", "X-Forwarded-For": "100.1.1.1"}}, 403, "over https"},
		{"like a tailnet", call{target: "/", headers: map[string]string{"Host": "pc.ts.net.evil.test"}}, 403, "http.host"},
		{"another site reads", call{target: "/view/canvas", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}}, 403, "http.origin"},
		{"another port reads", call{target: "/view/canvas", headers: map[string]string{"Sec-Fetch-Site": "same-site"}}, 403, "http.origin"},
		{"its own page reads", call{target: "/view/canvas", headers: map[string]string{"Sec-Fetch-Site": "same-origin"}}, 200, "{"},
		{"a board loads a picture", call{target: "/assets/a.svg", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}}, 200, "<svg/>"},
		{"through a proxy with a local name", call{target: "/api/say?name=q", headers: map[string]string{"X-Forwarded-For": "203.0.113.9"}}, 403, "http.view_only"},
		{"wrong content type", call{method: post, target: "/api/say", body: "a=1", headers: map[string]string{"Content-Type": "text/plain"}}, 415, "http.content_type"},
		{"viewer", call{target: "/"}, 200, "<v>"},
		{"player", call{target: "/play/anything"}, 200, "<p>"},
		{"favicon", call{target: "/favicon.ico"}, 204, ""},
		{"missing bundle", call{target: "/_oac/nope.js"}, 404, "file.missing"},
		{"web font", call{target: "/_fonts/key/files/s/a.woff2"}, 200, "font key/files/s/a.woff2"},
		{"asset", call{target: "/assets/a.svg"}, 200, "<svg/>"},
		{"asset from a board", call{target: "/render/assets/a.svg"}, 200, "<svg/>"},
		{"missing asset", call{target: "/assets/b.svg"}, 404, "file.missing"},
		{"render", call{target: "/render/cart"}, 200, `"set":{"n":1}`},
		{"render a board", call{target: "/render/doc?size=phone&theme=dark"}, 200, `data-theme="dark"`},
		{"render with state", call{target: `/render/cart?state={"m":2}`}, 200, `"set":{"m":2,"n":1}`},
		{"state on a board without one", call{target: `/render/doc?state={"m":2}`}, 200, `"set":{"m":2}`},
		{"bad state", call{target: "/render/cart?state=x"}, 400, "render.state"},
		{"bad size", call{target: "/render/cart?size=x"}, 400, "canvas.size"},
		{"missing board", call{target: "/render/nope"}, 404, "board.missing"},
		{"canvas", call{target: "/view/canvas"}, 200, `"height":1234,"auto":true`},
		{"flows of the canvas", call{target: "/view/canvas"}, 200, `"flows":[{"id":"buy","title":"buy","start":"cart","steps":1}]`},
		{"flow", call{target: "/view/flow/buy"}, 200, `{"id":"buy"}`},
		{"missing flow", call{target: "/view/flow/no"}, 404, "flow.missing"},
		{"thumbnail", call{target: "/view/thumb/cart?w=99999&v=h1"}, 200, "webp"},
		{"thumbnail of the past", call{target: "/view/thumb/cart?w=200&rev=1"}, 200, "old webp"},
		{"history", call{target: "/view/history/cart"}, 200, `"looks":[{"rev":1,`},
		{"history of nothing", call{target: "/view/history/nope"}, 404, "board.missing"},
		{"compare", call{target: "/compare/s"}, 200, "<c>"},
		{"history page", call{target: "/history/cart"}, 200, "<c>"},
		{"render the past", call{target: "/render/at/1/cart"}, 200, `"set":{"n":1}`},
		{"asset of the past", call{target: "/render/at/1/assets/a.svg"}, 200, "<svg/>"},
		{"no such past", call{target: "/render/at/99/cart"}, 404, "history.missing"},
		{"bad past", call{target: "/render/at/x/cart"}, 404, ""},
		{"missing asset of the past", call{target: "/render/at/1/assets/b.svg"}, 404, "file.missing"},
		{"missing thumbnail", call{target: "/view/thumb/nope"}, 404, "frame.missing"},
	}
	for _, test := range tests {
		w := f.do(test.call)
		if w.Code != test.status || !strings.Contains(w.Body.String(), test.body) {
			t.Errorf("%s: %d %.600s", test.name, w.Code, w.Body)
		}
		if strings.Contains(w.Body.String(), "secret") {
			t.Errorf("%s: leaked an internal error", test.name)
		}
	}
}

func TestServer_setsTheHeadersThatKeepItSafeAndFast(t *testing.T) {
	f := setup(t, nil)
	tests := []struct{ target, header, want string }{
		{"/render/cart", "Content-Security-Policy", "sandbox allow-scripts"},
		{"/render/cart", "Content-Security-Policy", "connect-src 'none'"},
		{"/render/cart", "Content-Security-Policy", "frame-ancestors 'self'"},
		{"/", "Content-Security-Policy", "frame-ancestors 'self'"},
		{"/play/cart", "Content-Security-Policy", "frame-ancestors 'self'"},
		{"/compare/s", "Content-Security-Policy", "frame-ancestors 'self'"},
		{"/assets/a.svg", "Content-Security-Policy", "sandbox;"},
		{"/assets/a.svg", "Content-Type", "image/svg+xml"},
		{"/assets/a.svg", "X-Content-Type-Options", "nosniff"},
		{"/_oac/viewer.js?v=1", "Cache-Control", "immutable"},
		{"/_oac/viewer.js", "Cache-Control", "no-cache"},
		{"/view/thumb/cart?v=h1", "Cache-Control", "immutable"},
		{"/view/thumb/cart?v=old", "Cache-Control", "no-cache"},
	}
	for _, test := range tests {
		if got := f.do(call{target: test.target}).Header().Get(test.header); !strings.Contains(got, test.want) {
			t.Errorf("%s %s: %q", test.target, test.header, got)
		}
	}
	for _, target := range []string{"/render/cart", "/_oac/viewer.js"} {
		tag := f.do(call{target: target}).Header().Get("ETag")
		again := f.do(call{target: target, headers: map[string]string{"If-None-Match": tag}})
		if tag == "" || again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Errorf("%s: %q %d", target, tag, again.Code)
		}
	}
}

func TestServer_saysWhatItCannotDoWithoutABrowser(t *testing.T) {
	f := setup(t, nil)
	f.thumbs.broken = fault.New(fault.Unavailable, "browser.missing", "no browser", "get one")
	w := f.do(call{target: "/view/thumb/cart"})
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), `"fix":"get one"`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if httpapi.Kind(503) != fault.Unavailable || httpapi.Kind(418) != fault.Invalid {
		t.Error("statuses do not map back")
	}
}

func TestServer_sharesWithAnOpaqueOriginOnlyWhatCannotBeReadOrIsAMask(t *testing.T) {
	f := setup(t, nil)
	for _, test := range []struct{ target, origin, loaded, want string }{
		{"/assets/a.svg", "null", "font", "null"},
		{"/assets/a.svg", "null", "image", "null"},
		{"/assets/b.env", "null", "font", "null"},
		{"/assets/b.env", "null", "image", ""},
		{"/assets/a.svg", "null", "empty", ""},
		{"/assets/a.svg", "null", "", ""},
		{"/assets/a.svg", "https://evil.test", "font", ""},
		{"/assets/a.svg", "", "", ""},
	} {
		w := f.do(call{target: test.target, headers: map[string]string{"Origin": test.origin, "Sec-Fetch-Dest": test.loaded}})
		if got := w.Header().Get("Access-Control-Allow-Origin"); got != test.want {
			t.Errorf("%s from %q as %q: %q", test.target, test.origin, test.loaded, got)
		}
	}
}

type events struct {
	lines *bufio.Scanner
}

func (e *events) next(t *testing.T) (name, data string) {
	t.Helper()
	for e.lines.Scan() {
		line := e.lines.Text()
		if value, ok := strings.CutPrefix(line, "event: "); ok {
			name = value
		}
		if value, ok := strings.CutPrefix(line, "data: "); ok {
			return name, value
		}
	}
	t.Fatal("the stream ended")
	return "", ""
}

// A ResponseRecorder cannot be read while the handler runs.
type pipe struct {
	*io.PipeWriter
	header http.Header
}

func (p pipe) Header() http.Header { return p.header }
func (p pipe) WriteHeader(int)     {}
func (p pipe) Flush()              {}

func TestEvents_tellViewersWhatChanged(t *testing.T) {
	f := setup(t, nil)
	reader, writer := io.Pipe()
	done := make(chan struct{})
	request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4700/view/events", nil)
	go func() {
		defer close(done)
		f.server.ServeHTTP(pipe{writer, http.Header{}}, request)
		_ = writer.Close()
	}()
	stream := &events{bufio.NewScanner(reader)}
	if !stream.lines.Scan() || stream.lines.Text() != ": connected" {
		t.Fatal("not connected")
	}
	commit := func(path, text string) {
		go func() {
			_, err := f.design.Commit(context.Background(), workspace.Commit{Changes: []workspace.Change{{Path: path, Data: []byte(text)}}})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	commit("boards/cart.html", "<main>new</main>")
	if name, data := stream.next(t); name != "frames" || !strings.Contains(data, `"id":"cart"`) || strings.Contains(data, `"id":"doc"`) {
		t.Errorf("got %s %s", name, data)
	}
	commit("flows/buy.json", `{"start":"cart","steps":[{"note":"other"}]}`)
	if name, _ := stream.next(t); name != "canvas" {
		t.Errorf("got %s", name)
	}
	go f.thumbs.measured("doc", 999)
	if name, data := stream.next(t); name != "frames" || !strings.Contains(data, `"height":999`) {
		t.Errorf("got %s %s", name, data)
	}
	f.thumbs.measured("nope", 1)
	shown := make(chan int, 1)
	go func() { shown <- f.hub.Show("cart") }()
	if name, data := stream.next(t); name != "show" || data != `{"target":"cart"}` {
		t.Errorf("got %s %s", name, data)
	}
	if viewers := <-shown; viewers != 1 {
		t.Errorf("viewers %d", viewers)
	}
	if f.server.Idle() != 0 {
		t.Error("a viewer counts as use")
	}
	f.server.Close()
	f.server.Close()
	<-done
	if f.server.Idle() <= 0 {
		t.Error("idle should count from the last use")
	}
}

func TestReference_isJSON(t *testing.T) {
	var reference struct {
		Operations []struct{ Name string }
	}
	if err := json.Unmarshal(setup(t, nil).do(call{target: "/api"}).Body.Bytes(), &reference); err != nil || len(reference.Operations) != 2 {
		t.Errorf("%v %+v", err, reference)
	}
}

func TestServer_takesTheNotesOfThoseWhoMayLook(t *testing.T) {
	const note = `{"kind":"comment","frame":"cart","text":"a"}`
	post, remove := http.MethodPost, http.MethodDelete
	here := map[string]string{"Origin": "http://127.0.0.1:4700", "Authorization": ""}
	remote := func(more map[string]string) map[string]string {
		headers := map[string]string{"Host": "pc.tail1.ts.net", "Origin": "https://pc.tail1.ts.net", "Authorization": "", "Sec-Fetch-Site": "same-origin", "Tailscale-User-Login": "ana@example.com"}
		maps.Copy(headers, more)
		return headers
	}
	tests := []struct {
		name   string
		call   call
		status int
		body   string
	}{
		{"on this computer", call{method: post, target: "/view/notes", body: note, headers: here}, 201, `"id":1`},
		{"list", call{target: "/view/notes", headers: here}, 200, `{"notes":[{"id":1,`},
		{"remove", call{method: remove, target: "/view/notes/1", headers: here}, 204, ""},
		{"remove what is not there", call{method: remove, target: "/view/notes/9", headers: here}, 404, "note.missing"},
		{"remove a word", call{method: remove, target: "/view/notes/x", headers: here}, 404, ""},
		{"a frame that is not there", call{method: post, target: "/view/notes", body: `{}`, headers: here}, 404, "note.missing"},
		{"not JSON", call{method: post, target: "/view/notes", body: `x`, headers: here}, 400, "note.syntax"},
		{"another site", call{method: post, target: "/view/notes", body: note, headers: map[string]string{"Origin": "https://evil.test"}}, 403, "http.origin"},
		{"a board", call{method: post, target: "/view/notes", body: note, headers: map[string]string{"Origin": "null"}}, 403, "http.origin"},
		{"no origin", call{method: post, target: "/view/notes", body: note}, 403, "http.origin"},
		{"somebody of the tailnet", call{method: post, target: "/view/notes", body: note, headers: remote(nil)}, 201, `"id":2`},
		{"removes from the tailnet", call{method: remove, target: "/view/notes/1", headers: remote(nil)}, 204, ""},
		{"nobody known", call{method: post, target: "/view/notes", body: note, headers: remote(map[string]string{"Tailscale-User-Login": ""})}, 403, "http.view_only"},
		{"from the internet", call{method: post, target: "/view/notes", body: note, headers: remote(map[string]string{"Tailscale-Funnel-Request": "?1"})}, 403, "http.view_only"},
		{"from the internet with a local name", call{method: post, target: "/view/notes", body: note, headers: remote(map[string]string{"Host": "127.0.0.1:4700", "Origin": "http://127.0.0.1:4700", "Tailscale-Funnel-Request": "?1"})}, 403, "http.view_only"},
		{"another site through the tailnet", call{method: post, target: "/view/notes", body: note, headers: remote(map[string]string{"Origin": "https://evil.test"})}, 403, "http.origin"},
		{"operations stay closed", call{method: post, target: "/api/change", body: "{}", headers: remote(nil)}, 403, "http.view_only"},
	}
	f := setup(t, nil)
	for _, test := range tests {
		w := f.do(test.call)
		if w.Code != test.status || !strings.Contains(w.Body.String(), test.body) {
			t.Errorf("%s: %d %.300s", test.name, w.Code, w.Body)
		}
	}
}

func TestServer_remindsTheAgentOfWhatThePersonSaid(t *testing.T) {
	f := setup(t, nil)
	say := call{method: http.MethodPost, target: "/api/say", body: `{"name":"a"}`, headers: map[string]string{"Accept": "text/plain"}}
	if got := f.do(say).Body.String(); got != "said a" {
		t.Errorf("%q", got)
	}
	f.notes.left = []noting.Note{{ID: 1}}
	if got := f.do(say).Body.String(); got != "said a\nnew from the person on the canvas: 1. Read it with notes\n" {
		t.Errorf("%q", got)
	}
}

func TestServer_takesNoNoteLargerThanOneCanBe(t *testing.T) {
	f := setup(t, nil)
	large := `{"kind":"comment","frame":"cart","text":"` + strings.Repeat("a", 100_000) + `"}`
	w := f.do(call{method: http.MethodPost, target: "/view/notes", body: large, headers: map[string]string{"Origin": "http://127.0.0.1:4700"}})
	if w.Code != http.StatusBadRequest || len(f.notes.left) != 0 {
		t.Errorf("%d %.200s", w.Code, w.Body)
	}
}

func TestServer_countsNoUseByThoseItRefuses(t *testing.T) {
	f := setup(t, nil)
	before := f.server.Idle()
	time.Sleep(2 * time.Millisecond)
	if w := f.do(call{target: "/view/canvas", headers: map[string]string{"Sec-Fetch-Site": "cross-site"}}); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if after := f.server.Idle(); after <= before {
		t.Errorf("idle went from %s to %s", before, after)
	}
}

func TestServer_showsFontsOnlyToItsOwnPages(t *testing.T) {
	f := setup(t, nil)
	for path, want := range map[string]string{"key/files/s/a.woff2": "*", "guess/files/s/a.woff2": "", "files/s/a.woff2": ""} {
		if got := f.do(call{target: "/_fonts/" + path}).Header().Get("Access-Control-Allow-Origin"); got != want {
			t.Errorf("%s: %q", path, got)
		}
	}
}

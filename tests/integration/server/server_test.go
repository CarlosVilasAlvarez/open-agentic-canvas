//go:build integration

// Package server_test runs the real binary against real folders.
package server_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/cli"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
	"github.com/carlosvilasalvarez/open-agentic-canvas/tests/testkit"
)

const limit = 30 * time.Second

var binary string

func TestMain(m *testing.M) { testkit.Main(m, &binary) }

type record struct {
	PID   int    `json:"pid"`
	Port  int    `json:"port"`
	Token string `json:"token"`
}

func (p *project) authorised(more map[string]string) map[string]string {
	p.t.Helper()
	info, ok := p.record()
	if !ok || info.Token == "" {
		p.t.Fatal("no token was recorded")
	}
	headers := map[string]string{"Authorization": "Bearer " + info.Token}
	maps.Copy(headers, more)
	return headers
}

type project struct {
	t    *testing.T
	root string
	port string
}

func newProject(t *testing.T) *project {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := &project{t: t, root: root}
	t.Cleanup(p.end)
	p.ok("init")
	return p
}

func (p *project) end() {
	p.run("", "stop")
	if info, ok := p.record(); ok {
		// Only reached when stop failed: do not leave it running.
		_ = syscall.Kill(info.PID, syscall.SIGKILL)
		p.t.Errorf("a server was left: pid %d", info.PID)
	}
}

func (p *project) record() (record, bool) {
	var info record
	data, err := os.ReadFile(filepath.Join(p.root, "design/.oac/server.json"))
	return info, err == nil && json.Unmarshal(data, &info) == nil
}

func (p *project) command(ctx context.Context, args ...string) *exec.Cmd {
	command := exec.CommandContext(ctx, binary, args...)
	command.Dir = p.root
	command.Env = append(os.Environ(), "OAC_PROJECT=", "OAC_PORT="+p.port)
	command.WaitDelay = time.Second
	return command
}

func (p *project) run(stdin string, args ...string) (stdout, stderr string, exit int) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	command := p.command(ctx, args...)
	var out, errs bytes.Buffer
	command.Stdin, command.Stdout, command.Stderr = strings.NewReader(stdin), &out, &errs
	err := command.Run()
	var failed *exec.ExitError
	if err != nil && !errors.As(err, &failed) {
		p.t.Errorf("run %v: %v", args, err)
	}
	return out.String(), errs.String(), command.ProcessState.ExitCode()
}

func (p *project) ok(args ...string) string {
	p.t.Helper()
	out, errs, exit := p.run("", args...)
	if exit != 0 {
		p.t.Fatalf("oac %v: exit %d: %s", args, exit, errs)
	}
	return out
}

func (p *project) url() string {
	p.t.Helper()
	return strings.TrimSuffix(strings.TrimSpace(p.ok("open")), "/")
}

var client = &http.Client{Timeout: limit}

type answer struct {
	status int
	body   string
}

func do(t *testing.T, method, url, body string, headers map[string]string) answer {
	t.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range headers {
		if name == "Host" {
			request.Host = value
		} else {
			request.Header.Set(name, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(response.Body)
	if err = errors.Join(err, response.Body.Close()); err != nil {
		t.Fatal(err)
	}
	return answer{response.StatusCode, string(data)}
}

var asJSON = map[string]string{"Content-Type": "application/json"}

func TestSecurityAndReference(t *testing.T) {
	p := newProject(t)
	url := p.url()
	tests := []struct {
		name, method, path, body string
		headers                  map[string]string
		status                   int
		holds                    string
	}{
		{"bad host", "GET", "/api", "", map[string]string{"Host": "evil.test"}, 403, "http.host"},
		{"null origin", "GET", "/api", "", map[string]string{"Origin": "null"}, 403, "http.origin"},
		{"foreign origin", "GET", "/view/canvas", "", map[string]string{"Origin": "http://evil.test"}, 403, "http.origin"},
		{"wrong content type", "POST", "/api/show", "target=x", map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, 415, "http.content_type"},
		{"reference", "GET", "/api", "", nil, 200, `"name":"write"`},
		{"full reference", "GET", "/api?full=1", "", nil, 200, `"schema":{`},
		{"health", "GET", "/health", "", nil, 200, `"ok":true`},
		{"write", "POST", "/api/write", `{"target":"cart","content":"<main><h1>Cart</h1></main>","size":"phone"}`, asJSON, 200, `"changed"`},
		{"failure", "POST", "/api/edit", `{"target":"nope","changes":{"at":"a","text":"b"}}`, asJSON, 404, `"code"`},
		{"render", "GET", "/render/cart", "", nil, 200, "Cart"},
		{"canvas", "GET", "/view/canvas", "", nil, 200, `"board":"cart"`},
		{"flow", "GET", "/view/flow/cart", "", nil, 200, `"board":"cart"`},
		{"viewer", "GET", "/", "", nil, 200, "<!doctype html>"},
		{"outside the assets", "GET", "/assets/%2e%2e%2fcanvas.json", "", nil, 404, "file.missing"},
	}
	for _, test := range tests {
		got := do(t, test.method, url+test.path, test.body, p.authorised(test.headers))
		if got.status != test.status || !strings.Contains(got.body, test.holds) {
			t.Errorf("%s: %d %.400s", test.name, got.status, got.body)
		}
	}
}

func TestCommandLine_startsReusesAndStopsTheServer(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>Cart</h1></main>", "--size", "phone")
	first, ok := p.record()
	if !ok {
		t.Fatal("no server was recorded")
	}
	if out := p.ok("show", "cart"); !strings.Contains(out, "cart") {
		t.Errorf("show: %q", out)
	}
	if second, _ := p.record(); second != first {
		t.Errorf("the server was not reused: %+v %+v", first, second)
	}
	_, errs, exit := p.run("", "show", "nope")
	if exit != 1 || !strings.HasPrefix(errs, "board.missing: ") || !strings.Contains(errs, "\nfix: ") {
		t.Errorf("exit %d: %q", exit, errs)
	}
	if out := p.ok("stop"); !strings.Contains(out, "stopped") {
		t.Errorf("stop: %q", out)
	}
	if _, ok := p.record(); ok || alive(first.PID) {
		t.Error("the server is still there")
	}
	log, err := os.ReadFile(filepath.Join(p.root, "design/.oac/server.log"))
	if err != nil || strings.Contains(string(log), "internal") || strings.Contains(string(log), "ERROR") {
		t.Errorf("log: %v %s", err, log)
	}
}

// A zombie, not yet collected, does not count.
func alive(pid int) bool {
	status, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	return err == nil && !strings.Contains(string(status), ") Z ")
}

// A server that removes its record and takes a moment more to leave.
func TestCommandLine_stopWaitsForTheProcessToLeave(t *testing.T) {
	p := newProject(t)
	path := filepath.Join(p.root, "design/.oac/server.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	slow := exec.CommandContext(ctx, "sh", "-c", `trap 'rm "$0"; sleep 0.3; exit' TERM; echo ready; while :; do sleep 0.01; done`, path)
	said, err := slow.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := slow.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(said, make([]byte, len("ready"))); err != nil {
		t.Fatal(err)
	}
	pid := slow.Process.Pid
	health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := os.Stat(path); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprintf(w, `{"pid":%d,"project":%q}`, pid, config.ID(p.root))
	}))
	defer health.Close()
	port := health.Listener.Addr().(*net.TCPAddr).Port
	if err := cli.WriteInfo(p.root, cli.ServerInfo{PID: pid, Port: port}); err != nil {
		t.Fatal(err)
	}
	p.ok("stop")
	if alive(pid) {
		t.Error("the server is still there")
	}
	_ = slow.Wait()
}

func TestCommandLine_startsOneServerForClientsThatRace(t *testing.T) {
	p := newProject(t)
	done := make(chan string, 4)
	for range cap(done) {
		go func() {
			out, errs, exit := p.run("", "open")
			done <- fmt.Sprint(exit, out, errs)
		}()
	}
	first := <-done
	for range cap(done) - 1 {
		if next := <-done; next != first {
			t.Errorf("%q and %q", first, next)
		}
	}
}

func (p *project) foreground(ctx context.Context, args ...string) (ended <-chan error, address string) {
	p.t.Helper()
	command := p.command(ctx, append([]string{"serve"}, args...)...)
	out, err := command.StdoutPipe()
	if err != nil {
		p.t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		p.t.Fatal(err)
	}
	line, err := bufio.NewReader(out).ReadString('\n')
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	if err != nil {
		p.t.Fatalf("serve said nothing: %v %v", err, <-done)
	}
	return done, strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(line, "serving ")), "/")
}

func TestServe_leavesAfterTheIdleTimeButNotWhileWatched(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	ended, url := p.foreground(ctx, "--idle", "500ms")
	watching, leave := context.WithCancel(ctx)
	defer leave()
	events := subscribe(t, watching, url)
	select {
	case err := <-ended:
		t.Fatalf("left while watched: %v", err)
	case <-time.After(1500 * time.Millisecond):
	}
	leave()
	for range events {
	}
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("ended badly: %v", err)
		}
	case <-time.After(10 * time.Second):
		cancel()
		t.Errorf("still running: %v", <-ended)
	}
	if _, ok := p.record(); ok {
		t.Error("the record was not removed")
	}
}

// subscribe returns the lines of the event stream once it is connected.
func subscribe(t *testing.T, ctx context.Context, url string) <-chan string {
	t.Helper()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url+"/view/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 100)
	go func() {
		defer close(lines)
		defer func() { _ = response.Body.Close() }()
		scanner := bufio.NewScanner(response.Body)
		for scanner.Scan() {
			lines <- scanner.Text()
		}
	}()
	select {
	case <-lines:
	case <-ctx.Done():
		t.Fatal("no event stream")
	}
	return lines
}

func await(t *testing.T, lines <-chan string, wanted string) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatalf("the stream ended before %q", wanted)
			}
			if strings.Contains(line, wanted) {
				return
			}
		case <-deadline:
			t.Fatalf("no %q", wanted)
		}
	}
}

func TestEvents_followFilesChangedOnDisk(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>Cart</h1></main>", "--size", "phone")
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	events := subscribe(t, ctx, p.url())
	board := filepath.Join(p.root, "design/boards/cart.html")
	if err := os.WriteFile(board, []byte("<main><h1>Basket</h1></main>"), 0o644); err != nil {
		t.Fatal(err)
	}
	await(t, events, "event: frames")
	await(t, events, `"id":"cart"`)
	p.ok("show", "cart")
	await(t, events, "event: show")
}

func TestMCP_speaksOverPipes(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	command := p.command(ctx, "mcp")
	in, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	replies := bufio.NewReader(out)
	ask := func(message, holds string) {
		t.Helper()
		if _, err := io.WriteString(in, message+"\n"); err != nil {
			t.Fatal(err)
		}
		reply, err := replies.ReadString('\n')
		if err != nil || !strings.Contains(reply, holds) {
			t.Errorf("%s: %v %.300s", message, err, reply)
		}
	}
	ask(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`, `"protocolVersion":"2025-06-18"`)
	ask(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, `"name":"write"`)
	ask(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"write","arguments":{"target":"cart","content":"<main>x</main>"}}}`, "boards/cart.html")
	ask(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"show","arguments":{"target":"nope"}}}`, `"isError":true`)
	if err := in.Close(); err != nil {
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Errorf("mcp ended with %v", err)
	}
}

func TestCommandLine_answersWithTheFileJustSaved(t *testing.T) {
	p := newProject(t)
	board := filepath.Join(p.root, "design", "boards", "note.html")
	p.ok("status")
	for i := range 20 {
		text := fmt.Sprintf("version %d", i)
		if err := os.MkdirAll(filepath.Dir(board), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(board, []byte("<p>"+text+"</p>"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out := p.ok("outline", "note"); !strings.Contains(out, text) {
			t.Fatalf("outline = %q, want %q", out, text)
		}
	}
}

func TestOperations_needTheTokenOfTheRecord(t *testing.T) {
	p := newProject(t)
	url := p.url()
	for _, headers := range []map[string]string{asJSON, {"Content-Type": "application/json", "Authorization": "Bearer guess"}} {
		if got := do(t, "POST", url+"/api/status", "{}", headers); got.status != 401 || !strings.Contains(got.body, "http.token") {
			t.Errorf("%v: %d %s", headers, got.status, got.body)
		}
	}
	info, err := os.Stat(filepath.Join(p.root, "design/.oac/server.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the record: %v %v", info, err)
	}
	p.ok("status")
}

func TestCommandLine_keepsEveryChangeOfThoseMadeAtOnce(t *testing.T) {
	p := newProject(t)
	p.ok("write", "styles.css", ".base{}")
	var running sync.WaitGroup
	for i := range 8 {
		running.Go(func() {
			change := fmt.Sprintf(`{"find":".base{}","replace":".base{}.r%d{}"}`, i)
			if _, errs, exit := p.run("", "edit", "styles.css", "--changes", change); exit != 0 {
				t.Errorf("edit %d: %s", i, errs)
			}
		})
	}
	running.Wait()
	data, err := os.ReadFile(filepath.Join(p.root, "design/styles.css"))
	if err != nil || strings.Count(string(data), ".r") != 8 {
		t.Errorf("%v: %s", err, data)
	}
}

func TestServer_writesNothingThroughALinkOfTheProject(t *testing.T) {
	p := newProject(t)
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, filepath.Join(p.root, "design/.oac/server.log")); err != nil {
		t.Fatal(err)
	}
	if _, errs, exit := p.run("", "open"); exit == 0 || errs == "" {
		t.Errorf("exit %d: %q", exit, errs)
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "precious" {
		t.Errorf("victim: %q %v", data, err)
	}
}

func outcome(t *testing.T, ended <-chan error) error {
	t.Helper()
	select {
	case err := <-ended:
		return err
	case <-time.After(15 * time.Second):
		t.Fatal("still running")
		return nil
	}
}

func TestServe_refusesASecondServerEvenWithoutTheRecord(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	ended, _ := p.foreground(ctx)
	info, ok := p.record()
	if !ok {
		t.Fatal("no record")
	}
	path := filepath.Join(p.root, "design/.oac/server.json")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, errs, exit := p.run("", "serve"); exit != 1 || !strings.HasPrefix(errs, "server.running: ") {
		t.Errorf("exit %d: %q", exit, errs)
	}
	if err := syscall.Kill(info.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := outcome(t, ended); err != nil {
		t.Errorf("ended badly: %v", err)
	}
}

func TestServe_leavesWhenTheDesignFolderIsDeleted(t *testing.T) {
	p := newProject(t)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	ended, _ := p.foreground(ctx)
	// Until it answers, the server may be writing the first revision into the folder.
	p.ok("status")
	if err := os.RemoveAll(filepath.Join(p.root, "design")); err != nil {
		t.Fatal(err)
	}
	if err := outcome(t, ended); err == nil {
		t.Error("it left as if nothing had happened")
	}
	if _, err := os.Stat(filepath.Join(p.root, "design")); err == nil {
		t.Error("the folder was brought back")
	}
}

func TestServer_staysUpWhenAFileOrTheHistoryCannotBeUsed(t *testing.T) {
	p := newProject(t)
	p.ok("write", "cart", "<main><h1>Cart</h1></main>")
	board := filepath.Join(p.root, "design/boards/cart.html")
	if err := os.Chmod(board, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.root, "design/styles.css"), []byte("p{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := p.ok("status"); !strings.Contains(out, "cannot be read") {
		t.Errorf("status: %s", out)
	}
	if err := os.Chmod(board, 0o644); err != nil {
		t.Fatal(err)
	}
	objects := filepath.Join(p.root, "design/.oac/history")
	lock := func(mode os.FileMode) {
		err := filepath.WalkDir(objects, func(path string, entry os.DirEntry, err error) error {
			if err != nil || !entry.IsDir() {
				return err
			}
			return os.Chmod(path, mode)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	lock(0o500)
	t.Cleanup(func() { lock(0o755) })
	_, errs, exit := p.run("", "write", "styles.css", "q{}")
	if exit != 1 || !strings.HasPrefix(errs, "history.unwritable: ") {
		t.Errorf("exit %d: %q", exit, errs)
	}
	if data, err := os.ReadFile(filepath.Join(p.root, "design/styles.css")); err != nil || string(data) != "p{}" {
		t.Errorf("not put back: %q %v", data, err)
	}
	p.ok("status")
}

func TestInit_saysWhenThereIsNoBrowser(t *testing.T) {
	p := newProject(t)
	t.Setenv("OAC_CHROMIUM", filepath.Join(p.root, "nothing"))
	out, errs, exit := p.run("", "--project", filepath.Join(p.root, "another"), "init")
	if exit != 0 || !strings.Contains(out, "created") || !strings.Contains(errs, "warning: OAC_CHROMIUM is") {
		t.Error(out, errs)
	}
}

func TestDoctor_saysWhatIsWrongAndHowToFixIt(t *testing.T) {
	p := newProject(t)
	if out := p.ok("doctor"); !strings.Contains(out, "ok: browser, ") || !strings.Contains(out, "ok: canvas, at http://127.0.0.1:") {
		t.Error(out)
	}
	p.ok("stop")
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = taken.Close() })
	_, port, _ := net.SplitHostPort(taken.Addr().String())
	p.port = port
	t.Setenv("OAC_CHROMIUM", "/bin/false")
	out, errs, exit := p.run("", "doctor")
	for _, want := range []string{
		"problem: browser, false was found but could not start", "problem: canvas, the server did not start: another program is using port " + port,
		"\n  fix: Choose another", "2 of 2 checks failed",
	} {
		if exit != 1 || !strings.Contains(out+errs, want) {
			t.Errorf("misses %q: %d %s%s", want, exit, out, errs)
		}
	}
	p.port = ""
	t.Setenv("OAC_CHROMIUM", "/nowhere")
	if out := p.ok("status"); !strings.Contains(out, "problems 1\n  OAC_CHROMIUM is \"/nowhere\"") {
		t.Error(out)
	}
}

func TestServer_givesNothingThroughALinkOfTheProject(t *testing.T) {
	p := newProject(t)
	secret := filepath.Join(p.root, ".env")
	if err := os.WriteFile(secret, []byte("KEY=precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	const font = "https://fonts.googleapis.com/css2?family=Leak"
	sum := sha256.Sum256([]byte(font))
	kept := hex.EncodeToString(sum[:16])
	for name, to := range map[string]string{
		"assets/own": "../.oac", "assets/env.svg": "../../.env", ".oac/fonts/" + kept: "../../../.env", ".oac/notes.json.new": "../../.env",
	} {
		path := filepath.Join(p.root, "design", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(to, path); err != nil {
			t.Fatal(err)
		}
	}
	p.ok("write", "cart", `<style>@import url("`+font+`");</style><main>Cart</main>`)
	url := p.url()
	_, sheet, _ := strings.Cut(do(t, "GET", url+"/render/cart", "", nil).body, `@import url("`)
	sheet, _, _ = strings.Cut(sheet, `"`)
	if !strings.HasPrefix(sheet, "/_fonts/") {
		t.Fatalf("the board asks for %q", sheet)
	}
	for _, path := range []string{"/assets/own/server.json", "/render/assets/own/server.json", "/assets/env.svg", sheet} {
		if got := do(t, "GET", url+path, "", nil); strings.Contains(got.body, "token") || strings.Contains(got.body, "precious") {
			t.Errorf("%s: %d %s", path, got.status, got.body)
		}
	}
	left := do(t, "POST", url+"/view/notes", `{"kind":"comment","frame":"cart","text":"x"}`, map[string]string{"Origin": url, "Content-Type": "application/json"})
	if data, err := os.ReadFile(secret); err != nil || string(data) != "KEY=precious" || left.status != 201 {
		t.Errorf("the note answered %d; the secret is now %q %v", left.status, data, err)
	}
}

func TestImport_bringsThePicturesOfAPageOfThisComputer(t *testing.T) {
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a.svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = io.WriteString(w, `<svg xmlns="http://www.w3.org/2000/svg" width="9" height="9"/>`)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<main><h1>Local</h1><img src="/a.svg" alt="a"></main>`)
	}))
	t.Cleanup(site.Close)
	for _, address := range []string{site.URL, strings.Replace(site.URL, "127.0.0.1", "localhost", 1)} {
		p := newProject(t)
		if out := p.ok("import", address, "--as", "local"); !strings.Contains(out, "1 asset") {
			t.Errorf("%s: %s", address, out)
		}
	}
}

func TestCheck_acceptsALinkedStyleSheet(t *testing.T) {
	p := newProject(t)
	p.write("assets/linked.css", "h1{letter-spacing:0}")
	p.ok("write", "cart", `<link rel="stylesheet" href="assets/linked.css"><main><h1>Cart</h1></main>`, "--size", "phone")
	if out := p.ok("check"); !strings.Contains(out, "no problems") {
		t.Error(out)
	}
}

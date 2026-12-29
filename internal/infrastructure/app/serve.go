package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/adopting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/prototyping"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/reading"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/chromium"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/cli"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
	httpapi "github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/http"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/webassets"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/webfonts"
)

const (
	codeRunning = "server.running"
	codePort    = "server.port"
)

const (
	browserIdle   = 5 * time.Minute
	shutdownLimit = 5 * time.Second
	headerLimit   = 10 * time.Second
	rootCheck     = 250 * time.Millisecond
	// The idle time is checked this many times over, within these bounds.
	idleChecks = 10
	fastest    = 20 * time.Millisecond
	slowest    = 5 * time.Second
)

type serveSpec struct {
	root    string
	options cli.ServeOptions
	version string
	out     io.Writer
	log     io.Writer
}

type clock struct{}

func (clock) Now() time.Time { return time.Now() }

type playable struct{ service *prototyping.Service }

func (p playable) Playable(id string) (any, error) { return p.service.Playable(id) }

// running is a server that is listening.
type running struct {
	server  *http.Server
	handler *httpapi.Server
	design  *workspace.Workspace
	browser *chromium.Browser
	// renderer measures growing frames in the background.
	renderer *rendering.Service
	roots    roots
	folder   *disk.Folder
	log      *slog.Logger
	// token is what the operations of this run ask for.
	token string
	// failed ends the server with a cause; followed closes when the watcher has stopped.
	failed   context.CancelCauseFunc
	followed chan struct{}
	measured chan struct{}
}

// serve runs the server of a project until a signal, the context or the idle time ends it.
func serve(ctx context.Context, spec serveSpec) (err error) {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	release, err := claim(ctx, spec.root)
	if err != nil {
		return err
	}
	defer release()
	listener, err := listen(spec.options.Config.Port, spec.root)
	if err != nil {
		return err
	}
	port := portOf(listener)
	r, err := assemble(ctx, spec, port)
	if err != nil {
		return errors.Join(err, listener.Close())
	}
	info := cli.ServerInfo{PID: os.Getpid(), Port: port, Version: spec.version, Token: r.token}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	r.failed = cancel
	r.start(ctx, listener)
	err = errors.Join(r.stay(ctx, spec, info), failure(ctx))
	cancel(nil)
	// The browser goes first: it holds connections to this server that would delay the shutdown.
	err = errors.Join(err, r.browser.Close(), r.shutdown(), cli.RemoveInfo(spec.root, info.PID))
	<-r.followed
	<-r.measured
	return errors.Join(err, r.roots.Close())
}

// roots are the folders that the server reads and writes, each closed to links that lead out of it.
type roots struct {
	project *os.Root
	// private is design/.oac.
	private *os.Root
}

func openRoots(project string) (roots, error) {
	root, err := os.OpenRoot(project)
	if err != nil {
		return roots{}, fmt.Errorf("open the project: %w", err)
	}
	private, err := disk.Private(filepath.Join(project, config.DesignDir))
	if err != nil {
		return roots{}, errors.Join(err, root.Close())
	}
	return roots{root, private}, nil
}

func (r roots) Close() error { return errors.Join(r.project.Close(), r.private.Close()) }

// claim keeps a project from having two servers writing it: the lock holds without the record,
// and the record says where the other one is.
func claim(ctx context.Context, root string) (release func(), err error) {
	info, ok := cli.Running(ctx, root)
	if !ok {
		return cli.Claim(ctx, root)
	}
	return nil, fault.Newf(fault.Conflict, codeRunning, "a server for this project is already at %s", info.URL()).
		WithFix("Use it, or end it with `oac stop`")
}

// failure is what went wrong in the background, nil when the server was simply told to end.
func failure(ctx context.Context) error {
	if cause := context.Cause(ctx); !errors.Is(cause, context.Canceled) {
		return cause
	}
	return nil
}

// start serves and watches the design in the background.
func (r *running) start(ctx context.Context, listener net.Listener) {
	r.followed, r.measured = make(chan struct{}), make(chan struct{})
	go func() {
		defer close(r.measured)
		r.renderer.Follow(ctx)
	}()
	go func() {
		defer close(r.followed)
		// Without the watcher, each operation still looks for what changed.
		if err := r.design.Follow(ctx); err != nil {
			r.log.Warn("no longer watching the design folder", "error", err)
		}
	}()
	go r.standGuard(ctx)
	go func() {
		if err := r.server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
			r.failed(fmt.Errorf("serve: %w", err))
		}
	}()
}

// standGuard ends the server when its design folder is taken away: it would serve what is no
// longer there.
func (r *running) standGuard(ctx context.Context) {
	ticker := time.NewTicker(rootCheck)
	defer ticker.Stop()
	for !r.folder.Gone() {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
	r.failed(fault.New(fault.NotFound, "server.design", "the design folder was deleted or moved", "Run oac again"))
}

// stay announces the server and waits until it should end.
func (r *running) stay(ctx context.Context, spec serveSpec, info cli.ServerInfo) error {
	if err := cli.WriteInfo(spec.root, info); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(spec.out, "serving %s/\n", info.URL()); err != nil {
		return fmt.Errorf("write the output: %w", err)
	}
	r.wait(ctx, spec.options.Idle)
	return nil
}

// listen takes the port that was asked for, or else the project's own, or the next free one.
func listen(asked int, root string) (net.Listener, error) {
	at := func(port int) (net.Listener, error) {
		return net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	}
	if asked != 0 {
		listener, err := at(asked)
		if errors.Is(err, fs.ErrPermission) {
			return nil, fault.Newf(fault.Unavailable, codePort, "this user may not use port %d", asked).
				WithFix("Choose one from 1024 up, or leave --port and OAC_PORT unset")
		}
		if err != nil {
			return nil, fault.Newf(fault.Conflict, codePort, "another program is using port %d", asked).
				WithFix("Choose another, or leave --port and OAC_PORT unset")
		}
		return listener, nil
	}
	first := config.PreferredPort(root) - config.FirstPort
	for i := range config.Ports {
		if listener, err := at(config.FirstPort + (first+i)%config.Ports); err == nil {
			return listener, nil
		}
	}
	return nil, fault.Newf(fault.Unavailable, codePort, "no port from %d to %d is free", config.FirstPort, config.FirstPort+config.Ports-1).
		WithFix("Give one with --port")
}

// portOf is the port of a TCP listener, which is the only kind made here.
func portOf(listener net.Listener) int {
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	n, _ := strconv.Atoi(port)
	return n
}

// browserScripts reads the browser code that the binary carries, by file name.
func browserScripts(names ...string) (map[string]string, error) {
	texts := map[string]string{}
	for _, name := range names {
		data, err := fs.ReadFile(webassets.Files(), name)
		if err != nil {
			return nil, fmt.Errorf("this build has no browser scripts, run `make web`: %w", err)
		}
		texts[name] = string(data)
	}
	return texts, nil
}

func assemble(ctx context.Context, spec serveSpec, port int) (*running, error) {
	folder, err := disk.Open(filepath.Join(spec.root, config.DesignDir))
	if err != nil {
		return nil, err
	}
	log := slog.New(slog.NewTextHandler(spec.log, nil))
	report := func(err error) { log.Warn("went on after a problem with the files", "error", err) }
	folder.Report = report
	design, err := workspace.Open(ctx, workspace.Deps{Disk: folder, Journal: folder.Journal(), Clock: clock{}, Report: report})
	if err != nil {
		return nil, err
	}
	scripts, err := browserScripts("inspect.js", "capture.js", "board.js", "player.html", "player.css", "player.js", "player.svg")
	if err != nil {
		return nil, err
	}
	opened, err := openRoots(spec.root)
	if err != nil {
		return nil, err
	}
	browser := chromium.New(chromium.Options{Binary: spec.options.Config.Chromium, IdleTimeout: browserIdle})
	address := "http://127.0.0.1:" + strconv.Itoa(port)
	base := func() string { return address }
	files, own := projectFiles{opened.project}, ownFiles{opened.private}
	if err := own.tidy(); err != nil {
		report(err)
	}
	renderer := rendering.New(rendering.Deps{
		Workspace: design, Browser: browser, BaseURL: base, Scripts: scripts["inspect.js"],
		Shots: own, Files: files, Thumbnails: own,
		Report: func(err error) { log.Warn("in the background", "error", err) },
	})
	hub := httpapi.NewHub()
	notes, err := noting.Open(ctx, noting.Deps{Store: own, Design: design, Boxes: renderer, Clock: clock{}, Changed: hub.Noted})
	if err != nil {
		return nil, errors.Join(err, opened.Close())
	}
	f := features{
		noting: notes,
		reading: reading.New(reading.Deps{
			Workspace: design, Boxes: renderer, ViewerURL: func() string { return address + "/" },
			Browser: func() error {
				_, err := chromium.Find(spec.options.Config.Chromium)
				return err
			},
			OpenNotes: func() int { open, _ := notes.Pending(); return open },
		}),
		adopting:  adopting.New(adopting.Deps{Workspace: design, Project: files}),
		editing:   editing.New(editing.Deps{Workspace: design, Project: files}),
		rendering: renderer,
		playing: prototyping.New(prototyping.Deps{
			Workspace: design, Browser: browser, BaseURL: base,
			PlayerURL: func(id string) string { return address + "/play/" + id },
		}),
	}
	f.delivery = delivering.New(delivering.Deps{
		Workspace: design, Browser: browser, BaseURL: base, Project: files, Shots: own,
		Measure: measurer{renderer}, Fetcher: downloader{},
		CaptureScript: scripts["capture.js"], RuntimeScript: scripts["board.js"],
		Prototypes: f.playing, Player: delivering.PlayerFiles{
			Page: scripts["player.html"], Style: scripts["player.css"],
			Script: scripts["player.js"], Icon: scripts["player.svg"],
		},
	})
	token := rand.Text()
	handler := httpapi.New(httpapi.Deps{
		Operations: registry(f, design, hub).Guard(design.Change), Token: token, Design: design, Playable: playable{f.playing},
		Thumbnails: renderer, Past: renderer, Notes: notes,
		Fonts: webfonts.New(downloader{}, own), Bundles: webassets.Files(), Hub: hub, Port: port, Version: spec.version,
		Project: config.ID(spec.root), PID: os.Getpid(), Log: log,
	})
	server := &http.Server{Handler: handler, ReadHeaderTimeout: headerLimit}
	server.RegisterOnShutdown(handler.Close)
	// An agent waiting for the person would hold the shutdown until it gives up.
	server.RegisterOnShutdown(notes.Close)
	return &running{
		server: server, handler: handler, design: design, browser: browser, renderer: renderer, roots: opened,
		folder: folder, log: log, token: token,
	}, nil
}

// wait returns when the context ends, or after the idle time without requests or viewers.
func (r *running) wait(ctx context.Context, idle time.Duration) {
	if idle <= 0 {
		<-ctx.Done()
		return
	}
	ticker := time.NewTicker(min(max(idle/idleChecks, fastest), slowest))
	defer ticker.Stop()
	for r.handler.Idle() < idle {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// shutdown lets the requests in flight finish, for a while.
func (r *running) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownLimit)
	defer cancel()
	if err := r.server.Shutdown(ctx); err != nil {
		return errors.Join(fmt.Errorf("shut down: %w", err), r.server.Close())
	}
	return nil
}

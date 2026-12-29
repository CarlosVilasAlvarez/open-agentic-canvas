// Package chromium drives a local Chromium over its debugging pipe and implements ports.Browser.
package chromium

import (
	"context"
	"sync"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	defaultPages = 4
	// defaultPageLimit is far above what any page that works takes.
	defaultPageLimit = 20 * time.Second
)

var (
	_ ports.Browser = (*Browser)(nil)
	_ ports.Page    = (*page)(nil)
)

// Options configures a Browser.
type Options struct {
	// Binary is the Chromium executable; empty looks up the usual names on PATH.
	Binary string
	// UserDataDir is the profile folder; empty uses a temporary one, removed with the process.
	UserDataDir string
	// Pages is the number of warm tabs, 4 by default.
	Pages int
	// IdleTimeout stops Chromium after that long without an open page; 0 keeps it.
	IdleTimeout time.Duration
	// PageLimit is how long a page may take to answer, 20 seconds by default.
	PageLimit time.Duration
}

// Browser runs one Chromium, started on first use and again after it dies.
type Browser struct {
	options Options
	// turn is held while the process is being started or stopped.
	turn      chan struct{}
	recycling sync.WaitGroup

	mu     sync.Mutex
	engine *engine
	open   int
	idle   *time.Timer
	closed bool
}

// New builds a browser. Nothing starts until it is used.
func New(options Options) *Browser {
	if options.Pages <= 0 {
		options.Pages = defaultPages
	}
	if options.PageLimit <= 0 {
		options.PageLimit = defaultPageLimit
	}
	return &Browser{options: options, turn: make(chan struct{}, 1)}
}

// Warm starts the process and its tabs ahead of the first use.
func (b *Browser) Warm(ctx context.Context) error {
	b.borrow()
	defer b.settle()
	_, err := b.running(ctx)
	return err
}

// Open implements ports.Browser. It waits for a free tab when all are busy.
func (b *Browser) Open(ctx context.Context, spec ports.PageSpec) (ports.Page, error) {
	b.borrow()
	p, err := b.newPage(ctx)
	if err != nil {
		b.settle()
		return nil, err
	}
	if err := p.load(ctx, spec); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

func (b *Browser) newPage(ctx context.Context) (*page, error) {
	e, err := b.running(ctx)
	if err != nil {
		return nil, err
	}
	t, err := e.take(ctx)
	if err != nil {
		return nil, err
	}
	return &page{browser: b, engine: e, tab: t}, nil
}

// Close kills Chromium and waits for everything it started here.
func (b *Browser) Close() error {
	b.mu.Lock()
	b.closed = true
	b.stopTimer()
	b.mu.Unlock()
	b.turn <- struct{}{}
	defer func() { <-b.turn }()
	if e := b.detach(); e != nil {
		e.stop()
	}
	b.recycling.Wait()
	return nil
}

// running returns the live engine, starting one when there is none.
func (b *Browser) running(ctx context.Context) (*engine, error) {
	select {
	case b.turn <- struct{}{}:
		defer func() { <-b.turn }()
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
	b.mu.Lock()
	current, closed := b.engine, b.closed
	b.mu.Unlock()
	switch {
	case closed:
		return nil, fault.New(fault.Unavailable, "browser.closed", "the browser has been shut down", "start the server again")
	case current != nil && current.conn.alive():
		return current, nil
	case current != nil:
		b.detach().stop()
	}
	binary, err := lookupBinary(b.options.Binary)
	if err != nil {
		return nil, err
	}
	started, err := launch(ctx, binary, b.options.UserDataDir, b.options.Pages)
	if err != nil {
		return nil, err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.engine = started
	return started, nil
}

// detach forgets the engine and hands it over to be stopped.
func (b *Browser) detach() *engine {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.engine
	b.engine = nil
	return e
}

// borrow counts a use, which keeps the browser from being stopped as idle.
func (b *Browser) borrow() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open++
	b.stopTimer()
}

// settle ends a use.
func (b *Browser) settle() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open--
	if b.open == 0 && !b.closed && b.options.IdleTimeout > 0 {
		b.idle = time.AfterFunc(b.options.IdleTimeout, b.stopIdle)
	}
}

// stopTimer is called with the lock held.
func (b *Browser) stopTimer() {
	if b.idle != nil {
		b.idle.Stop()
		b.idle = nil
	}
}

func (b *Browser) stopIdle() {
	b.turn <- struct{}{}
	defer func() { <-b.turn }()
	b.mu.Lock()
	var e *engine
	if b.open == 0 {
		e, b.engine = b.engine, nil
	}
	b.mu.Unlock()
	if e != nil {
		e.stop()
	}
}

// release recycles the tab of a closed page without making its owner wait.
func (b *Browser) release(e *engine, t *tab) {
	b.mu.Lock()
	if !b.closed {
		b.recycling.Go(func() { e.recycle(t) })
	}
	b.mu.Unlock()
	b.settle()
}

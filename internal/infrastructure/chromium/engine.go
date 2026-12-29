package chromium

import (
	"context"
	"errors"
	"sync"
	"time"
)

const startTimeout = 20 * time.Second

// engine is one Chromium process with its pool of warm tabs.
type engine struct {
	process *process
	conn    *conn
	tabs    chan *tab
}

// launch starts Chromium and opens its tabs.
func launch(ctx context.Context, binary, userDataDir string, pages int) (*engine, error) {
	p, err := startProcess(binary, userDataDir)
	if err != nil {
		return nil, err
	}
	e := &engine{process: p, conn: newConn(p.replies, p.commands), tabs: make(chan *tab, pages)}
	bounded, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	err = e.conn.call(bounded, "", "Browser.getVersion", nil, nil)
	if err == nil {
		err = e.fill(bounded, pages)
	}
	if err != nil {
		failure := p.failure(ctx, err)
		<-e.conn.done
		return nil, failure
	}
	return e, nil
}

// Try starts a browser as oac uses it, and says which one it is.
func Try(ctx context.Context, binary string) (string, error) {
	path, err := Find(binary)
	if err != nil {
		return "", err
	}
	e, err := launch(ctx, path, "", 1)
	if err != nil {
		return "", err
	}
	defer e.stop()
	var version struct{ Product string }
	if err := e.conn.call(ctx, "", "Browser.getVersion", nil, &version); err != nil {
		return "", err
	}
	return version.Product + " at " + path, nil
}

// fill opens the tabs side by side.
func (e *engine) fill(ctx context.Context, pages int) error {
	failures := make([]error, pages)
	var opening sync.WaitGroup
	for i := range pages {
		opening.Go(func() {
			t, err := newTab(ctx, e.conn)
			if err != nil {
				failures[i] = err
				return
			}
			e.tabs <- t
		})
	}
	opening.Wait()
	return errors.Join(failures...)
}

// take waits for a free tab.
func (e *engine) take(ctx context.Context) (*tab, error) {
	select {
	case t := <-e.tabs:
		return t, nil
	case <-e.conn.done:
		return nil, lostBrowser()
	case <-ctx.Done():
		return nil, context.Cause(ctx)
	}
}

// recycle puts a used tab back, or a new one in its place. A browser that can give neither is
// stopped, and the next Open starts another.
func (e *engine) recycle(t *tab) {
	ctx, cancel := context.WithTimeout(context.Background(), housekeeping)
	defer cancel()
	if t.reset(ctx) == nil {
		e.tabs <- t
		return
	}
	fresh, err := e.replace(t)
	if err != nil {
		e.process.stop()
		return
	}
	e.tabs <- fresh
}

func (e *engine) replace(broken *tab) (*tab, error) {
	ctx, cancel := context.WithTimeout(context.Background(), housekeeping)
	defer cancel()
	// A target that is already gone cannot be closed, which is fine as long as a new one opens.
	_ = broken.discard(ctx)
	return newTab(ctx, e.conn)
}

func (e *engine) stop() {
	e.process.stop()
	<-e.conn.done
}

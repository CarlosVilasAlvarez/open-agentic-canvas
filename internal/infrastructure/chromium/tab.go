package chromium

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const housekeeping = 3 * time.Second

// loads remembers which navigations have fired their load event.
type loads struct {
	mu     sync.Mutex
	done   map[string]bool
	signal chan struct{}
}

func (l *loads) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.done = map[string]bool{}
}

func (l *loads) finish(loaderID string) {
	l.mu.Lock()
	l.done[loaderID] = true
	l.mu.Unlock()
	select {
	case l.signal <- struct{}{}:
	default:
	}
}

func (l *loads) finished(loaderID string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.done[loaderID]
}

// tab is one warm target and the session attached to it.
type tab struct {
	conn              *conn
	targetID, session string
	loads             loads
	problems          problems
	// gone is cancelled, with the reason as its cause, when the renderer crashes.
	gone  context.Context
	crash context.CancelCauseFunc
}

// newTab creates a target in its own window, so it keeps rendering, and prepares it.
func newTab(ctx context.Context, c *conn) (*tab, error) {
	t := &tab{conn: c, loads: loads{signal: make(chan struct{}, 1)}}
	t.gone, t.crash = context.WithCancelCause(context.Background())
	t.loads.reset()
	t.problems.reset()
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := c.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "newWindow": true}, &created); err != nil {
		return nil, err
	}
	t.targetID = created.TargetID
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": t.targetID, "flatten": true}, &attached); err != nil {
		return nil, err
	}
	t.session = attached.SessionID
	c.listen(t.session, t.handle)
	return t, t.prepare(ctx)
}

func (t *tab) prepare(ctx context.Context) error {
	enabled := map[string]any{"enabled": true}
	for _, command := range []struct {
		method string
		params any
	}{
		{"Page.enable", nil},
		{"Runtime.enable", nil},
		{"Network.enable", nil},
		{"Inspector.enable", nil},
		{"Page.setLifecycleEventsEnabled", enabled},
		{"Emulation.setFocusEmulationEnabled", enabled},
		// A design file may change between two looks at it.
		{"Network.setCacheDisabled", map[string]any{"cacheDisabled": true}},
	} {
		if err := t.call(ctx, command.method, command.params, nil); err != nil {
			return err
		}
	}
	return nil
}

// call is conn.call on this tab's session, abandoned if the renderer crashes.
func (t *tab) call(ctx context.Context, method string, params, result any) error {
	ctx, cancel := t.bound(ctx)
	defer cancel()
	return t.conn.call(ctx, t.session, method, params, result)
}

// bound ties ctx to the life of the renderer.
func (t *tab) bound(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(t.gone, func() { cancel(context.Cause(t.gone)) })
	return ctx, func() {
		stop()
		cancel(nil)
	}
}

// handle runs on the reading goroutine.
func (t *tab) handle(method string, params json.RawMessage) {
	switch method {
	case "Page.lifecycleEvent":
		var event struct {
			LoaderID string `json:"loaderId"`
			Name     string `json:"name"`
		}
		if json.Unmarshal(params, &event) == nil && event.Name == "load" {
			t.loads.finish(event.LoaderID)
		}
	case "Page.javascriptDialogOpening":
		// An open dialog freezes the page. Not from this goroutine: it has to keep reading.
		go t.dismissDialog()
	case "Inspector.targetCrashed":
		t.crash(fault.New(fault.Unavailable, "browser.crashed", "the page crashed its renderer", "send the request again"))
	default:
		t.problems.observe(method, params)
	}
}

func (t *tab) dismissDialog() {
	ctx, cancel := context.WithTimeout(context.Background(), housekeeping)
	defer cancel()
	// If it fails the page stays frozen and the caller's own deadline reports it.
	_ = t.call(ctx, "Page.handleJavaScriptDialog", map[string]any{"accept": false}, nil)
}

// reset empties the tab so it can be used again.
func (t *tab) reset(ctx context.Context) error {
	if err := context.Cause(t.gone); err != nil {
		return err
	}
	return t.call(ctx, "Page.navigate", map[string]any{"url": "about:blank"}, nil)
}

// discard closes the target of a tab that can no longer be trusted.
func (t *tab) discard(ctx context.Context) error {
	t.conn.listen(t.session, nil)
	t.crash(nil)
	return t.conn.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": t.targetID}, nil)
}

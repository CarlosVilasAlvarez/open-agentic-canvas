package chromium

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const housekeeping = 3 * time.Second

type loads struct {
	mu   sync.Mutex
	done map[string]bool
	// IP address that sent each document, by loader ID.
	from   map[string]string
	signal chan struct{}
}

func (l *loads) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.done, l.from = map[string]bool{}, map[string]string{}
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

func (l *loads) answered(params json.RawMessage) {
	var event struct {
		// The same as the loader ID when the request is for a document.
		RequestID string `json:"requestId"`
		Type      string `json:"type"`
		Response  struct {
			RemoteIP string `json:"remoteIPAddress"`
		} `json:"response"`
	}
	if json.Unmarshal(params, &event) != nil || event.Type != "Document" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.from[event.RequestID] = strings.Trim(event.Response.RemoteIP, "[]")
}

func (l *loads) servedBy(loaderID string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.from[loaderID]
}

type tab struct {
	conn              *conn
	targetID, session string
	loads             loads
	problems          problems
	// gone is cancelled, with the reason as its cause, when the renderer crashes.
	gone  context.Context
	crash context.CancelCauseFunc
}

// Its own window, so that it keeps rendering.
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

func (t *tab) call(ctx context.Context, method string, params, result any) error {
	ctx, cancel := t.bound(ctx)
	defer cancel()
	return t.conn.call(ctx, t.session, method, params, result)
}

func (t *tab) bound(ctx context.Context) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(t.gone, func() { cancel(context.Cause(t.gone)) })
	return ctx, func() {
		stop()
		cancel(nil)
	}
}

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
		// An open dialog freezes the page. Dismissed elsewhere: this goroutine must keep reading.
		go t.dismissDialog()
	case "Inspector.targetCrashed":
		t.crash(fault.New(fault.Unavailable, "browser.crashed", "the page crashed its renderer", "send the request again"))
	case "Network.responseReceived":
		t.loads.answered(params)
		t.problems.observe(method, params)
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

func (t *tab) reset(ctx context.Context) error {
	if err := context.Cause(t.gone); err != nil {
		return err
	}
	return t.call(ctx, "Page.navigate", map[string]any{"url": "about:blank"}, nil)
}

func (t *tab) discard(ctx context.Context) error {
	t.conn.listen(t.session, nil)
	t.crash(nil)
	return t.conn.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": t.targetID}, nil)
}

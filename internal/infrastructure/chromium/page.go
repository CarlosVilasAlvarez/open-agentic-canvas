package chromium

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

// Lazy images are made eager, or those out of view would never load.
const settled = `(async () => {
	await document.fonts.ready;
	await Promise.all(Array.from(document.images, image => {
		image.loading = 'eager';
		return image.decode().catch(() => {});
	}));
	await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
})()`

type ScriptError struct {
	Message string
}

func (e *ScriptError) Error() string { return "javascript: " + e.Message }

type NavigationError struct {
	Path   string
	Reason string
}

func (e *NavigationError) Error() string {
	return fmt.Sprintf("loading %s failed: %s", e.Path, e.Reason)
}

type ClosedPageError struct{}

func (*ClosedPageError) Error() string { return "chromium: the page is closed" }

type page struct {
	browser *Browser
	engine  *engine
	tab     *tab
	closed  atomic.Bool

	width, height int
	scale         float64
	// Stays that of this page when its scripts ask for another address.
	loaderID string
}

func (p *page) call(ctx context.Context, method string, params, result any) error {
	if p.closed.Load() {
		return &ClosedPageError{}
	}
	ctx, expired := p.limit(ctx)
	return expired(p.tab.call(ctx, method, params, result))
}

// expired must be given the result: on timeout it discards the tab, which an endless script would hold.
func (p *page) limit(ctx context.Context) (bounded context.Context, expired func(error) error) {
	limit := p.browser.options.PageLimit
	hung := fault.Newf(fault.Unavailable, "browser.timeout", "the page did not answer in %s: the board probably has an endless loop", limit).
		WithFix("Remove the loop from the script of the board, then send the request again")
	bounded, cancel := context.WithTimeoutCause(ctx, limit, hung)
	return bounded, func(err error) error {
		defer cancel()
		if err != nil && errors.Is(context.Cause(bounded), hung) {
			p.tab.crash(hung)
			return hung
		}
		return err
	}
}

func (p *page) load(ctx context.Context, spec ports.PageSpec) error {
	p.scale = spec.Scale
	if p.scale == 0 {
		p.scale = 1
	}
	if err := p.Resize(ctx, spec.Width, spec.Height); err != nil {
		return err
	}
	motion := "no-preference"
	if spec.ReducedMotion {
		motion = "reduce"
	}
	media := map[string]any{"features": []map[string]string{{"name": "prefers-reduced-motion", "value": motion}}}
	if err := p.call(ctx, "Emulation.setEmulatedMedia", media, nil); err != nil {
		return err
	}
	p.tab.problems.reset()
	p.tab.loads.reset()
	if err := p.navigate(ctx, spec.URL); err != nil {
		return err
	}
	return p.Evaluate(ctx, settled, nil)
}

func (p *page) navigate(ctx context.Context, address string) error {
	var started struct {
		LoaderID  string `json:"loaderId"`
		ErrorText string `json:"errorText"`
	}
	if err := p.call(ctx, "Page.navigate", map[string]any{"url": address}, &started); err != nil {
		return err
	}
	if started.ErrorText != "" {
		return &NavigationError{Path: pathOf(address), Reason: started.ErrorText}
	}
	p.loaderID = started.LoaderID
	ctx, expired := p.limit(ctx)
	ctx, cancel := p.tab.bound(ctx)
	defer cancel()
	return expired(p.loaded(ctx, started.LoaderID))
}

func (p *page) loaded(ctx context.Context, loaderID string) error {
	for !p.tab.loads.finished(loaderID) {
		select {
		case <-p.tab.loads.signal:
		case <-p.tab.conn.done:
			return lostBrowser()
		case <-ctx.Done():
			return context.Cause(ctx)
		}
	}
	return nil
}

func (p *page) Evaluate(ctx context.Context, expression string, result any) error {
	var reply struct {
		Result           remoteValue       `json:"result"`
		ExceptionDetails *exceptionDetails `json:"exceptionDetails"`
	}
	params := map[string]any{"expression": expression, "awaitPromise": true, "returnByValue": true}
	if err := p.call(ctx, "Runtime.evaluate", params, &reply); err != nil {
		return err
	}
	if reply.ExceptionDetails != nil {
		return &ScriptError{Message: reply.ExceptionDetails.message()}
	}
	if result == nil || reply.Result.Value == nil {
		return nil
	}
	if err := json.Unmarshal(reply.Result.Value, result); err != nil {
		return fmt.Errorf("chromium: decode the value of an expression: %w", err)
	}
	return nil
}

func (p *page) Resize(ctx context.Context, width, height int) error {
	err := p.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": p.scale, "mobile": false,
	}, nil)
	if err == nil {
		p.width, p.height = width, height
	}
	return err
}

func (p *page) PDF(ctx context.Context) ([]byte, error) {
	var printed struct {
		Data []byte `json:"data"`
	}
	err := p.call(ctx, "Page.printToPDF", map[string]any{
		"preferCSSPageSize": true, "printBackground": true,
		"marginTop": 0, "marginBottom": 0, "marginLeft": 0, "marginRight": 0,
	}, &printed)
	return printed.Data, err
}

func (p *page) Problems() []string {
	if p.closed.Load() {
		return nil
	}
	return p.tab.problems.all()
}

func (p *page) ServedBy() string {
	if p.closed.Load() {
		return ""
	}
	return p.tab.loads.servedBy(p.loaderID)
}

func (p *page) Close() {
	if p.closed.CompareAndSwap(false, true) {
		p.browser.release(p.engine, p.tab)
	}
}

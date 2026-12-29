package chromium

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// settled resolves once fonts and images are ready and two frames have been drawn. Lazy images
// are made eager, or those out of view would never load.
const settled = `(async () => {
	await document.fonts.ready;
	await Promise.all(Array.from(document.images, image => {
		image.loading = 'eager';
		return image.decode().catch(() => {});
	}));
	await new Promise(done => requestAnimationFrame(() => requestAnimationFrame(done)));
})()`

// ScriptError is a JavaScript exception raised by an evaluated expression.
type ScriptError struct {
	Message string
}

// Error implements error.
func (e *ScriptError) Error() string { return "javascript: " + e.Message }

// NavigationError is a page that could not be loaded.
type NavigationError struct {
	Path   string
	Reason string
}

// Error implements error.
func (e *NavigationError) Error() string {
	return fmt.Sprintf("loading %s failed: %s", e.Path, e.Reason)
}

// ClosedPageError is the use of a page after Close.
type ClosedPageError struct{}

// Error implements error.
func (*ClosedPageError) Error() string { return "chromium: the page is closed" }

// page is a tab on loan.
type page struct {
	browser *Browser
	engine  *engine
	tab     *tab
	closed  atomic.Bool

	width, height int
	scale         float64
}

func (p *page) call(ctx context.Context, method string, params, result any) error {
	if p.closed.Load() {
		return &ClosedPageError{}
	}
	ctx, expired := p.limit(ctx)
	return expired(p.tab.call(ctx, method, params, result))
}

// limit gives the page a time to answer. What ran out is told by expired, which also discards the
// tab: a script that never ends would hold it for good.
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

// load sets up the viewport, navigates and waits until the page is ready to be looked at.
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

// navigate goes to the address and waits for its load event.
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
	ctx, expired := p.limit(ctx)
	ctx, cancel := p.tab.bound(ctx)
	defer cancel()
	return expired(p.loaded(ctx, started.LoaderID))
}

// loaded waits for the load event of a navigation.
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

// Evaluate implements ports.Page.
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

// Resize implements ports.Page.
func (p *page) Resize(ctx context.Context, width, height int) error {
	err := p.call(ctx, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": width, "height": height, "deviceScaleFactor": p.scale, "mobile": false,
	}, nil)
	if err == nil {
		p.width, p.height = width, height
	}
	return err
}

// PDF implements ports.Page.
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

// Problems implements ports.Page.
func (p *page) Problems() []string {
	if p.closed.Load() {
		return nil
	}
	return p.tab.problems.all()
}

// Close implements ports.Page. Calling it again does nothing.
func (p *page) Close() {
	if p.closed.CompareAndSwap(false, true) {
		p.browser.release(p.engine, p.tab)
	}
}

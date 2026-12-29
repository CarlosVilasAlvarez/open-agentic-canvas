package rendering

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeHidden = "element.hidden"
	codeStart  = "board.start"

	// longestPage is the tallest page shown whole.
	longestPage = 40000
	// longestShot is the longest side of a picture that models accept.
	longestShot = 8000

	settle = "window.__oac.settle()"

	// Heights of a viewport for boards that have none of their own.
	narrowWidth  = 500
	narrowHeight = 844
	wideHeight   = 900
)

// viewport is how tall the window of a frame is.
func viewport(size canvas.Size) int {
	switch {
	case !size.Auto:
		return size.Height
	case size.Width <= narrowWidth:
		return narrowHeight
	}
	return wideHeight
}

// address is where the server shows the frame with its overrides.
func (s *Service) address(v view) (string, error) {
	frame := v.frame
	query := url.Values{"size": {frame.Size}}
	if frame.Theme != "" {
		query.Set("theme", frame.Theme)
	}
	if len(frame.State) > 0 {
		state, err := json.Marshal(frame.State)
		if err != nil {
			return "", fmt.Errorf("encode the state of %s: %w", frame.ID, err)
		}
		query.Set("state", string(state))
	}
	at := "/render/"
	if v.rev != 0 {
		at += fmt.Sprintf("at/%d/", v.rev)
	}
	return s.deps.BaseURL() + at + url.PathEscape(frame.ID) + "?" + query.Encode(), nil
}

// open loads the frame of a view and puts the inspect bundle in it.
func (s *Service) open(ctx context.Context, v view, scale float64) (ports.Page, error) {
	address, err := s.address(v)
	if err != nil {
		return nil, err
	}
	page, err := s.deps.Browser.Open(ctx, ports.PageSpec{URL: address, Width: v.doc.Size.Width, Height: viewport(v.doc.Size), Scale: scale})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", v.frame.ID, err)
	}
	if err := page.Evaluate(ctx, s.deps.Scripts, nil); err != nil {
		page.Close()
		return nil, fmt.Errorf("prepare %s: %w", v.frame.ID, err)
	}
	return page, nil
}

// openStarted loads the frame of a view to run it. A board whose scripts keep it from starting is
// refused with what they did wrong.
func (s *Service) openStarted(ctx context.Context, v view, scale float64) (ports.Page, error) {
	page, err := s.open(ctx, v, scale)
	if err != nil {
		return nil, err
	}
	var stuck bool
	err = page.Evaluate(ctx, "window.__oac === undefined", &stuck)
	if err == nil && stuck {
		why := cmp.Or(strings.Join(page.Problems(), "; "), "a script took window.__oac away")
		err = fault.Newf(fault.Invalid, codeStart, "%s did not start: %s", v.frame.ID, why).
			WithFix("Correct what fails, most often a <script> of the board")
	}
	if err != nil {
		page.Close()
		return nil, fmt.Errorf("start %s: %w", v.frame.ID, err)
	}
	return page, nil
}

// documentHeight is the height of the whole page, and remembers it for a frame that grows.
func (s *Service) documentHeight(ctx context.Context, page ports.Page, v view) (int, error) {
	if !v.doc.Size.Auto {
		return v.doc.Size.Height, nil
	}
	var height int
	if err := page.Evaluate(ctx, "document.documentElement.scrollHeight", &height); err != nil {
		return 0, fmt.Errorf("measure %s: %w", v.frame.ID, err)
	}
	height = min(max(height, 1), longestPage)
	s.learn(v, height)
	return height, nil
}

// fitting is the scale, at most the one wanted, at which no side of an area is over the limit.
func fitting(limit int, area ports.Rect, wanted float64) float64 {
	return min(wanted, float64(limit)/max(area.Width, area.Height))
}

// elementBox is where an element is, in document coordinates.
func elementBox(ctx context.Context, page ports.Page, address string) (ports.Rect, error) {
	selector, err := json.Marshal(`[data-oid="` + address + `"]`)
	if err != nil {
		return ports.Rect{}, fmt.Errorf("encode %s: %w", address, err)
	}
	var box *ports.Rect
	script := fmt.Sprintf(`(() => { const e = document.querySelector(%s); if (!e) return null;
const r = e.getBoundingClientRect(); return { x: r.x + scrollX, y: r.y + scrollY, w: r.width, h: r.height }; })()`, selector)
	if err := page.Evaluate(ctx, script, &box); err != nil {
		return ports.Rect{}, fmt.Errorf("find %s: %w", address, err)
	}
	if box == nil || box.Width <= 0 || box.Height <= 0 {
		return ports.Rect{}, fault.Newf(fault.NotFound, codeHidden, "%s is not shown in this state", address).
			WithFix("Pass state to show it, or inspect the frame to see what is shown")
	}
	return *box, nil
}

package delivering

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

const maxHeight = 40000

type Shown struct {
	page          ports.Page
	width, height int
}

func (s *Service) openFrame(ctx context.Context, frame canvas.Frame, scale float64) (Shown, error) {
	now := s.deps.Workspace.Snapshot()
	doc, err := now.Build(frame)
	if err != nil {
		return Shown{}, err
	}
	width, height := doc.Size.Width, doc.Size.Height
	if doc.Size.Auto {
		height = guessHeight(width)
	}
	address := s.deps.BaseURL() + "/render/" + url.PathEscape(frame.ID) + query(frame)
	page, err := s.deps.Browser.Open(ctx, ports.PageSpec{URL: address, Width: width, Height: height, Scale: scale})
	if err != nil {
		return Shown{}, fmt.Errorf("open %s: %w", frame.ID, err)
	}
	view := Shown{page, width, height}
	if err := s.rest(ctx, page); err != nil {
		page.Close()
		return Shown{}, err
	}
	if doc.Size.Auto {
		view.height, err = fit(ctx, page, width)
	}
	if err != nil {
		page.Close()
		return Shown{}, err
	}
	return view, nil
}

// The frame's settings go in the URL so that a made-up frame renders too.
func query(frame canvas.Frame) string {
	values := url.Values{"size": {frame.Size}}
	if frame.Theme != "" {
		values.Set("theme", frame.Theme)
	}
	if len(frame.State) > 0 {
		if data, err := json.Marshal(frame.State); err == nil {
			values.Set("state", string(data))
		}
	}
	return "?" + values.Encode()
}

func guessHeight(width int) int {
	if width < 600 {
		return 844
	}
	return 900
}

func (s *Service) rest(ctx context.Context, page ports.Page) error {
	if err := page.Evaluate(ctx, s.deps.CaptureScript+"\n;void 0", nil); err != nil {
		return fmt.Errorf("prepare the page: %w", err)
	}
	if err := page.Evaluate(ctx, "window.oacCapture.settle()", nil); err != nil {
		return fmt.Errorf("settle the page: %w", err)
	}
	return nil
}

func fit(ctx context.Context, page ports.Page, width int) (int, error) {
	var height int
	if err := page.Evaluate(ctx, "Math.ceil(document.documentElement.getBoundingClientRect().height)", &height); err != nil {
		return 0, fmt.Errorf("read the height: %w", err)
	}
	height = min(max(height, 1), maxHeight)
	return height, page.Resize(ctx, width, height)
}

func (v Shown) screenshot(ctx context.Context, format string, scale float64) ([]byte, error) {
	return v.page.Screenshot(ctx, ports.Shot{
		Format: format, Quality: 92,
		Clip: &ports.Rect{Width: float64(v.width), Height: float64(v.height)}, Scale: scale,
	})
}

func parallel(n int, work func(i int) error) []error {
	const atOnce = 4
	failed := make([]error, n)
	slots := make(chan struct{}, atOnce)
	var running sync.WaitGroup
	for i := range n {
		slots <- struct{}{}
		running.Go(func() {
			defer func() { <-slots }()
			failed[i] = work(i)
		})
	}
	running.Wait()
	return failed
}

func boardText(now *workspace.Snapshot, name string) string {
	file, _ := now.File(workspace.Boards.Path(name))
	return string(file.Data)
}

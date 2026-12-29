package chromium

import (
	"cmp"
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

type viewportClip struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Scale  float64 `json:"scale"`
}

type captureParams struct {
	Format                string        `json:"format"`
	Quality               int           `json:"quality,omitempty"`
	Clip                  *viewportClip `json:"clip,omitempty"`
	CaptureBeyondViewport bool          `json:"captureBeyondViewport"`
	OptimizeForSpeed      bool          `json:"optimizeForSpeed"`
}

// Screenshot implements ports.Page.
func (p *page) Screenshot(ctx context.Context, shot ports.Shot) (picture []byte, err error) {
	params := captureParams{Format: cmp.Or(shot.Format, "png")}
	if params.Format == "png" {
		params.OptimizeForSpeed = true
	} else {
		params.Quality = shot.Quality
	}
	if err := p.frame(ctx, shot, &params); err != nil {
		return nil, err
	}
	if shot.Transparent {
		transparent := map[string]any{"color": map[string]int{"r": 0, "g": 0, "b": 0, "a": 0}}
		if err := p.call(ctx, "Emulation.setDefaultBackgroundColorOverride", transparent, nil); err != nil {
			return nil, err
		}
		defer p.restoreBackground(ctx)
	}
	var captured struct {
		Data []byte `json:"data"`
	}
	if err := p.call(ctx, "Page.captureScreenshot", params, &captured); err != nil {
		return nil, err
	}
	// The browser says nothing when a picture is over the limits of its format.
	if len(captured.Data) == 0 {
		return nil, fault.New(fault.Invalid, "picture.size", "the picture is too large for "+params.Format,
			"Use a smaller scale, png, or one element at a time")
	}
	return captured.Data, nil
}

// frame sets the area and size of the picture. The viewport at its own scale needs neither.
func (p *page) frame(ctx context.Context, shot ports.Shot, params *captureParams) error {
	scale := cmp.Or(shot.Scale, 1)
	if shot.Clip == nil && scale == 1 {
		return nil
	}
	var metrics struct {
		Viewport struct {
			PageX float64 `json:"pageX"`
			PageY float64 `json:"pageY"`
		} `json:"cssVisualViewport"`
	}
	if err := p.call(ctx, "Page.getLayoutMetrics", nil, &metrics); err != nil {
		return err
	}
	view := ports.Rect{X: metrics.Viewport.PageX, Y: metrics.Viewport.PageY, Width: float64(p.width), Height: float64(p.height)}
	area := view
	if shot.Clip != nil {
		area = *shot.Clip
	}
	params.Clip = &viewportClip{X: area.X, Y: area.Y, Width: area.Width, Height: area.Height, Scale: scale}
	params.CaptureBeyondViewport = !contains(view, area)
	return nil
}

func contains(outer, inner ports.Rect) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y &&
		inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// restoreBackground runs even when the caller has given up, or the tab would stay transparent.
func (p *page) restoreBackground(ctx context.Context) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), housekeeping)
	defer cancel()
	// A tab that cannot be restored is broken and is replaced when the page closes.
	_ = p.call(ctx, "Emulation.setDefaultBackgroundColorOverride", map[string]any{}, nil)
}

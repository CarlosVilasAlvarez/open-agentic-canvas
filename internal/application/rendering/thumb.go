package rendering

import (
	"context"
	"fmt"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
)

const (
	minThumb     = 40
	maxThumb     = 2000
	thumbQuality = 90
	// longestThumb is about the longest side that a WebP can have.
	longestThumb = 16000
)

// Thumb returns a settled picture of a frame as WebP, and the hash of what it shows. Those who ask
// for the same picture at once share one render.
func (s *Service) Thumb(ctx context.Context, frameID string, width int) ([]byte, string, error) {
	defer s.demand.begin()()
	v, err := s.view(s.deps.Workspace.Snapshot(), frameID, overrides{})
	if err != nil {
		return nil, "", err
	}
	picture, err := s.picture(ctx, v, min(max(width, minThumb), maxThumb))
	return picture, v.doc.Hash, err
}

func (s *Service) picture(ctx context.Context, v view, width int) ([]byte, error) {
	key := fmt.Sprintf("%s@%d", v.doc.Hash, width)
	return s.thumbs.do(ctx, key, func(ctx context.Context) ([]byte, error) {
		return s.thumbnail(ctx, v, width)
	})
}

// thumbnail takes the picture from disk, or renders and keeps it.
func (s *Service) thumbnail(ctx context.Context, v view, width int) ([]byte, error) {
	kept, ok, err := s.deps.Thumbnails.LoadThumb(ctx, v.doc.Hash, width)
	if err != nil {
		return nil, fmt.Errorf("read the thumbnail of %s: %w", v.frame.ID, err)
	}
	if ok && len(kept) > 0 {
		return kept, nil
	}
	page, err := s.openStarted(ctx, v, 1)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	if err := page.Evaluate(ctx, settle, nil); err != nil {
		return nil, fmt.Errorf("settle %s: %w", v.frame.ID, err)
	}
	height, err := s.documentHeight(ctx, page, v)
	if err != nil {
		return nil, err
	}
	area := ports.Rect{Width: float64(v.doc.Size.Width), Height: float64(height)}
	picture, err := page.Screenshot(ctx, ports.Shot{
		Format: "webp", Quality: thumbQuality, Clip: &area,
		Scale: fitting(longestThumb, area, float64(width)/area.Width),
	})
	if err != nil {
		return nil, fmt.Errorf("take the thumbnail of %s: %w", v.frame.ID, err)
	}
	if err := s.deps.Thumbnails.SaveThumb(ctx, v.doc.Hash, width, picture); err != nil {
		return nil, fmt.Errorf("keep the thumbnail of %s: %w", v.frame.ID, err)
	}
	return picture, nil
}

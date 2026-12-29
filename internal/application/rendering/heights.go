package rendering

import (
	"context"
	"fmt"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// Height returns the height of a document. It says false for one that grows with its content and
// has not been measured yet.
func (s *Service) Height(doc *workspace.Document) (int, bool) {
	if !doc.Size.Auto {
		return doc.Size.Height, true
	}
	return s.heights.get(doc.Hash)
}

// OnHeight calls the listener when the height of a growing frame becomes known.
func (s *Service) OnHeight(listener func(frameID string, height int)) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.onHeight = append(s.onHeight, listener)
}

func (s *Service) learn(v view, height int) {
	if known, ok := s.heights.get(v.doc.Hash); ok && known == height {
		return
	}
	s.heights.put(v.doc.Hash, height)
	if v.rev != 0 {
		return // It is of the past: the frame on the canvas has another height.
	}
	s.mutex.Lock()
	listeners := slices.Clone(s.onHeight)
	s.mutex.Unlock()
	for _, listener := range listeners {
		listener(v.frame.ID, height)
	}
}

func (s *Service) measureHeight(ctx context.Context, frameID string) {
	v, err := s.view(s.deps.Workspace.Snapshot(), frameID, overrides{})
	if err != nil {
		return
	}
	if _, known := s.Height(v.doc); known {
		return
	}
	if _, err := s.measure(ctx, v); err != nil && ctx.Err() == nil {
		s.deps.Report(fmt.Errorf("measure the height of %s: %w", frameID, err))
	}
}

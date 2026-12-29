package rendering

import (
	"context"
	"fmt"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
)

// Measurement is what the inspect bundle reads from a page.
type Measurement struct {
	Width      float64     `json:"width"`
	Height     float64     `json:"height"`
	Elements   []Element   `json:"elements"`
	Animations []Animation `json:"animations"`
}

// Element is one measured element, in document order.
type Element struct {
	ID string `json:"id"`
	// Parent is the index of the nearest measured ancestor, -1 for a root.
	Parent    int                 `json:"parent"`
	Tag       string              `json:"tag"`
	Component string              `json:"component,omitempty"`
	Role      string              `json:"role"`
	Name      string              `json:"name"`
	Text      string              `json:"text"`
	Box       ports.Rect          `json:"box"`
	Visible   bool                `json:"visible"`
	Styles    map[string]string   `json:"styles"`
	Vars      map[string][]string `json:"vars,omitempty"`
	Classes   []string            `json:"classes,omitempty"`
	Lines     int                 `json:"lines"`
}

// Animation is something that moves.
type Animation struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Type       string           `json:"type"`
	Duration   float64          `json:"duration"`
	Delay      float64          `json:"delay,omitempty"`
	Easing     string           `json:"easing"`
	Iterations float64          `json:"iterations"`
	Properties []string         `json:"properties"`
	Keyframes  []map[string]any `json:"keyframes,omitempty"`
}

// measure reads the layout of a frame, once for every document that looks different.
func (s *Service) measure(ctx context.Context, v view) (*Measurement, error) {
	measured, err := s.measures.do(ctx, v.doc.Hash, func(ctx context.Context) (*Measurement, error) {
		page, err := s.open(ctx, v, 1)
		if err != nil {
			return nil, err
		}
		defer page.Close()
		measured := &Measurement{}
		if err := page.Evaluate(ctx, "window.oacInspect.measure()", measured); err != nil {
			return nil, fmt.Errorf("measure %s: %w", v.frame.ID, err)
		}
		return measured, nil
	})
	if err == nil && v.doc.Size.Auto {
		s.learn(v, min(int(measured.Height), longestPage))
	}
	return measured, err
}

// Boxes says where every shown element of a frame is, by address.
func (s *Service) Boxes(ctx context.Context, frameID string) (map[string]ports.Rect, error) {
	defer s.demand.begin()()
	v, err := s.view(s.deps.Workspace.Snapshot(), frameID, overrides{})
	if err != nil {
		return nil, err
	}
	measured, err := s.measure(ctx, v)
	if err != nil {
		return nil, err
	}
	boxes := map[string]ports.Rect{}
	for _, element := range measured.Elements {
		if element.Visible {
			boxes[element.ID] = element.Box
		}
	}
	return boxes, nil
}

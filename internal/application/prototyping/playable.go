// Package prototyping plays flows: it describes them for the player and runs them as tests.
package prototyping

import (
	"cmp"
	"fmt"
	"maps"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// Deps are what the service needs.
type Deps struct {
	Workspace *workspace.Workspace
	Browser   ports.Browser
	// BaseURL is where the boards are served.
	BaseURL func() string
	// PlayerURL is where a person can watch a flow.
	PlayerURL func(id string) string
}

// Service is the feature.
type Service struct {
	deps Deps
	// turn is held by the flow that plays. Each needs several pages of the few there are: two flows could
	// take some each and wait for the other for ever.
	turn chan struct{}
}

// New returns the service.
func New(deps Deps) *Service { return &Service{deps: deps, turn: make(chan struct{}, 1)} }

// Playable describes a flow, a frame or a board. A flow wins when names are the same.
func (s *Service) Playable(id string) (*flow.Playable, error) {
	now := s.deps.Workspace.Snapshot()
	if _, ok := now.File(workspace.Flows.Path(id)); ok {
		f, err := now.Flow(id)
		if err != nil {
			return nil, err
		}
		return playable(now, id, f)
	}
	if _, err := now.Frame(id); err != nil {
		if missing := now.Missing(workspace.Flows, id); len(now.Names(workspace.Flows)) > 0 {
			return nil, missing
		}
		return nil, err
	}
	return playable(now, id, &flow.Flow{Start: id})
}

// The height of a screen whose board has no height of its own.
const (
	phoneWidth  = 500
	phoneHeight = 844
	wideHeight  = 900
)

func playable(s *workspace.Snapshot, id string, f *flow.Flow) (*flow.Playable, error) {
	start, err := s.Frame(f.Start)
	if err != nil {
		return nil, err
	}
	size, err := canvas.ParseSize(cmp.Or(f.Size, start.Size))
	if err != nil {
		return nil, err
	}
	if size.Auto {
		size = canvas.Size{Width: size.Width, Height: wideHeight}
		if size.Width <= phoneWidth {
			size.Height = phoneHeight
		}
	}
	c, err := s.Canvas()
	if err != nil {
		return nil, err
	}
	boards := map[string]string{}
	for _, name := range s.Names(workspace.Boards) {
		boards[name] = name
		if frames := c.FramesOf(name); len(frames) > 0 {
			boards[name] = cmp.Or(frames[0].Title, name)
		}
	}
	state := map[string]any{}
	maps.Copy(state, f.State)
	steps := f.Steps
	if steps == nil {
		steps = []flow.Step{}
	}
	return &flow.Playable{
		ID: id, Title: cmp.Or(f.Title, start.Title, id), Start: f.Start, Board: start.Board,
		Width: size.Width, Height: size.Height, Size: fmt.Sprintf("%dx%d", size.Width, size.Height), Theme: cmp.Or(f.Theme, start.Theme),
		State: state, Steps: steps, Boards: boards,
	}, nil
}

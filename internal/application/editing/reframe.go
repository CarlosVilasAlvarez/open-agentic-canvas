package editing

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// The zero value means there are no frames to bring back.
type reframed struct {
	changes []workspace.Change
	frames  []string
}

func (s *Service) reframed(ctx context.Context, rev int, paths []string) (reframed, error) {
	then, err := s.stateAt(rev)
	if err != nil || !frameable(then, paths) {
		return reframed{}, err
	}
	current, err := s.workspace.Snapshot().Canvas()
	if err != nil {
		return reframed{}, err
	}
	data, err := s.version(ctx, workspace.CanvasFile, then)
	if err != nil {
		return reframed{}, err
	}
	earlier, err := parseEarlier(data)
	if err != nil {
		return reframed{}, err
	}
	b := newBatch(s.workspace.Snapshot())
	frames, err := addFrames(b, current, current.Lost(earlier, unplaced(current, paths)))
	if err != nil || len(frames) == 0 {
		return reframed{}, err
	}
	for _, path := range paths {
		data, err := s.version(ctx, path, then)
		if err != nil {
			return reframed{}, err
		}
		b.put(path, string(data))
	}
	return reframed{b.changes(), frames}, nil
}

// A path absent at that revision is left to the plain restore, which deletes it or reports it.
func frameable(then map[string]string, paths []string) bool {
	absent := func(path string) bool { return then[path] == "" }
	return len(paths) > 0 && !slices.Contains(paths, workspace.CanvasFile) &&
		!absent(workspace.CanvasFile) && !slices.ContainsFunc(paths, absent)
}

func (s *Service) stateAt(rev int) (map[string]string, error) {
	if _, err := s.workspace.Revision(rev); err != nil {
		return nil, err
	}
	state := map[string]string{}
	for _, revision := range slices.Backward(s.workspace.Revisions(math.MaxInt)) {
		if revision.Rev > rev {
			break
		}
		for _, change := range revision.Files {
			state[change.Path] = change.After
		}
	}
	return state, nil
}

func (s *Service) version(ctx context.Context, path string, state map[string]string) ([]byte, error) {
	data, err := s.workspace.Content(ctx, state[path])
	if err != nil {
		return nil, fmt.Errorf("read a version of %s: %w", path, err)
	}
	return data, nil
}

// An unreadable earlier canvas has no frames to give back.
func parseEarlier(data []byte) (*canvas.Canvas, error) {
	earlier, err := canvas.Parse(workspace.CanvasFile, data)
	if broken := new(fault.Error); errors.As(err, &broken) {
		return &canvas.Canvas{}, nil
	}
	return earlier, err
}

func unplaced(c *canvas.Canvas, paths []string) map[string]bool {
	lost := map[string]bool{}
	for _, path := range paths {
		if found, err := target.ResolveNew(path); err == nil && found.Kind == workspace.Boards {
			lost[found.Name] = len(c.FramesOf(found.Name)) == 0
		}
	}
	return lost
}

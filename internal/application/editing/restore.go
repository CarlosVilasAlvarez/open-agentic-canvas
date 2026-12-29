package editing

import (
	"context"
	"fmt"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
)

// UndoInput takes nothing.
type UndoInput struct{}

// UndoOutput lists the files that went back.
type UndoOutput = Output

// Undo brings back the state before the last change.
func (s *Service) Undo(ctx context.Context, _ UndoInput) (UndoOutput, error) {
	result, err := s.workspace.Undo(ctx)
	if err != nil {
		return Output{}, err
	}
	return output(result), nil
}

// RestoreInput brings back an earlier revision.
type RestoreInput struct {
	Rev     int      `json:"rev" required:"true" doc:"revision to go back to, as history lists it"`
	Targets []string `json:"targets,omitempty" doc:"only these boards, components or paths, deleted ones too; default everything"`
}

// RestoreOutput lists the files that went back.
type RestoreOutput = Output

// Restore brings the design, or some files, back to how they were at a revision.
func (s *Service) Restore(ctx context.Context, in RestoreInput) (RestoreOutput, error) {
	paths := make([]string, len(in.Targets))
	for i, name := range in.Targets {
		path, err := s.restored(name)
		if err != nil {
			return Output{}, err
		}
		paths[i] = path
	}
	return s.restore(ctx, in.Rev, paths)
}

// restore brings the paths back. Boards that are no longer on the canvas get their frames back in
// the same revision.
func (s *Service) restore(ctx context.Context, rev int, paths []string) (Output, error) {
	reframed, err := s.reframed(ctx, rev, paths)
	if err != nil {
		return Output{}, err
	}
	if len(reframed.frames) == 0 {
		result, err := s.workspace.Restore(ctx, rev, paths)
		if err != nil {
			return Output{}, err
		}
		return output(result), nil
	}
	out, err := s.commit(ctx, "restore", fmt.Sprintf("back to revision %d", rev), reframed.changes)
	out.Frames = reframed.frames
	return out, err
}

// restored names the file of a target, which may no longer exist.
func (s *Service) restored(name string) (string, error) {
	if found, err := target.Resolve(s.workspace.Snapshot(), name); err == nil {
		return found.Path, nil
	}
	found, err := target.ResolveNew(name)
	return found.Path, err
}

package editing

import (
	"context"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeCanvas     = "canvas.change"
	codeFrameState = "canvas.state"
)

type CanvasInput struct {
	Changes []canvas.Change `json:"changes" required:"true" doc:"ops in order: add-frame{board,size}, matrix{board,sizes,states?,themes?}, update-frame{id}, move-frame{id}, remove-frame{id}, add-section{title}, update-section{id} (choose:true asks the person to pick one of its frames), move-section{id}, remove-section{id}, add-page{title}, update-page{id,title}, remove-page{id}, set-title{title}"`
}

type CanvasOutput = Output

func (s *Service) Canvas(ctx context.Context, in CanvasInput) (CanvasOutput, error) {
	if len(in.Changes) == 0 {
		return Output{}, fault.New(fault.Invalid, codeCanvas, "there are no changes", `Send changes such as [{"op":"add-frame","board":"cart","size":"phone"}]`)
	}
	snapshot := s.workspace.Snapshot()
	if err := boardsExist(snapshot, in.Changes); err != nil {
		return Output{}, err
	}
	current, err := snapshot.Canvas()
	if err != nil {
		return Output{}, err
	}
	next := current.Clone()
	applied, err := next.Apply(in.Changes)
	if err != nil {
		return Output{}, err
	}
	out, err := s.commit(ctx, "canvas", count(len(in.Changes), "change"),
		[]workspace.Change{{Path: workspace.CanvasFile, Data: next.Encode()}})
	out.Frames, out.ChangedFrames, out.RemovedFrames = applied.Added, applied.Changed, applied.Removed
	out.Problems = append(out.Problems, refusedStates(snapshot, next, slices.Concat(applied.Added, applied.Changed))...)
	return out, err
}

func boardsExist(s *workspace.Snapshot, changes []canvas.Change) error {
	for _, change := range changes {
		if change.Board == "" {
			continue
		}
		if _, ok := s.File(workspace.Boards.Path(change.Board)); !ok {
			return s.Missing(workspace.Boards, change.Board)
		}
	}
	return nil
}

func refusedStates(s *workspace.Snapshot, c *canvas.Canvas, frames []string) []workspace.Problem {
	// An unreadable app.json is reported as a problem of its own.
	app, _ := s.App()
	var problems []workspace.Problem
	for _, id := range frames {
		frame, ok := c.Frame(id)
		if !ok {
			continue
		}
		b, err := s.Board(frame.Board)
		if err != nil {
			continue
		}
		for _, refused := range b.Refused(frame.State, app) {
			problems = append(problems, workspace.Problem{
				Path: workspace.CanvasFile, Code: codeFrameState,
				Message: "frame " + id + ": " + refused.Message, Fix: refused.Fix,
			})
		}
	}
	return problems
}

package rendering

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/rendering/trial"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace/target"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const parallel = 4

type CheckInput struct {
	Target string `json:"target,omitempty" doc:"Frame, board, element, component or flow. Empty checks everything"`
}

type scope struct {
	frames       []canvas.Frame
	files, flows []string
	element      string
	isOneFrame   bool
}

func (s *Service) Check(ctx context.Context, in CheckInput) (CheckOutput, error) {
	defer s.demand.begin()()
	now := s.deps.Workspace.Snapshot()
	covered, err := s.scope(now, in.Target)
	if err != nil {
		return CheckOutput{}, err
	}
	findings, err := s.look(ctx, now, covered.frames)
	if err != nil {
		return CheckOutput{}, err
	}
	plan := trial.Plan(now, covered.frames, covered.isOneFrame)
	tried, err := together(plan, func(t trial.Trial) ([]Finding, error) { return s.try(ctx, now, t) })
	if err != nil {
		return CheckOutput{}, err
	}
	findings = withNew(findings, tried)
	written, err := (&sources{now, covered}).findings()
	if err != nil {
		return CheckOutput{}, err
	}
	findings = append(findings, written...)
	if covered.element != "" {
		findings = slices.DeleteFunc(findings, func(f Finding) bool {
			return !strings.HasPrefix(board.Bare(f.ID)+"/", board.Bare(covered.element)+"/")
		})
	}
	return report(len(covered.frames), findings).with(plan), nil
}

func (s *Service) scope(now *workspace.Snapshot, name string) (scope, error) {
	if name == "" {
		return everything(now)
	}
	found, err := target.Resolve(now, name)
	if err != nil {
		return scope{}, err
	}
	switch {
	case found.Kind == workspace.Flows:
		return scope{flows: []string{found.Name}}, nil
	case found.Kind == workspace.Components:
		return scope{files: []string{found.Path}}, nil
	case found.Kind != workspace.Boards:
		return everything(now)
	}
	frames, err := framesOf(now, found)
	if err != nil {
		return scope{}, err
	}
	covered := scope{frames: frames, files: []string{found.Path, workspace.StylesFile}, isOneFrame: isFrame(found)}
	if found.Element != "" {
		covered.element = found.Name + "/" + found.Element
	}
	return covered, nil
}

// A frame named like its board stands for all the frames of the board.
func isFrame(found target.Target) bool {
	return found.Frame != nil && found.Frame.ID != found.Name
}

func framesOf(now *workspace.Snapshot, found target.Target) ([]canvas.Frame, error) {
	if isFrame(found) {
		return []canvas.Frame{*found.Frame}, nil
	}
	c, err := now.Canvas()
	if err != nil {
		return nil, err
	}
	if frames := c.FramesOf(found.Name); len(frames) > 0 {
		return frames, nil
	}
	frame, err := now.Frame(found.Name)
	return []canvas.Frame{frame}, err
}

func everything(now *workspace.Snapshot) (scope, error) {
	covered := scope{files: []string{workspace.StylesFile}, flows: now.Names(workspace.Flows)}
	covered.files = append(covered.files, now.Paths("boards/")...)
	covered.files = append(covered.files, now.Paths("components/")...)
	c, err := now.Canvas()
	if err != nil {
		return covered, nil // canvas.json is reported as a file problem.
	}
	covered.frames = c.Frames()
	for _, name := range now.Names(workspace.Boards) {
		if len(c.FramesOf(name)) == 0 {
			frame, err := now.Frame(name)
			if err != nil {
				return scope{}, err
			}
			covered.frames = append(covered.frames, frame)
		}
	}
	return covered, nil
}

func (s *Service) look(ctx context.Context, now *workspace.Snapshot, frames []canvas.Frame) ([]Finding, error) {
	results, err := together(frames, func(frame canvas.Frame) ([]Finding, error) { return s.lookAt(ctx, now, frame) })
	var all []Finding
	for i, found := range results {
		for _, f := range found {
			f.Frames = []string{frames[i].ID}
			all = append(all, f)
		}
	}
	return all, err
}

func together[T, R any](items []T, do func(T) (R, error)) ([]R, error) {
	results := make([]R, len(items))
	failures := make([]error, len(items))
	turns := make(chan struct{}, parallel)
	var group sync.WaitGroup
	for i, item := range items {
		group.Go(func() {
			turns <- struct{}{}
			defer func() { <-turns }()
			results[i], failures[i] = do(item)
		})
	}
	group.Wait()
	return results, errors.Join(failures...)
}

func (s *Service) lookAt(ctx context.Context, now *workspace.Snapshot, frame canvas.Frame) ([]Finding, error) {
	doc, err := now.Build(frame)
	if broken := new(fault.Error); errors.As(err, &broken) {
		return []Finding{{Rule: broken.Code, Severity: SeverityError, Message: broken.Message, Fix: broken.Fix}}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("build %s: %w", frame.ID, err)
	}
	v := view{frame: frame, doc: doc}
	return s.checks.do(ctx, doc.Hash, func(ctx context.Context) ([]Finding, error) {
		return s.checkPage(ctx, v)
	})
}

func (s *Service) checkPage(ctx context.Context, v view) ([]Finding, error) {
	page, err := s.open(ctx, v, 1)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	var found []Finding
	if err := page.Evaluate(ctx, "window.oacInspect.check("+held(v.doc.Size)+")", &found); err != nil {
		return nil, fmt.Errorf("check %s: %w", v.frame.ID, err)
	}
	return append(found, scriptErrors(page.Problems())...), nil
}

// Failed requests are left out: the source checks report them with their file.
func scriptErrors(problems []string) []Finding {
	var found []Finding
	for _, problem := range problems {
		if !strings.HasPrefix(problem, "exception: ") && !strings.HasPrefix(problem, "console error: ") {
			continue
		}
		found = append(found, Finding{Rule: "script-error", Severity: SeverityError, Message: problem, Fix: "Fix the <script> of the board"})
	}
	return found
}

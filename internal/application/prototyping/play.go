package prototyping

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// PlayInput says what to play: a saved flow, or steps from a frame.
type PlayInput struct {
	Flow     string      `json:"flow" doc:"A saved flow. Without it, give start and steps"`
	Start    string      `json:"start" doc:"The frame or board where the steps begin"`
	Steps    []flow.Step `json:"steps" doc:"Each step is a note, one action or both: {tap|scroll|expect: element}, {type: element, text}, {press: key}, {go|expect: board}, {wait: ms}, {set: {key: value}}"`
	Size     string      `json:"size" doc:"The size to play at, such as phone, desktop or 390x844"`
	Pictures bool        `json:"pictures" doc:"Return a picture after every step that changed the screen"`
}

// PlayOutput says how it went.
type PlayOutput struct {
	Title string `json:"title"`
	OK    bool   `json:"ok"`
	// Steps are those that were done. When it failed, the last one is the one that did.
	Steps []StepResult `json:"steps"`
	Total int          `json:"total"`
	// Board is the board that was open at the end.
	Board string `json:"board"`
	// Problems are errors the pages reported on the way.
	Problems []string `json:"problems,omitempty"`
	// Watch is where a person can see it.
	Watch    string `json:"watch,omitempty"`
	pictures []ports.Picture
}

// StepResult is one step.
type StepResult struct {
	Step    string `json:"step"`
	Board   string `json:"board"`
	Failure string `json:"failure,omitempty"`
}

// Pictures are one per step, when they were asked for.
func (o PlayOutput) Pictures() []ports.Picture { return o.pictures }

// Text is the short form for an agent.
func (o PlayOutput) Text() string {
	var b strings.Builder
	if o.OK {
		fmt.Fprintf(&b, "%s: all %d steps work, ends on %s\n", o.Title, o.Total, o.Board)
	} else {
		last := o.Steps[len(o.Steps)-1]
		fmt.Fprintf(&b, "%s: step %d of %d fails: %s\n", o.Title, len(o.Steps), o.Total, last.Step)
		fmt.Fprintf(&b, "on %s: %s\n", last.Board, last.Failure)
	}
	for _, problem := range o.Problems {
		fmt.Fprintf(&b, "page error: %s\n", problem)
	}
	if o.Watch != "" {
		fmt.Fprintf(&b, "watch: %s\n", o.Watch)
	}
	return b.String()
}

// Play runs a flow in a real browser, as fast as it can, and says where it fails.
func (s *Service) Play(ctx context.Context, in PlayInput) (PlayOutput, error) {
	p, err := s.playableFor(in)
	if err != nil {
		return PlayOutput{}, err
	}
	select {
	case s.turn <- struct{}{}:
		defer func() { <-s.turn }()
	case <-ctx.Done():
		return PlayOutput{}, context.Cause(ctx)
	}
	run := &run{service: s, playable: p}
	defer run.close()
	if err := run.open(ctx, p.Start, p.Board, p.State); err != nil {
		return PlayOutput{}, err
	}
	out := PlayOutput{Title: p.Title, Total: len(p.Steps), OK: true}
	if in.Flow != "" {
		out.Watch = s.deps.PlayerURL(in.Flow)
	}
	for i := 0; i < len(p.Steps) && out.OK; i++ {
		result, err := run.step(ctx, p.Steps[i])
		if err != nil {
			return PlayOutput{}, err
		}
		out.Steps = append(out.Steps, result)
		out.OK = result.Failure == ""
		if in.Pictures {
			if err := out.photograph(ctx, run); err != nil {
				return PlayOutput{}, err
			}
		}
	}
	out.Board = run.top().board
	out.Problems = run.problems()
	return out, nil
}

func (o *PlayOutput) photograph(ctx context.Context, r *run) error {
	data, err := r.top().page.Screenshot(ctx, ports.Shot{Format: "png"})
	if err != nil {
		return fmt.Errorf("take a picture of step %d: %w", len(o.Steps), err)
	}
	name := fmt.Sprintf("%s-%d", o.Title, len(o.Steps))
	if n := len(o.pictures); n > 0 && bytes.Equal(o.pictures[n-1].Data, data) {
		return nil
	}
	o.pictures = append(o.pictures, ports.Picture{Name: name, MIME: "image/png", Data: data})
	return nil
}

func (s *Service) playableFor(in PlayInput) (*flow.Playable, error) {
	now := s.deps.Workspace.Snapshot()
	if in.Flow == "" {
		if in.Start == "" || len(in.Steps) == 0 {
			return nil, fault.New(fault.Invalid, "play.nothing", "there is nothing to play", "Give flow, or start and steps")
		}
		inline, err := validated(flow.Flow{Start: in.Start, Size: in.Size, Steps: in.Steps})
		if err != nil {
			return nil, err
		}
		return playable(now, in.Start, inline)
	}
	if in.Start != "" || len(in.Steps) > 0 {
		return nil, fault.New(fault.Invalid, "play.input", "a saved flow has its own start and steps",
			"Send flow alone, or start and steps without it")
	}
	saved, err := now.Flow(in.Flow)
	if err != nil {
		return nil, err
	}
	f := *saved
	f.Size = cmp.Or(in.Size, f.Size)
	return playable(now, in.Flow, &f)
}

// validated reads steps sent in a call as those of a flow file are read.
func validated(sent flow.Flow) (*flow.Flow, error) {
	data, err := json.Marshal(sent)
	if err != nil {
		return nil, fmt.Errorf("write the steps: %w", err)
	}
	return flow.Parse("steps", data)
}

// run is a flow being played: the screens that are open, the one in front last.
type run struct {
	service  *Service
	playable *flow.Playable
	screens  []*screen
	app      map[string]any
	found    []string
}

type screen struct {
	board string
	page  ports.Page
}

func (r *run) top() *screen { return r.screens[len(r.screens)-1] }

func (r *run) close() {
	for _, screen := range r.screens {
		if screen.page != nil {
			screen.page.Close()
		}
	}
}

func (r *run) problems() []string {
	for _, screen := range r.screens {
		r.keepProblems(screen)
	}
	slices.Sort(r.found)
	return slices.Compact(r.found)
}

func (r *run) keepProblems(s *screen) {
	if s.page != nil {
		r.found = append(r.found, s.page.Problems()...)
	}
}

// openScreens is how many pages a run keeps: the browser has few to share.
const openScreens = 2

// open shows a frame or board on top of the others.
func (r *run) open(ctx context.Context, target, board string, state map[string]any) error {
	page, err := r.load(ctx, target, state)
	if err != nil {
		return err
	}
	r.screens = append(r.screens, &screen{board: board, page: page})
	if hidden := len(r.screens) - 1 - openScreens; hidden >= 0 && r.screens[hidden].page != nil {
		r.keepProblems(r.screens[hidden])
		r.screens[hidden].page.Close()
		r.screens[hidden].page = nil
	}
	return r.shareApp(ctx)
}

func (r *run) load(ctx context.Context, target string, state map[string]any) (ports.Page, error) {
	p := r.playable
	page, err := r.service.deps.Browser.Open(ctx, ports.PageSpec{
		URL:   renderURL(r.service.deps.BaseURL(), target, p, state),
		Width: p.Width, Height: p.Height,
	})
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", target, err)
	}
	return page, nil
}

// back closes the screen in front. The first one stays.
func (r *run) back(ctx context.Context) error {
	if len(r.screens) == 1 {
		return nil
	}
	r.keepProblems(r.top())
	r.top().page.Close()
	r.screens = r.screens[:len(r.screens)-1]
	if r.top().page == nil {
		page, err := r.load(ctx, r.top().board, nil)
		if err != nil {
			return err
		}
		r.top().page = page
	}
	return r.shareApp(ctx)
}

// shareApp gives the screen in front the state that all boards share.
func (r *run) shareApp(ctx context.Context) error {
	if r.app == nil {
		return nil
	}
	call, err := javascript("__oac.setApp", r.app)
	if err != nil {
		return err
	}
	return r.top().page.Evaluate(ctx, call, nil)
}

// expectLimit is how long a board has to open.
const (
	expectLimit = 5 * time.Second
	poll        = 100
)

func (r *run) step(ctx context.Context, step flow.Step) (StepResult, error) {
	kind, target := step.Action()
	result := StepResult{Step: strings.TrimSpace(kind + " " + target), Board: r.top().board}
	var err error
	switch _, isBoard := r.playable.Boards[target]; {
	case kind == "":
		result.Step = "note"
	case kind == "go" && !isBoard:
		result.Failure = r.missingBoard(target)
	case kind == "go":
		err = r.open(ctx, target, target, nil)
	case kind == "set" && r.refused(step) != "":
		result.Failure = r.refused(step)
	case kind == "expect" && isBoard:
		result.Failure, err = r.expectBoard(ctx, target)
	default:
		result.Failure, err = r.perform(ctx, step)
	}
	return result, err
}

// expectBoard gives timers of the board in front time to open another one.
func (r *run) expectBoard(ctx context.Context, board string) (string, error) {
	for waited := time.Duration(0); r.top().board != board; waited += poll * time.Millisecond {
		if waited >= expectLimit {
			return fmt.Sprintf("expected the board %q, but %q is open", board, r.top().board), nil
		}
		if failure, err := r.perform(ctx, flow.Step{Wait: poll}); err != nil || failure != "" {
			return failure, err
		}
	}
	return "", nil
}

// answer is what the runtime of a board says about a step.
type answer struct {
	Failure string  `json:"failure"`
	Events  []event `json:"events"`
}

// event is something a board asks for.
type event struct {
	Type    string         `json:"type"`
	Board   string         `json:"board"`
	Values  map[string]any `json:"values"`
	Message string         `json:"message"`
}

// perform does a step on the board in front, and then what it asks for.
func (r *run) perform(ctx context.Context, step flow.Step) (string, error) {
	call, err := javascript("__oac.perform", step)
	if err != nil {
		return "", err
	}
	var said answer
	if err := r.top().page.Evaluate(ctx, call, &said); err != nil {
		return "", fmt.Errorf("do a step on %s: %w", r.top().board, err)
	}
	failures := []string{said.Failure}
	for _, event := range said.Events {
		failure, err := r.obey(ctx, event)
		if err != nil {
			return "", err
		}
		failures = append(failures, failure)
	}
	return cmp.Or(failures...), nil
}

func (r *run) obey(ctx context.Context, e event) (string, error) {
	switch e.Type {
	case "go":
		if _, ok := r.playable.Boards[e.Board]; !ok {
			return r.missingBoard(e.Board), nil
		}
		return "", r.open(ctx, e.Board, e.Board, nil)
	case "back":
		return "", r.back(ctx)
	case "app":
		r.app = e.Values
	case "error":
		return e.Message, nil
	}
	return "", nil
}

func (r *run) missingBoard(name string) string {
	return r.service.deps.Workspace.Snapshot().Missing(workspace.Boards, name).Error()
}

// refused says why the board in front cannot be set as a step says, empty when it can.
func (r *run) refused(step flow.Step) string {
	now := r.service.deps.Workspace.Snapshot()
	b, err := now.Board(r.top().board)
	if err != nil {
		return err.Error()
	}
	app, err := now.App()
	if err != nil {
		return err.Error()
	}
	var messages []string
	for _, refused := range b.Refused(step.Set, app) {
		messages = append(messages, refused.Message+". "+refused.Fix)
	}
	return strings.Join(messages, "; ")
}

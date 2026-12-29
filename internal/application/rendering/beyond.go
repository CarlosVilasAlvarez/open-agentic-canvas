package rendering

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering/trial"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// sighting is a problem and the widths at which it shows.
type sighting struct {
	Finding
	widths []int
}

// try looks at a board in the state and the widths of a trial.
func (s *Service) try(ctx context.Context, now *workspace.Snapshot, t trial.Trial) ([]Finding, error) {
	doc, err := now.Build(t.Frame)
	if broken := new(fault.Error); errors.As(err, &broken) {
		return nil, nil // Told by its frames.
	}
	if err != nil {
		return nil, fmt.Errorf("build %s: %w", t.Frame.ID, err)
	}
	seen, err := s.trials.do(ctx, fmt.Sprintf("%s %+v", doc.Hash, t.Reach), func(ctx context.Context) ([]Finding, error) {
		return s.sweep(ctx, view{frame: t.Frame, doc: doc}, t.Reach)
	})
	if err != nil {
		return nil, fmt.Errorf("try the widths of %s: %w", t.Frame.ID, err)
	}
	found := slices.Clone(seen) // What is kept does not change.
	for i := range found {
		found[i].Frames, found[i].State = []string{t.Owner()}, t.Unseen
	}
	return found, nil
}

// sweep checks one page that changes size.
func (s *Service) sweep(ctx context.Context, v view, reach trial.Reach) ([]Finding, error) {
	page, err := s.open(ctx, v, 1)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	var breakpoints []int
	if err := page.Evaluate(ctx, "window.oacInspect.breakpoints()", &breakpoints); err != nil {
		return nil, fmt.Errorf("read the breakpoints: %w", err)
	}
	all := sightings{at: map[string]int{}}
	for _, width := range reach.Widths(breakpoints) {
		found, err := checkAt(ctx, page, v.doc.Size.At(width))
		if err != nil {
			return nil, fmt.Errorf("check at %d px: %w", width, err)
		}
		all.add(width, found)
	}
	return append(all.told(reach), scriptErrors(page.Problems())...), nil
}

func checkAt(ctx context.Context, page ports.Page, size canvas.Size) (found []Finding, err error) {
	if err := page.Resize(ctx, size.Width, viewport(size)); err != nil {
		return nil, fmt.Errorf("resize: %w", err)
	}
	err = page.Evaluate(ctx, "window.oacInspect.checkResized("+held(size)+")", &found)
	return found, err
}

// held tells the inspect bundle how a design of a size is used.
func held(size canvas.Size) string {
	return fmt.Sprintf("{ touch: %t, paper: %t, monitor: %t }",
		size.Width < trial.TouchWidth, size.Medium() == canvas.Paper, size.Width == trial.LargeMonitor)
}

// sightings joins the same problem seen at several widths.
type sightings struct {
	list []sighting
	at   map[string]int
}

func (all *sightings) add(width int, found []Finding) {
	for _, f := range found {
		place := trial.Place(f.Rule, f.ID)
		i, known := all.at[place]
		if !known {
			i = len(all.list)
			all.at[place] = i
			all.list = append(all.list, sighting{Finding: f})
		}
		all.list[i].widths = append(all.list[i].widths, width)
	}
}

// told says where each problem shows. What fails only on devices that the canvas does not show is
// a warning.
func (all *sightings) told(reach trial.Reach) []Finding {
	var findings []Finding
	for _, one := range all.list {
		f := one.Finding
		if !reach.IsShown(one.widths) {
			f.Severity = SeverityWarning
		}
		if f.Rule != "too-wide" { // Its message says the width.
			f.Message = reach.Where(one.widths) + f.Message
		}
		findings = append(findings, f)
	}
	return findings
}

// withNew adds what the trials found that is not known yet. What a frame or an earlier state
// already shows is told there.
func withNew(findings []Finding, tried [][]Finding) []Finding {
	known := map[string]bool{}
	for _, f := range findings {
		known[trial.Place(f.Rule, f.ID)] = true
	}
	for _, f := range slices.Concat(tried...) {
		if place := trial.Place(f.Rule, f.ID); !known[place] {
			known[place] = true
			findings = append(findings, f)
		}
	}
	return findings
}

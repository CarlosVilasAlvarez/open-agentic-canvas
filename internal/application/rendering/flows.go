package rendering

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// places are the boards, the frames and the element names a flow can point at.
type places struct {
	boards, frames []string
	elements       []string
	// partial is set when a board cannot be built, so that its elements are not known.
	partial bool
}

func placesOf(now *workspace.Snapshot) places {
	p := places{boards: now.Names(workspace.Boards)}
	if c, err := now.Canvas(); err == nil {
		for _, f := range c.Frames() {
			p.frames = append(p.frames, f.ID)
		}
	}
	kit, err := now.Kit()
	if err != nil {
		return p
	}
	for _, name := range p.boards {
		found := addresses(now, name, kit)
		p.partial = p.partial || len(found) == 0
		p.elements = append(p.elements, found...)
	}
	return p
}

// has says whether an element of some board is called this: by its whole name or its end.
func (p places) has(name string) bool {
	name = board.Bare(name)
	return p.partial || slices.ContainsFunc(p.elements, func(address string) bool {
		return strings.HasSuffix(board.Bare(address), "/"+name)
	})
}

// missing says what a step points at that does not exist, empty when nothing is.
func (p places) missing(step flow.Step) string {
	kind, name := step.Action()
	switch kind {
	case "go":
		if !slices.Contains(p.boards, name) {
			return fmt.Sprintf("goes to %q, which is not a board", name)
		}
	case "expect":
		if !slices.Contains(p.boards, name) && !p.has(name) {
			return fmt.Sprintf("expects %q, which is no board and no element", name)
		}
	case "tap", "type", "scroll":
		if !p.has(name) {
			return fmt.Sprintf("%s %q, which is on no board", kind, name)
		}
	}
	return ""
}

func flowTargets(now *workspace.Snapshot, flows []string) []Finding {
	if len(flows) == 0 {
		return nil
	}
	known := placesOf(now)
	var found []Finding
	for _, name := range flows {
		f, err := now.Flow(name)
		if err != nil {
			continue // Told as a file problem.
		}
		report := func(message string) {
			found = append(found, Finding{
				Rule: "flow-target", Severity: SeverityError, File: workspace.Flows.Path(name), Message: message,
				Fix: "Use a board, frame or element name: outline <board> lists them",
			})
		}
		if !slices.Contains(known.boards, f.Start) && !slices.Contains(known.frames, f.Start) {
			report(fmt.Sprintf("starts at %q, which is no frame or board", f.Start))
		}
		for i, step := range f.Steps {
			if message := known.missing(step); message != "" {
				report(fmt.Sprintf("step %d %s", i+1, message))
			}
		}
	}
	return found
}

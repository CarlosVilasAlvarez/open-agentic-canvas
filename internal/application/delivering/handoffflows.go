package delivering

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// stepWords says a step the way a tester would.
var stepWords = map[string]string{
	"tap": "tap %s", "type": "type into %s", "press": "press %s", "scroll": "scroll to %s",
	"expect": "expect %s", "go": "open %s", "wait": "wait %sms",
}

func words(step flow.Step) string {
	kind, target := step.Action()
	var text string
	switch kind {
	case "":
		return step.Note
	case "set":
		text = "set " + compact(step.Set)
	default:
		text = fmt.Sprintf(stepWords[kind], target)
	}
	if step.Text != "" {
		text += fmt.Sprintf(" %q", step.Text)
	}
	if step.Note != "" {
		text += " (" + step.Note + ")"
	}
	return text
}

// flows writes the flows that touch these screens as acceptance tests.
func (w *Spec) flows(screens []Screen) {
	touched := func(name string) bool {
		return slices.ContainsFunc(screens, func(s Screen) bool {
			return s.board == name || slices.ContainsFunc(s.frames, func(f canvas.Frame) bool { return f.ID == name })
		})
	}
	started := false
	for _, name := range w.now.Names(workspace.Flows) {
		f, err := w.now.Flow(name)
		if err != nil || !touched(f.Start) && !slices.ContainsFunc(f.Steps, func(s flow.Step) bool { return touched(s.Go) || touched(s.Expect) }) {
			continue
		}
		if !started {
			w.line("\n## Acceptance tests")
			started = true
		}
		var steps []string
		for i, step := range f.Steps {
			steps = append(steps, fmt.Sprintf("%d. %s", i+1, words(step)))
		}
		w.line("%s (starts on %s): %s", name, f.Start, strings.Join(steps, "  "))
	}
}

package editing

import (
	"context"
	"fmt"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// Output says what an operation did.
type Output struct {
	Rev     int      `json:"rev"`
	Changed []string `json:"changed"`
	// Frames, ChangedFrames and RemovedFrames are frame ids.
	Frames        []string `json:"frames,omitempty"`
	ChangedFrames []string `json:"changedFrames,omitempty"`
	RemovedFrames []string `json:"removedFrames,omitempty"`
	// Elements are the addresses of the elements that were inserted.
	Elements []string `json:"elements,omitempty"`
	// Notes say what was not done as sent.
	Notes    []string            `json:"notes,omitempty"`
	Problems []workspace.Problem `json:"problems,omitempty"`
}

// listed is how many entries of one list the text shows.
const listed = 12

// Text is the compact answer for an agent.
func (o Output) Text() string {
	var b strings.Builder
	if len(o.Changed) == 0 {
		fmt.Fprintf(&b, "rev %d: nothing changed", o.Rev)
	} else {
		fmt.Fprintf(&b, "rev %d: %s", o.Rev, short(o.Changed))
	}
	for _, line := range []struct {
		label  string
		values []string
	}{
		{"new frames", o.Frames}, {"changed frames", o.ChangedFrames},
		{"removed frames", o.RemovedFrames}, {"new elements", o.Elements},
	} {
		if len(line.values) > 0 {
			fmt.Fprintf(&b, "\n%s: %s", line.label, short(line.values))
		}
	}
	for _, note := range o.Notes {
		b.WriteString("\nnote: " + note)
	}
	for _, p := range o.Problems {
		b.WriteString("\nproblem: " + p.Message)
		if p.Fix != "" {
			b.WriteString(". " + p.Fix)
		}
	}
	return b.String()
}

func short(values []string) string {
	if len(values) <= listed {
		return strings.Join(values, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(values[:listed], ", "), len(values)-listed)
}

func output(result workspace.Result) Output {
	return Output{Rev: result.Rev, Changed: result.Changed, Problems: result.Problems}
}

func (s *Service) commit(ctx context.Context, action, summary string, changes []workspace.Change) (Output, error) {
	result, err := s.workspace.Commit(ctx, workspace.Commit{Action: action, Summary: summary, Changes: changes})
	if err != nil {
		return Output{}, err
	}
	return output(result), nil
}

func count(n int, thing string) string {
	if n == 1 {
		return "1 " + thing
	}
	return fmt.Sprintf("%d %ss", n, thing)
}

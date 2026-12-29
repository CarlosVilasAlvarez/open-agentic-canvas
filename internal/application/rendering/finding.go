package rendering

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering/trial"
)

// The two weights of a problem.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

const (
	reportLines = 40
	// statesNamed is how many of the states without a frame the report names.
	statesNamed = 5
)

// Finding is one problem a person would notice.
type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"`
	// ID is the address of the element, empty for a problem of a file.
	ID      string `json:"id,omitempty"`
	Message string `json:"message"`
	Fix     string `json:"fix,omitempty"`
	// Frames are where the browser saw it, File where the source has it.
	Frames []string `json:"frames,omitempty"`
	File   string   `json:"file,omitempty"`
	// State is the one the board was in, when no frame shows it.
	State string `json:"state,omitempty"`
}

func (f Finding) group() string {
	where := strings.Join(f.Frames, ", ")
	if f.State != "" {
		where += " with " + f.State + ", which no frame shows"
	}
	return cmp.Or(where, f.File)
}

// merge joins the same problem seen in several frames.
func merge(findings []Finding) []Finding {
	at := map[string]int{}
	var merged []Finding
	for _, f := range findings {
		key := f.Rule + "\x00" + f.ID + "\x00" + f.Message + "\x00" + f.File + "\x00" + f.State
		i, seen := at[key]
		if !seen {
			at[key] = len(merged)
			f.Frames = slices.Clone(f.Frames)
			merged = append(merged, f)
			continue
		}
		merged[i].Frames = append(merged[i].Frames, f.Frames...)
	}
	return merged
}

// CheckOutput is the problems found.
type CheckOutput struct {
	Frames   int       `json:"frames"`
	Errors   int       `json:"errors"`
	Warnings int       `json:"warnings"`
	Problems []Finding `json:"problems"`
	// Widths are the narrowest and the widest that the boards were tried at, States those tried that
	// no frame shows.
	Widths []int    `json:"widths,omitempty"`
	States []string `json:"states,omitempty"`
}

// report orders problems by group, errors first, and counts them.
func report(frames int, findings []Finding) CheckOutput {
	out := CheckOutput{Frames: frames, Problems: merge(findings)}
	slices.SortStableFunc(out.Problems, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Severity, b.Severity), strings.Compare(a.group(), b.group()))
	})
	for _, f := range out.Problems {
		if f.Severity == SeverityError {
			out.Errors++
		} else {
			out.Warnings++
		}
	}
	if out.Problems == nil {
		out.Problems = []Finding{}
	}
	return out
}

// with says what was tried beyond the frames.
func (o CheckOutput) with(plan []trial.Trial) CheckOutput {
	for _, t := range plan {
		if !t.Reach.IsFixed() {
			o.Widths = []int{t.Reach.From, max(t.Reach.To, slices.Max(append(o.Widths, 0)))}
		}
		if t.Unseen != "" {
			o.States = append(o.States, t.Name())
		}
	}
	return o
}

func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

func (f Finding) line() string {
	subject := ""
	if f.ID != "" {
		subject = " " + f.ID
	}
	mark := "warn"
	if f.Severity == SeverityError {
		mark = "error"
	}
	line := fmt.Sprintf("  %s %s%s: %s", mark, f.Rule, subject, f.Message)
	if f.Fix != "" {
		line += " → " + f.Fix
	}
	return line
}

// beyond says what was looked at that the canvas does not show.
func (o CheckOutput) beyond() string {
	said := ""
	if len(o.Widths) > 0 {
		said = fmt.Sprintf(", from %d to %d px wide", o.Widths[0], o.Widths[1])
	}
	if len(o.States) > 0 {
		said += fmt.Sprintf(", and %s that no frame shows: %s", count(len(o.States), "state"), strings.Join(o.States[:min(len(o.States), statesNamed)], "; "))
	}
	if len(o.States) > statesNamed {
		said += "…"
	}
	return said
}

// Text groups the problems by where they are, errors first, in at most 40 lines.
func (o CheckOutput) Text() string {
	if len(o.Problems) == 0 {
		return fmt.Sprintf("no problems in %s%s\n", count(o.Frames, "frame"), o.beyond())
	}
	lines := []string{count(o.Errors, "error") + ", " + count(o.Warnings, "warning") + " in " + count(o.Frames, "frame") + o.beyond()}
	var order []string
	groups := map[string][]Finding{}
	for _, f := range o.Problems {
		if _, seen := groups[f.group()]; !seen {
			order = append(order, f.group())
		}
		groups[f.group()] = append(groups[f.group()], f)
	}
	shown := 0
	for _, group := range order {
		if len(lines)+2 > reportLines-1 {
			break
		}
		lines = append(lines, group)
		for _, f := range groups[group][:min(len(groups[group]), reportLines-1-len(lines))] {
			lines = append(lines, f.line())
			shown++
		}
	}
	if rest := len(o.Problems) - shown; rest > 0 {
		lines = append(lines, fmt.Sprintf("… %d more", rest))
	}
	return strings.Join(lines, "\n") + "\n"
}

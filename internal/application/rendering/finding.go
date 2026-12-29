package rendering

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// The two weights of a problem.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

const reportLines = 40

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
}

func (f Finding) group() string { return cmp.Or(strings.Join(f.Frames, ", "), f.File) }

// merge joins the same problem seen in several frames.
func merge(findings []Finding) []Finding {
	at := map[string]int{}
	var merged []Finding
	for _, f := range findings {
		key := f.Rule + "\x00" + f.ID + "\x00" + f.Message + "\x00" + f.File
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

// Text groups the problems by where they are, errors first, in at most 40 lines.
func (o CheckOutput) Text() string {
	if len(o.Problems) == 0 {
		return fmt.Sprintf("no problems in %s\n", count(o.Frames, "frame"))
	}
	lines := []string{count(o.Errors, "error") + ", " + count(o.Warnings, "warning")}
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

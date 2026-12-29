package editing

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// replace changes the raw text of the file.
func (d *draft) replace(c Change) error {
	find, with := c.Find, *c.Replace
	// Lines are sent as they are read, without what a Windows editor ends them with.
	if strings.Contains(d.src, "\r\n") && !strings.Contains(find, "\r") {
		find, with = strings.ReplaceAll(find, "\n", "\r\n"), strings.ReplaceAll(with, "\n", "\r\n")
	}
	var found []int
	for from := 0; ; {
		at := strings.Index(d.src[from:], find)
		if at < 0 {
			break
		}
		found = append(found, from+at)
		from += at + len(find)
	}
	switch {
	case len(found) == 0:
		return d.notFound(find)
	case len(found) > 1 && !c.All:
		return d.ambiguous(find, found)
	}
	// Only the part that differs is edited, so elements around it keep their marks.
	head, tail := difference(find, with)
	edits := make([]markup.Edit, len(found))
	for i, at := range found {
		edits[i] = markup.Edit{Start: at + head, End: at + len(find) - tail, Text: with[head : len(with)-tail]}
	}
	return d.change(edits...)
}

// difference returns how many bytes two texts share at the start and at the end.
func difference(a, b string) (head, tail int) {
	for head < min(len(a), len(b)) && a[head] == b[head] {
		head++
	}
	for tail < min(len(a), len(b))-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	return head, tail
}

func (d *draft) notFound(find string) error {
	missing := fault.Newf(fault.NotFound, codeNotFound, "%q is not in %s", find, d.target.Path)
	wanted, _, _ := strings.Cut(strings.TrimSpace(find), "\n")
	var lines []string
	for line := range strings.SplitSeq(d.src, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return missing.WithFix("The file is empty: write it whole")
	}
	return missing.WithFix("Copy it exactly, spaces included. The closest line is: %s", closestLine(wanted, lines))
}

// closestLine returns the line that shares the longest run of characters with the wanted text.
func closestLine(wanted string, lines []string) string {
	return slices.MaxFunc(lines, func(a, b string) int {
		return cmp.Compare(common(wanted, a), common(wanted, b))
	})
}

// common is the length of the longest run of bytes that two texts share.
func common(a, b string) int {
	longest := 0
	row := make([]int, len(b)+1)
	for i := range len(a) {
		for j := len(b); j > 0; j-- {
			if a[i] != b[j-1] {
				row[j] = 0
				continue
			}
			row[j] = row[j-1] + 1
			longest = max(longest, row[j])
		}
	}
	return longest
}

func (d *draft) ambiguous(find string, found []int) error {
	lines := make([]string, len(found))
	for i, at := range found {
		lines[i] = strconv.Itoa(strings.Count(d.src[:at], "\n") + 1)
	}
	return fault.Newf(fault.Conflict, codeAmbiguous, "%q occurs %d times in %s, on lines %s",
		find, len(found), d.target.Path, strings.Join(lines, ", ")).
		WithFix(`Send more of the text around it, or "all": true`)
}

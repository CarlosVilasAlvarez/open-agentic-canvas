// Package textdiff compares two texts line by line.
package textdiff

import (
	"fmt"
	"slices"
	"strings"
)

const (
	context = 3
	// maxDistance bounds the time and memory of the search. Texts further apart are shown as one
	// whole replacement of what differs, which is as readable.
	maxDistance = 2000
)

type op byte

const (
	equal   op = ' '
	removal op = '-'
	insert  op = '+'
)

type line struct {
	op   op
	text string
}

// Unified is the unified diff of two texts with three lines of context, empty when they are equal.
func Unified(name, before, after string) string {
	if before == after {
		return ""
	}
	w := writer{lines: diff(splitLines(before), splitLines(after))}
	w.out.WriteString("--- " + name + "\n+++ " + name + "\n")
	w.hunks()
	return w.out.String()
}

// splitLines keeps each line's newline, so that a missing final one is a difference.
func splitLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// common counts the lines two texts start with alike.
func common(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// diff trims what both texts share at their ends and compares the middle.
func diff(a, b []string) []line {
	prefix := common(a, b)
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}
	lines := appendLines(nil, equal, a[:prefix])
	lines = append(lines, myers(a[prefix:len(a)-suffix], b[prefix:len(b)-suffix])...)
	return appendLines(lines, equal, a[len(a)-suffix:])
}

func appendLines(lines []line, o op, texts []string) []line {
	for _, text := range texts {
		lines = append(lines, line{o, text})
	}
	return lines
}

func myers(a, b []string) []line {
	if len(a) > 0 && len(b) > 0 {
		if trace := explore(a, b); trace != nil {
			return backtrack(a, b, trace)
		}
	}
	return appendLines(appendLines(nil, removal, a), insert, b)
}

// comesDown tells, for Myers' algorithm, whether the best path to diagonal k at distance d
// arrives by an insertion. v holds the furthest x reached on each diagonal k = x - y.
func comesDown(v []int, center, k, d int) bool {
	return k == -d || k != d && v[center+k-1] < v[center+k+1]
}

// explore follows paths of growing edit distance until one reaches the end. trace[d] holds the
// diagonals -d..d as they stood before step d; it is nil when the texts are too far apart.
func explore(a, b []string) (trace [][]int) {
	limit := min(len(a)+len(b), maxDistance)
	v := make([]int, 2*limit+3)
	center := limit + 1
	for d := 0; d <= limit; d++ {
		trace = append(trace, slices.Clone(v[center-d:center+d+1]))
		for k := -d; k <= d; k += 2 {
			x := v[center+k-1] + 1
			if comesDown(v, center, k, d) {
				x = v[center+k+1]
			}
			x += common(a[min(x, len(a)):], b[min(x-k, len(b)):])
			v[center+k] = x
			if x >= len(a) && x-k >= len(b) {
				return trace
			}
		}
	}
	return nil
}

// backtrack walks the trace from the end to the start and returns the lines in order.
func backtrack(a, b []string, trace [][]int) []line {
	var lines []line
	x, k := len(a), len(a)-len(b)
	for d := len(trace) - 1; d > 0; d-- {
		v := trace[d]
		// An edit leads from diagonal previous to k, and equal lines follow it from after to x.
		var previous, after int
		var edit line
		if comesDown(v, d, k, d) {
			previous = k + 1
			after = v[previous+d]
			edit = line{insert, b[after-previous]}
		} else {
			previous = k - 1
			after = v[previous+d] + 1
			edit = line{removal, a[after-1]}
		}
		lines = append(appendLines(lines, equal, reversed(a[after:x])), edit)
		x, k = v[previous+d], previous
	}
	lines = appendLines(lines, equal, reversed(a[:x]))
	slices.Reverse(lines)
	return lines
}

func reversed(texts []string) []string {
	out := slices.Clone(texts)
	slices.Reverse(out)
	return out
}

type writer struct {
	lines []line
	out   strings.Builder
	// oldLine and newLine count the lines of each text before the next one to be written.
	oldLine, newLine int
}

// hunks writes each group of changes that are close enough to share their context.
func (w *writer) hunks() {
	done := 0
	for first := w.nextChange(0); first < len(w.lines); {
		last := first
		next := w.nextChange(first + 1)
		for next < len(w.lines) && next-last-1 <= 2*context {
			last, next = next, w.nextChange(next+1)
		}
		start, end := max(done, first-context), min(len(w.lines), last+context+1)
		w.skip(w.lines[done:start])
		w.hunk(w.lines[start:end])
		done, first = end, next
	}
}

func (w *writer) nextChange(from int) int {
	for from < len(w.lines) && w.lines[from].op == equal {
		from++
	}
	return from
}

func (w *writer) skip(lines []line) {
	w.oldLine += len(lines)
	w.newLine += len(lines)
}

func (w *writer) hunk(lines []line) {
	olds, news := count(lines)
	fmt.Fprintf(&w.out, "@@ -%s +%s @@\n", span(w.oldLine, olds), span(w.newLine, news))
	for _, l := range lines {
		w.line(l)
	}
	w.oldLine += olds
	w.newLine += news
}

// count says how many lines of each text the lines cover.
func count(lines []line) (olds, news int) {
	for _, l := range lines {
		if l.op != insert {
			olds++
		}
		if l.op != removal {
			news++
		}
	}
	return olds, news
}

func (w *writer) line(l line) {
	w.out.WriteByte(byte(l.op))
	w.out.WriteString(l.text)
	if !strings.HasSuffix(l.text, "\n") {
		w.out.WriteString("\n\\ No newline at end of file\n")
	}
}

// span writes a hunk range as GNU diff does, given the lines that come before it.
func span(before, count int) string {
	switch count {
	case 0:
		return fmt.Sprintf("%d,0", before)
	case 1:
		return fmt.Sprintf("%d", before+1)
	}
	return fmt.Sprintf("%d,%d", before+1, count)
}

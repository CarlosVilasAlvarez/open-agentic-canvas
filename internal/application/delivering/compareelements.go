package delivering

import (
	"fmt"
	"slices"
	"strings"
)

// keys are the ways two elements can be the same one, best first.
var keys = []func(Seen) string{
	func(e Seen) string { return lastPart(e.OID) },
	func(e Seen) string { return e.TestID },
	func(e Seen) string { return e.ID },
	func(e Seen) string { return e.Text },
}

func lastPart(oid string) string {
	return oid[strings.LastIndexByte(oid, '/')+1:]
}

// matcher finds the elements of the other side by each key, when only one has it.
type matcher []map[string][]Seen

func newMatcher(elements []Seen) matcher {
	m := make(matcher, len(keys))
	for i, key := range keys {
		m[i] = map[string][]Seen{}
		for _, e := range elements {
			for _, value := range []string{key(e), otherName(e, i)} {
				if value != "" && !slices.ContainsFunc(m[i][value], func(o Seen) bool { return o == e }) {
					m[i][value] = append(m[i][value], e)
				}
			}
		}
	}
	return m
}

// otherName lets the name of a design element match the test id or id of the built one.
func otherName(e Seen, key int) string {
	if key == 0 {
		return firstOf(e.TestID, e.ID)
	}
	return ""
}

func firstOf(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// pairs matches each element with its counterpart, by the best key first. A counterpart is taken
// once, so that the label inside a button is not matched with the button that has its text.
func (m matcher) pairs(elements []Seen) map[int]Seen {
	pairs, taken := map[int]Seen{}, map[Seen]bool{}
	for k, key := range keys {
		for i, e := range elements {
			found := m[k][key(e)]
			if _, matched := pairs[i]; matched || len(found) != 1 || taken[found[0]] {
				continue
			}
			pairs[i], taken[found[0]] = found[0], true
		}
	}
	return pairs
}

// tolerance is how far a position or size may be off without being worth telling.
const tolerance = 2

func off(a, b int) bool { return a-b > tolerance || b-a > tolerance }

// changesBetween says what differs in one element.
func changesBetween(a, b Seen) []string {
	var changes []string
	if off(a.Box.X, b.Box.X) || off(a.Box.Y, b.Box.Y) {
		changes = append(changes, fmt.Sprintf("moved %+d,%+d", b.Box.X-a.Box.X, b.Box.Y-a.Box.Y))
	}
	if off(a.Box.W, b.Box.W) || off(a.Box.H, b.Box.H) {
		changes = append(changes, fmt.Sprintf("size %dx%d, should be %dx%d", b.Box.W, b.Box.H, a.Box.W, a.Box.H))
	}
	for _, p := range [][3]string{{"color", a.Color, b.Color}, {"background", a.Background, b.Background}, {"font", a.Font, b.Font}} {
		if p[1] != p[2] {
			changes = append(changes, fmt.Sprintf("%s %s, should be %s", p[0], p[2], p[1]))
		}
	}
	if a.Text != "" && b.Text != "" && a.Text != b.Text {
		changes = append(changes, fmt.Sprintf("text %q, should be %q", clip(b.Text, 40), clip(a.Text, 40)))
	}
	return changes
}

const changeLimit = 20

// elementChanges compares the elements that both sides have.
func elementChanges(target, other []Seen) []string {
	if len(other) == 0 {
		return nil
	}
	pairs := newMatcher(other).pairs(target)
	var lines []string
	for i, e := range target {
		if match, ok := pairs[i]; ok {
			if changes := changesBetween(e, match); len(changes) > 0 {
				lines = append(lines, "- "+elementName(e)+": "+strings.Join(changes, "; "))
			}
		}
	}
	if len(lines) > changeLimit {
		lines = append(lines[:changeLimit], fmt.Sprintf("... and %d more elements", len(lines)-changeLimit))
	}
	return lines
}

package markup

import (
	"cmp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// Edit replaces source[Start:End] with Text.
type Edit struct {
	Start, End int
	Text       string
}

// Apply makes all the edits, given in any order, against the offsets of the original source.
// Inserts at the same offset keep the given order.
func Apply(source string, edits []Edit) (string, error) {
	sorted := slices.Clone(edits)
	slices.SortStableFunc(sorted, func(a, b Edit) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	var b strings.Builder
	done := 0
	for _, e := range sorted {
		if e.Start < 0 || e.End < e.Start || e.End > len(source) {
			return "", fault.Newf(fault.Invalid, codeEditRange,
				"an edit covers bytes %d to %d of a source of %d", e.Start, e.End, len(source))
		}
		if e.Start < done {
			return "", fault.New(fault.Conflict, codeOverlappingEdits,
				"two edits change the same part of the source", "Send them as one edit, or one at a time")
		}
		b.WriteString(source[done:e.Start])
		b.WriteString(e.Text)
		done = e.End
	}
	b.WriteString(source[done:])
	return b.String(), nil
}

// sourceAttr returns an attribute that is written in the source.
func (n *Node) sourceAttr(name string) (Attr, bool) {
	i := n.attrIndex(name)
	if i < 0 || n.Attrs[i].End == 0 {
		return Attr{}, false
	}
	return n.Attrs[i], true
}

// AttrEdit is the edit that sets an attribute of a parsed element in the source. An existing
// attribute keeps its place; a new one goes at the end of the open tag.
func AttrEdit(d *Document, n *Node, name, value string) Edit {
	written := name + `="` + EscapeAttr(value) + `"`
	if a, ok := n.sourceAttr(name); ok {
		return Edit{Start: a.Start, End: a.End, Text: written}
	}
	at := n.OpenEnd - 1
	if d.Source[at-1] == '/' {
		at--
	}
	for isSpace(d.Source[at-1]) {
		at--
	}
	return Edit{Start: at, End: at, Text: " " + written}
}

// RemoveAttrEdit is the edit that removes an attribute and the whitespace before it. It reports
// false when the source does not have the attribute.
func RemoveAttrEdit(d *Document, n *Node, name string) (Edit, bool) {
	a, ok := n.sourceAttr(name)
	if !ok {
		return Edit{}, false
	}
	start := a.Start
	for isSpace(d.Source[start-1]) {
		start--
	}
	return Edit{Start: start, End: a.End}, true
}

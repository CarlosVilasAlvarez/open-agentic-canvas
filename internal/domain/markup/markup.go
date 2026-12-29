// Package markup reads the strict HTML fragments that boards and components are written in,
// keeping the source position of everything so that an edit can touch only what it changes.
package markup

import (
	"iter"
	"slices"
	"strings"
	"unicode/utf8"
)

type Kind int

const (
	Element Kind = iota
	Text
	Comment
)

type Attr struct {
	Name string
	// Value is entity-decoded.
	Value string
	// Bare marks an attribute written without a value.
	Bare bool
	// Byte offsets in the source; both zero when the attribute was added to the tree.
	Start, End int
}

type Node struct {
	Kind  Kind
	Tag   string
	Attrs []Attr
	// Decoded, raw inside script and style; for a comment, its content.
	Text     string
	Parent   *Node
	Children []*Node
	// Tags are [Start,OpenEnd) and [CloseStart,End); void and self-closed have OpenEnd == CloseStart == End.
	Start, OpenEnd, CloseStart, End int
}

type Document struct {
	Path, Source string
	Children     []*Node
	lines        []int
}

func (d *Document) Elements() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		walk(d.Children, yield)
	}
}

func (n *Node) Elements() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		walk([]*Node{n}, yield)
	}
}

func walk(nodes []*Node, yield func(*Node) bool) bool {
	for _, n := range nodes {
		if n.Kind == Element && !yield(n) {
			return false
		}
		if !walk(n.Children, yield) {
			return false
		}
	}
	return true
}

func (n *Node) attrIndex(name string) int {
	return slices.IndexFunc(n.Attrs, func(a Attr) bool { return a.Name == name })
}

func (n *Node) Attr(name string) (string, bool) {
	if i := n.attrIndex(name); i >= 0 {
		return n.Attrs[i].Value, true
	}
	return "", false
}

func (n *Node) HasAttr(name string) bool { return n.attrIndex(name) >= 0 }

// SetAttr changes the tree only, not the source.
func (n *Node) SetAttr(name, value string) {
	if i := n.attrIndex(name); i >= 0 {
		n.Attrs[i].Value, n.Attrs[i].Bare = value, false
		return
	}
	n.Attrs = append(n.Attrs, Attr{Name: name, Value: value})
}

func (n *Node) RemoveAttr(name string) {
	if i := n.attrIndex(name); i >= 0 {
		n.Attrs = slices.Delete(n.Attrs, i, i+1)
	}
}

func (n *Node) InnerText() string {
	var b strings.Builder
	n.writeText(&b)
	return strings.Join(strings.Fields(b.String()), " ")
}

func (n *Node) writeText(b *strings.Builder) {
	switch {
	case n.Kind == Text:
		b.WriteString(n.Text)
		return
	case n.Kind == Comment || isRawText(n.Tag):
		return
	}
	separates := blockElements[n.Tag] || n.Tag == "br" || n.Tag == "td" || n.Tag == "th" || n.Tag == "tr"
	if separates {
		b.WriteByte(' ')
	}
	for _, child := range n.Children {
		child.writeText(b)
	}
	if separates {
		b.WriteByte(' ')
	}
}

func (n *Node) Clone() *Node {
	clone := *n
	clone.Parent = nil
	clone.Attrs = slices.Clone(n.Attrs)
	clone.Children = nil
	for _, child := range n.Children {
		c := child.Clone()
		c.Parent = &clone
		clone.Children = append(clone.Children, c)
	}
	return &clone
}

// Position returns a 1-based line and column, the column counted in runes.
func (d *Document) Position(offset int) (line, column int) {
	offset = max(0, min(offset, len(d.Source)))
	lines := d.lines
	if lines == nil {
		lines = lineStarts(d.Source)
	}
	line, found := slices.BinarySearch(lines, offset)
	if found {
		line++
	}
	return line, utf8.RuneCountInString(d.Source[lines[line-1]:offset]) + 1
}

func lineStarts(source string) []int {
	starts := []int{0}
	for i := 0; i < len(source); i++ {
		if source[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

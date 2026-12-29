// Package markup reads the strict HTML fragments that boards and components are written in,
// keeping the source position of everything so that an edit can touch only what it changes.
package markup

import (
	"iter"
	"slices"
	"strings"
	"unicode/utf8"
)

// Kind is what a Node is.
type Kind int

// The kinds of node.
const (
	Element Kind = iota
	Text
	Comment
)

// Attr is one attribute of an element.
type Attr struct {
	Name string
	// Value is entity-decoded.
	Value string
	// Bare marks an attribute written without a value.
	Bare bool
	// Start and End are the byte offsets of the whole attribute in the source, both zero when the
	// attribute was added to the tree.
	Start, End int
}

// Node is an element, a run of text or a comment.
type Node struct {
	Kind  Kind
	Tag   string
	Attrs []Attr
	// Text is the decoded text of a Text node (raw inside script and style) or the content of a
	// comment.
	Text     string
	Parent   *Node
	Children []*Node
	// An element's open tag is [Start,OpenEnd) and its close tag [CloseStart,End). Void and
	// self-closed elements have OpenEnd == CloseStart == End. Text and comments use Start and End.
	Start, OpenEnd, CloseStart, End int
}

// Document is a parsed fragment.
type Document struct {
	Path, Source string
	Children     []*Node
	lines        []int
}

// Elements yields every element in document order.
func (d *Document) Elements() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		walk(d.Children, yield)
	}
}

// Elements yields the node itself, when it is an element, and then its descendants.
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

// Attr returns the value of an attribute and whether the element has it.
func (n *Node) Attr(name string) (string, bool) {
	if i := n.attrIndex(name); i >= 0 {
		return n.Attrs[i].Value, true
	}
	return "", false
}

// SetAttr adds or replaces an attribute in the tree; the source is not touched.
func (n *Node) SetAttr(name, value string) {
	if i := n.attrIndex(name); i >= 0 {
		n.Attrs[i].Value, n.Attrs[i].Bare = value, false
		return
	}
	n.Attrs = append(n.Attrs, Attr{Name: name, Value: value})
}

// RemoveAttr removes an attribute from the tree; the source is not touched.
func (n *Node) RemoveAttr(name string) {
	if i := n.attrIndex(name); i >= 0 {
		n.Attrs = slices.Delete(n.Attrs, i, i+1)
	}
}

// InnerText is the visible text under the node with whitespace collapsed. Scripts, styles and
// comments are left out; block elements and line breaks separate words.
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

// Clone copies the node and everything under it. The copy has no parent.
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

// Position turns a byte offset into a line and a column, both starting at 1, the column counted in
// runes.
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

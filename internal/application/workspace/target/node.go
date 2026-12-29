package target

import (
	"strings"
	"unicode"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	codeNoElement   = "element.missing"
	codeInComponent = "element.in_component"
)

// Source is a parsed board or component: a document whose elements have names.
type Source interface {
	Element(name string) (*markup.Node, bool)
	NameOf(node *markup.Node) string
	Names() []string
}

// File returns the parsed board or component of the target and its document.
func (t Target) File(s *workspace.Snapshot) (Source, *markup.Document, error) {
	switch t.Kind {
	case workspace.Boards:
		b, err := s.Board(t.Name)
		if err != nil {
			return nil, nil, err
		}
		return b, b.Doc, nil
	case workspace.Components:
		c, err := s.Component(t.Name)
		if err != nil {
			return nil, nil, err
		}
		return c, c.Doc, nil
	}
	return nil, nil, fault.Newf(fault.Invalid, codeNoElement, "%s has no elements", t.Path).
		WithFix("Only boards and components have elements")
}

// Node returns the element the target names, and its document. A target without an element part
// gives the document and a nil node.
func (t Target) Node(s *workspace.Snapshot) (*markup.Document, *markup.Node, error) {
	source, doc, err := t.File(s)
	if err != nil || t.Element == "" {
		return doc, nil, err
	}
	node, err := t.find(s, source, t.Element)
	return doc, node, err
}

// Find returns an element of the file by what follows the file in its address.
func (t Target) Find(s *workspace.Snapshot, element string) (*markup.Node, error) {
	source, _, err := t.File(s)
	if err != nil {
		return nil, err
	}
	return t.find(s, source, element)
}

func (t Target) find(s *workspace.Snapshot, source Source, element string) (*markup.Node, error) {
	parts := strings.Split(element, "/")
	for i := range parts {
		parts[i] = withoutRepeat(parts[i])
	}
	node, ok := source.Element(parts[0])
	if ok && len(parts) == 1 {
		return node, nil
	}
	if ok {
		if _, instance := board.IsComponent(node); instance {
			return nil, t.insideComponent(s, node, parts)
		}
	}
	missing := fault.Newf(fault.NotFound, codeNoElement, "there is no element %q in %s", element, t.Path)
	return nil, suggest(missing, parts[0], source.Names(), "The file has no elements")
}

// withoutRepeat removes the positions that the running board adds: "row:0" is written as "row".
func withoutRepeat(name string) string {
	head, position, ok := strings.Cut(name, ":")
	if ok && position != "" && strings.IndexFunc(position, func(r rune) bool { return r != ':' && !unicode.IsDigit(r) }) < 0 {
		return head
	}
	return name
}

// insideComponent explains that an address goes into an instance, and where that element is
// written: the file of the innermost component on the way.
func (t Target) insideComponent(s *workspace.Snapshot, instance *markup.Node, parts []string) error {
	name, _ := board.IsComponent(instance)
	last := 1
	for ; last < len(parts)-1; last++ {
		c, err := s.Component(name)
		if err != nil {
			break
		}
		node, ok := c.Element(parts[last])
		if !ok {
			break
		}
		inner, ok := board.IsComponent(node)
		if !ok {
			break
		}
		name = inner
	}
	inside := componentPrefix + name + "/" + parts[len(parts)-1]
	written := t.Name
	if t.Kind == workspace.Components {
		written = componentPrefix + t.Name
	}
	return fault.Newf(fault.Invalid, codeInComponent, "%s/%s is inside a component, not written in %s", written, strings.Join(parts, "/"), t.Path).
		WithFix("Edit %s (changes every use) or pass props on %s/%s", inside, written, parts[0])
}

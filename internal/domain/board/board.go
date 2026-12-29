// Package board reads boards and components and builds the HTML document that shows a board.
package board

import (
	"encoding/json"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	codeState       = "board.state"
	codeDuplicateID = "board.duplicate_id"
	codeName        = "board.id"
	codeEmpty       = "board.empty"
)

const componentPrefix = "c-"

type source struct {
	Name     string
	Doc      *markup.Document
	Content  []*markup.Node
	CSS      string
	scripts  []*markup.Node
	names    map[*markup.Node]string
	byName   map[string]*markup.Node
	numbered map[string]int
}

type Board struct {
	source
	State map[string]any
	Links []Link
}

type Link struct {
	Element string `json:"element"`
	Board   string `json:"board"`
	// Empty when the design leaves it to the player.
	Transition string `json:"transition,omitempty"`
}

func Parse(name, path, text string) (*Board, error) {
	src, data, err := parseSource(name, path, text, "data-state")
	if err != nil {
		return nil, err
	}
	b := &Board{source: *src, State: data}
	if len(b.Content) == 0 {
		return nil, fault.Newf(fault.Invalid, codeEmpty, "%s has no elements", path).
			WithFix("Add one, such as <main>...</main>")
	}
	if err := checkState(path, data); err != nil {
		return nil, err
	}
	b.Links, err = check(src)
	return b, err
}

func (s *source) Element(name string) (*markup.Node, bool) {
	node, ok := s.byName[name]
	return node, ok
}

func (s *source) NameOf(node *markup.Node) string { return s.names[node] }

func (s *source) Names() []string {
	var names []string
	for node := range s.elements() {
		names = append(names, s.names[node])
	}
	return names
}

func (s *source) elements() func(yield func(*markup.Node) bool) {
	return func(yield func(*markup.Node) bool) {
		for _, root := range s.Content {
			for node := range root.Elements() {
				if !yield(node) {
					return
				}
			}
		}
	}
}

func IsComponent(node *markup.Node) (name string, ok bool) {
	if node.Kind != markup.Element {
		return "", false
	}
	return strings.CutPrefix(node.Tag, componentPrefix)
}

func parseSource(name, path, text, dataAttr string) (*source, map[string]any, error) {
	doc, err := markup.Parse(path, text)
	if err != nil {
		return nil, nil, err
	}
	s := &source{Name: name, Doc: doc}
	data := map[string]any{}
	for _, node := range doc.Children {
		switch {
		case node.Kind == markup.Comment, node.Kind == markup.Text && strings.TrimSpace(node.Text) == "":
		case node.Tag == "style":
			s.CSS += rawText(node)
		case node.Tag == "script" && hasAttr(node, dataAttr):
			if err := json.Unmarshal([]byte(rawText(node)), &data); err != nil {
				return nil, nil, s.fault(node, codeState, "%s is not a JSON object: %s", dataAttr, err)
			}
		case node.Tag == "script":
			s.scripts = append(s.scripts, node)
		default:
			s.Content = append(s.Content, node)
		}
	}
	return s, data, s.nameElements()
}

func (s *source) fault(node *markup.Node, code, format string, args ...any) *fault.Error {
	line, column := s.Doc.Position(node.Start)
	return fault.Newf(fault.Invalid, code, "%s:%d:%d: "+format, append([]any{s.Doc.Path, line, column}, args...)...)
}

func rawText(node *markup.Node) string {
	var b strings.Builder
	for _, child := range node.Children {
		b.WriteString(child.Text)
	}
	return b.String()
}

func hasAttr(node *markup.Node, name string) bool {
	_, ok := node.Attr(name)
	return ok
}

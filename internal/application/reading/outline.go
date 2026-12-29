package reading

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	textShown = 40
	// alike is how many siblings of one shape are written before they are collapsed.
	alike = 3
)

// OutlineInput says which tree to show.
type OutlineInput struct {
	Target string `json:"target" required:"true" doc:"Board, component or element (cart, c-button, cart/summary)"`
	Depth  int    `json:"depth,omitempty" doc:"How many levels below the target to show (default all)"`
}

// Line is one element, or a note that siblings like the one before were left out.
type Line struct {
	Depth     int               `json:"depth"`
	Name      string            `json:"name,omitempty"`
	Tag       string            `json:"tag,omitempty"`
	Component string            `json:"component,omitempty"`
	Text      string            `json:"text,omitempty"`
	If        string            `json:"if,omitempty"`
	Each      string            `json:"each,omitempty"`
	Model     string            `json:"model,omitempty"`
	On        map[string]string `json:"on,omitempty"`
	// More counts the siblings shaped like the one before, which are not listed.
	More int    `json:"more,omitempty"`
	Like string `json:"like,omitempty"`
}

// OutlineOutput is the tree.
type OutlineOutput struct {
	Path  string `json:"path"`
	Lines []Line `json:"lines"`
}

// file is a parsed board or component.
type file struct {
	source  target.Source
	content []*markup.Node
}

func fileOf(now *workspace.Snapshot, found target.Target) (file, error) {
	switch found.Kind {
	case workspace.Boards:
		b, err := now.Board(found.Name)
		if err != nil {
			return file{}, err
		}
		return file{b, b.Content}, nil
	case workspace.Components:
		c, err := now.Component(found.Name)
		if err != nil {
			return file{}, err
		}
		return file{c, c.Content}, nil
	}
	return file{}, fault.Newf(fault.Invalid, "outline.target", "%s has no elements", found.Path).
		WithFix("Send a board or a component, or read %s", found.Path)
}

// Outline shows the elements of a board or component.
func (s *Service) Outline(_ context.Context, in OutlineInput) (OutlineOutput, error) {
	now := s.deps.Workspace.Snapshot()
	found, err := target.Resolve(now, in.Target)
	if err != nil {
		return OutlineOutput{}, err
	}
	parsed, err := fileOf(now, found)
	if err != nil {
		return OutlineOutput{}, err
	}
	roots := parsed.content
	if found.Element != "" {
		node, err := found.Find(now, found.Element)
		if err != nil {
			return OutlineOutput{}, err
		}
		roots = []*markup.Node{node}
	}
	outliner := outliner{source: parsed.source, depth: in.Depth}
	outliner.siblings(roots, 0)
	return OutlineOutput{Path: found.Path, Lines: outliner.lines}, nil
}

type outliner struct {
	source target.Source
	depth  int
	lines  []Line
}

func elements(nodes []*markup.Node) []*markup.Node {
	return slices.DeleteFunc(slices.Clone(nodes), func(n *markup.Node) bool { return n.Kind != markup.Element })
}

// shape is what makes siblings interchangeable: tags and classes all the way down.
func shape(node *markup.Node) string {
	class, _ := node.Attr("class")
	var b strings.Builder
	b.WriteString(node.Tag + "." + class + "(")
	for _, child := range elements(node.Children) {
		b.WriteString(shape(child))
	}
	b.WriteString(")")
	return b.String()
}

// runLength counts the elements at the start that have the shape of the first.
func runLength(nodes []*markup.Node) int {
	run := 1
	for run < len(nodes) && shape(nodes[run]) == shape(nodes[0]) {
		run++
	}
	return run
}

func (o *outliner) siblings(nodes []*markup.Node, depth int) {
	rest := elements(nodes)
	for len(rest) > 0 {
		run := runLength(rest)
		if run <= alike {
			run = 1
		}
		o.element(rest[0], depth)
		if run > 1 {
			o.lines = append(o.lines, Line{Depth: depth, More: run - 1, Like: o.source.NameOf(rest[0])})
		}
		rest = rest[run:]
	}
}

func (o *outliner) element(node *markup.Node, depth int) {
	line := o.describe(node)
	line.Depth = depth
	o.lines = append(o.lines, line)
	if o.depth <= 0 || depth < o.depth {
		o.siblings(node.Children, depth+1)
	}
}

// ownText is what the element itself says, without what its children say.
func ownText(node *markup.Node) string {
	var b strings.Builder
	for _, child := range node.Children {
		if child.Kind == markup.Text {
			b.WriteString(child.Text + " ")
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// saying are the attributes that hold what an element without text says.
var saying = []string{"label", "title", "alt", "aria-label", "placeholder"}

func says(node *markup.Node) string {
	if text := ownText(node); text != "" {
		return text
	}
	for _, name := range saying {
		if value, _ := node.Attr(name); value != "" {
			return value
		}
	}
	return ""
}

func (o *outliner) describe(node *markup.Node) Line {
	line := Line{Name: o.source.NameOf(node), Tag: node.Tag, Text: short(says(node), textShown)}
	line.Component, _ = board.IsComponent(node)
	line.If, _ = node.Attr("data-if")
	line.Each, _ = node.Attr("data-each")
	line.Model, _ = node.Attr("data-model")
	for _, attr := range node.Attrs {
		event, ok := strings.CutPrefix(attr.Name, "data-on-")
		if attr.Name == "href" && strings.HasPrefix(attr.Value, "board:") {
			event, ok = "href", true
		}
		if !ok {
			continue
		}
		if line.On == nil {
			line.On = map[string]string{}
		}
		line.On[event] = attr.Value
	}
	return line
}

func (l Line) text() string {
	indent := strings.Repeat("  ", l.Depth)
	if l.More > 0 {
		return fmt.Sprintf("%s… %d more like %s", indent, l.More, l.Like)
	}
	parts := []string{indent + l.Name, l.Tag}
	if l.Text != "" {
		parts[1] += " " + strconv.Quote(l.Text)
	}
	for _, binding := range [][2]string{{"if", l.If}, {"each", l.Each}, {"model", l.Model}} {
		if binding[1] != "" {
			parts = append(parts, "["+binding[0]+" "+binding[1]+"]")
		}
	}
	for _, event := range slices.Sorted(maps.Keys(l.On)) {
		parts = append(parts, "["+event+" "+short(l.On[event], textShown+20)+"]")
	}
	return strings.Join(parts, "  ")
}

// Text is one line per element.
func (o OutlineOutput) Text() string {
	var b strings.Builder
	for _, line := range o.Lines {
		b.WriteString(line.text() + "\n")
	}
	return b.String()
}

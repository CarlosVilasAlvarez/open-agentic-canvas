package rendering

import (
	"context"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

// InspectInput says what to measure.
type InspectInput struct {
	Target string         `json:"target" required:"true" doc:"Frame, board or element (cart, cart-error/pay)"`
	Size   string         `json:"size,omitempty" doc:"Show at this size instead: phone, desktop, 390xauto..."`
	Theme  string         `json:"theme,omitempty" doc:"A theme of tokens.json"`
	State  map[string]any `json:"state,omitempty" doc:"Values of the board's state to show"`
	Depth  int            `json:"depth,omitempty" doc:"How many levels below the target to show (default all)"`
}

// Style is a computed value and the token it matches.
type Style struct {
	Value string `json:"v"`
	Token string `json:"token,omitempty"`
}

// Node is a measured element with its styles named by tokens.
type Node struct {
	ID        string           `json:"id"`
	Depth     int              `json:"depth"`
	Tag       string           `json:"tag"`
	Component string           `json:"component,omitempty"`
	Role      string           `json:"role,omitempty"`
	Name      string           `json:"name,omitempty"`
	Text      string           `json:"text,omitempty"`
	Box       ports.Rect       `json:"box"`
	Hidden    bool             `json:"hidden,omitempty"`
	Styles    map[string]Style `json:"styles,omitempty"`
	// TextStyle is the text style of tokens.json that sets the font.
	TextStyle string `json:"textStyle,omitempty"`
	Lines     int    `json:"lines,omitempty"`
}

// InspectOutput is the measured tree.
type InspectOutput struct {
	Frame      string      `json:"frame"`
	Width      int         `json:"width"`
	Height     int         `json:"height"`
	Elements   []Node      `json:"elements"`
	Media      []string    `json:"media,omitempty"`
	Animations []Animation `json:"animations,omitempty"`
}

// Inspect measures a frame or an element of it.
func (s *Service) Inspect(ctx context.Context, in InspectInput) (InspectOutput, error) {
	defer s.demand.begin()()
	now := s.deps.Workspace.Snapshot()
	v, err := s.view(now, in.Target, overrides{in.Size, in.Theme, in.State})
	if err != nil {
		return InspectOutput{}, err
	}
	measured, err := s.measure(ctx, v)
	if err != nil {
		return InspectOutput{}, err
	}
	set, err := now.Tokens()
	if err != nil {
		return InspectOutput{}, err
	}
	media, err := mediaQueries(now, v.doc)
	if err != nil {
		return InspectOutput{}, err
	}
	levels := levelsUnder(measured.Elements, v.element)
	out := InspectOutput{Frame: v.frame.ID, Width: int(measured.Width), Height: int(measured.Height), Media: media}
	namer := namer{set: set, themed: v.frame.Theme != ""}
	for i, level := range levels {
		if level >= 0 && (in.Depth <= 0 || level <= in.Depth) {
			out.Elements = append(out.Elements, namer.node(measured.Elements[i], level))
		}
	}
	out.Animations = animationsOf(measured.Animations, out.Elements)
	return out, nil
}

// levelsUnder says how far below the element asked for each element is, -1 for those outside it.
// Positions added by repeats do not have to be written.
func levelsUnder(elements []Element, address string) []int {
	exact := slices.ContainsFunc(elements, func(e Element) bool { return e.ID == address })
	levels := make([]int, len(elements))
	for i, element := range elements {
		asked := element.ID == address || !exact && board.Bare(element.ID) == board.Bare(address)
		switch {
		case element.Parent >= 0 && levels[element.Parent] >= 0:
			levels[i] = levels[element.Parent] + 1
		case address == "" && element.Parent < 0, address != "" && asked:
			levels[i] = 0
		default:
			levels[i] = -1
		}
	}
	return levels
}

func animationsOf(animations []Animation, nodes []Node) []Animation {
	shown := map[string]bool{}
	for _, n := range nodes {
		shown[n.ID] = true
	}
	var found []Animation
	for _, animation := range animations {
		if shown[animation.ID] {
			found = append(found, animation)
		}
	}
	return found
}

// mediaQueries lists the queries of the styles the board is shown with.
func mediaQueries(now *workspace.Snapshot, doc *workspace.Document) ([]string, error) {
	source, err := now.Board(doc.Frame.Board)
	if err != nil {
		return nil, err
	}
	kit, err := now.Kit()
	if err != nil {
		return nil, err
	}
	css := []string{source.CSS, kit.Styles}
	for _, name := range doc.Components {
		css = append(css, kit.Components[name].CSS)
	}
	return stylesheet.MediaQueries(strings.Join(css, "\n")), nil
}

// namer writes the styles of an element with the names of the tokens they come from.
type namer struct {
	set    *tokens.Set
	themed bool
}

func (n namer) node(e Element, depth int) Node {
	node := Node{
		ID: e.ID, Depth: depth, Tag: e.Tag, Component: e.Component, Role: e.Role, Name: e.Name, Text: e.Text,
		Box: e.Box, Hidden: !e.Visible, Lines: e.Lines, TextStyle: n.textStyle(e),
	}
	for property, value := range e.Styles {
		if node.Styles == nil {
			node.Styles = map[string]Style{}
		}
		node.Styles[property] = Style{Value: value, Token: n.token(property, e)}
	}
	return node
}

// textStyle finds the text style by the class or the variable the element uses.
func (n namer) textStyle(e Element) string {
	used := slices.Clone(e.Classes)
	for _, variables := range e.Vars {
		used = append(used, variables...)
	}
	for _, style := range n.set.TextStyles() {
		if slices.Contains(used, "text-"+style.Name) {
			return style.Name
		}
	}
	return ""
}

// parted are the properties whose value holds several values that are named one by one.
var parted = []string{"padding", "margin", "gap", "border-radius"}

// token names a value: each part of a spacing, the color of a border, or the value itself.
func (n namer) token(property string, e Element) string {
	value := e.Styles[property]
	switch {
	case slices.Contains(parted, property):
		return n.parts(property, e)
	case strings.HasPrefix(property, "border"):
		at := strings.Index(value, "rgb")
		if at < 0 {
			return ""
		}
		return n.whole(property, value[at:], e.Vars[property])
	}
	return n.whole(property, value, e.Vars[property])
}

// parts names each value of a property that holds several, empty when none has a name.
func (n namer) parts(property string, e Element) string {
	parts := strings.Fields(e.Styles[property])
	named := false
	for i, part := range parts {
		if match := n.match(property, part, e.Vars[property]); match != "" {
			parts[i], named = match, true
		}
	}
	if !named {
		return ""
	}
	return strings.Join(parts, " ")
}

// whole names a value that cannot be compared, such as a shadow or a themed color, by the only
// variable that sets it.
func (n namer) whole(property, value string, used []string) string {
	if match := n.match(property, value, used); match != "" {
		return match
	}
	comparable := !n.themed && property != "box-shadow" && property != "font-family"
	if len(used) != 1 || comparable {
		return ""
	}
	if slices.ContainsFunc(n.set.All(), func(t tokens.Token) bool { return t.Name == used[0] }) {
		return used[0]
	}
	return ""
}

// match prefers the token whose variable the styles really use.
func (n namer) match(property, value string, used []string) string {
	matches := n.set.Match(property, value)
	for _, name := range matches {
		if slices.Contains(used, name) {
			return name
		}
	}
	if len(matches) == 0 {
		return ""
	}
	return matches[0]
}

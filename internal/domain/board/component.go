package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/expr"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

const (
	codeRoot        = "component.root"
	codeUnknownProp = "component.unknown_prop"
	codePropValue   = "component.prop_value"
)

type Component struct {
	source
	Props map[string]Prop
	// The unnamed slot is the empty string.
	Slots []string
}

type Prop struct {
	Default any   `json:"default"`
	Values  []any `json:"values,omitempty"`
}

func ParseComponent(name, path, text string) (*Component, error) {
	src, data, err := parseSource(name, path, text, "data-props")
	if err != nil {
		return nil, err
	}
	if len(src.Content) != 1 || src.Content[0].Kind != markup.Element {
		return nil, fault.Newf(fault.Invalid, codeRoot, "%s must have exactly one root element", path).
			WithFix("Wrap its content in one element")
	}
	if len(src.scripts) > 0 {
		return nil, src.fault(src.scripts[0], "component.script", "a component cannot have scripts").
			WithFix("Use data-on-<event> and data-if, or move the script to the board")
	}
	c := &Component{source: *src, Props: map[string]Prop{}}
	for prop, declared := range data {
		c.Props[prop] = readProp(declared)
	}
	for node := range src.elements() {
		if node.Tag == "slot" {
			name, _ := node.Attr("name")
			c.Slots = append(c.Slots, name)
		}
	}
	_, err = check(src)
	return c, err
}

func readProp(declared any) Prop {
	object, ok := declared.(map[string]any)
	if !ok {
		return Prop{Default: declared}
	}
	value, ok := object["default"]
	if !ok {
		return Prop{Default: declared}
	}
	values, _ := object["values"].([]any)
	return Prop{Default: value, Values: values}
}

// value is known now, or live: the source of an expression for the running board.
type value struct {
	known any
	live  string
}

func goesToRoot(name string) bool {
	return name == "class" || name == "style" || strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-")
}

func (c *Component) propValues(instance *markup.Node) (map[string]value, error) {
	values := map[string]value{}
	for name, prop := range c.Props {
		values[name] = value{known: prop.Default}
	}
	for _, attr := range instance.Attrs {
		if goesToRoot(attr.Name) || attr.Name == "slot" {
			continue
		}
		name, ok := c.propNamed(attr.Name)
		if !ok {
			return nil, fault.Newf(fault.Invalid, codeUnknownProp, "<%s> has no prop %q", instance.Tag, attr.Name).
				WithFix("Its props are %s. class, style, data-* and aria-* also work", c.propList())
		}
		var err error
		if values[name], err = c.Props[name].read(attr); err != nil {
			return nil, fault.Newf(fault.Invalid, codePropValue, "<%s %s>: %s", instance.Tag, attr.Name, err)
		}
	}
	return values, nil
}

// HTML ignores case in attribute names: prop onSale is written on-sale or onsale.
func (c *Component) propNamed(attribute string) (string, bool) {
	flat := func(name string) string { return strings.ToLower(strings.ReplaceAll(name, "-", "")) }
	for name := range c.Props {
		if flat(name) == flat(attribute) {
			return name, true
		}
	}
	return "", false
}

func (c *Component) propList() string {
	if len(c.Props) == 0 {
		return "none"
	}
	return strings.Join(slices.Sorted(maps.Keys(c.Props)), ", ")
}

func (p Prop) read(attr markup.Attr) (value, error) {
	if live, ok, err := liveSource(attr.Value); ok || err != nil {
		return value{live: live}, err
	}
	known, err := p.convert(attr)
	if err != nil {
		return value{}, err
	}
	if len(p.Values) > 0 && !slices.ContainsFunc(p.Values, func(v any) bool { return expr.Format(v) == expr.Format(known) }) {
		return value{}, fault.Newf(fault.Invalid, codePropValue, "%q is not one of %s", attr.Value, list(p.Values))
	}
	return value{known: known}, nil
}

func (p Prop) convert(attr markup.Attr) (any, error) {
	switch p.Default.(type) {
	case string:
		return attr.Value, nil
	case bool:
		return attr.Bare || attr.Value != "false" && attr.Value != "", nil
	case nil:
		if attr.Bare {
			return true, nil
		}
	}
	var parsed any
	if err := json.Unmarshal([]byte(attr.Value), &parsed); err != nil {
		if p.Default == nil {
			return attr.Value, nil
		}
		return nil, fault.Newf(fault.Invalid, codePropValue, "%q is not JSON of the type of %s", attr.Value, list([]any{p.Default}))
	}
	return parsed, nil
}

func list(values []any) string {
	texts := make([]string, len(values))
	for i, v := range values {
		text, err := json.Marshal(v)
		if err != nil {
			text = fmt.Append(nil, v)
		}
		texts[i] = string(text)
	}
	return strings.Join(texts, ", ")
}

func liveSource(text string) (string, bool, error) {
	if !strings.Contains(text, "{{") {
		return "", false, nil
	}
	segments, err := expr.Holes(text)
	if err != nil {
		return "", true, err
	}
	if len(segments) == 1 {
		return segments[0].Expr.Source(), true, nil
	}
	parts := []string{"''"}
	for _, segment := range segments {
		part, _ := expr.Literal(segment.Text)
		if segment.Expr != nil {
			part = "(" + segment.Expr.Source() + ")"
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, " + "), true, nil
}

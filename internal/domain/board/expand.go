package board

import (
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/expr"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	// AddressAttr carries the address of every element of a built document.
	AddressAttr = "data-oid"
	// componentAttr names the components an element is the root of; their styles hang from it.
	componentAttr = "data-c"

	codeMissing  = "component.missing"
	codeSlot     = "component.no_slot"
	codeCircular = "component.circular"
	codeTooLarge = "component.too_large"
)

// Far beyond any design: they stop components that multiply each other. Only what components
// make counts, since a file written by hand is as large as it was sent.
const (
	maxExpandedElements = 50_000
	maxExpandedBytes    = 8 << 20
)

// expander turns instances into the elements of their components.
type expander struct {
	components map[string]*Component
	// used are the components seen, in order.
	used []string
	// open are the components being expanded, to notice one inside itself.
	open []string
	// elements and bytes are what the components have made so far.
	elements, bytes int
}

func (x *expander) nodes(nodes []*markup.Node, in *scope) ([]*markup.Node, error) {
	var built []*markup.Node
	for _, node := range nodes {
		made, err := x.node(node, in)
		if err != nil {
			return nil, err
		}
		built = append(built, made...)
		if err := x.charge(made); err != nil {
			return nil, err
		}
	}
	return built, nil
}

func (x *expander) node(node *markup.Node, in *scope) ([]*markup.Node, error) {
	switch {
	case node.Kind == markup.Text:
		return []*markup.Node{{Kind: markup.Text, Text: in.fill(node.Text)}}, nil
	case node.Kind == markup.Comment:
		return nil, nil
	case node.Tag == "slot":
		return x.slot(node, in)
	case hasAttr(node, eachAttr):
		return x.repeated(node, in)
	}
	return x.conditional(node, in)
}

// slot puts the children of the instance, or the default content, in place of <slot>.
func (x *expander) slot(node *markup.Node, in *scope) ([]*markup.Node, error) {
	name, _ := node.Attr("name")
	if children, ok := in.slots[name]; ok {
		return children, x.chargeInside(children)
	}
	return x.nodes(node.Children, in)
}

// repeated builds an element once per entry when the list is known, and leaves the repeat to the
// browser when it is not.
func (x *expander) repeated(node *markup.Node, in *scope) ([]*markup.Node, error) {
	source, _ := node.Attr(eachAttr)
	each, err := parseRepeat(source)
	if err != nil {
		return nil, in.src.within(node, eachAttr, err)
	}
	if !in.isKnown(each.list) || len(each.list.Names()) == 0 {
		built, err := x.conditional(node, in.without(each.item, each.index))
		for _, root := range built {
			names := each.item
			if each.index != "" {
				names += ", " + each.index
			}
			root.SetAttr(eachAttr, names+" in "+in.rewrite(each.list.Source()))
		}
		return built, err
	}
	var built []*markup.Node
	entries, _ := each.list.Eval(in.lookup).([]any)
	for i, entry := range entries {
		names := map[string]value{each.item: {known: entry}}
		if each.index != "" {
			names[each.index] = value{known: float64(i)}
		}
		made, err := x.conditional(node, in.with(names, ":"+expr.Format(float64(i))))
		if err != nil {
			return nil, err
		}
		built = append(built, made...)
	}
	return built, nil
}

// conditional leaves out an element whose condition is known to be false, and leaves a condition
// that is not known to the browser.
func (x *expander) conditional(node *markup.Node, in *scope) ([]*markup.Node, error) {
	source, ok := node.Attr(ifAttr)
	if !ok {
		return x.element(node, in)
	}
	condition, err := expr.Parse(source)
	if err != nil {
		return nil, in.src.within(node, ifAttr, err)
	}
	isKnown := in.isKnown(condition) && len(condition.Names()) > 0
	if isKnown && !expr.Truthy(condition.Eval(in.lookup)) {
		return nil, nil
	}
	built, err := x.element(node, in)
	if !isKnown {
		addCondition(built, in.rewrite(source))
	}
	return built, err
}

func addCondition(built []*markup.Node, condition string) {
	for _, root := range built {
		own, has := root.Attr(ifAttr)
		root.SetAttr(ifAttr, mergeAttr(ifAttr, own, condition, has))
	}
}

// element builds an element, or the component behind an instance.
func (x *expander) element(node *markup.Node, in *scope) ([]*markup.Node, error) {
	built := &markup.Node{Kind: markup.Element, Tag: node.Tag, Attrs: in.attrs(node)}
	built.SetAttr(AddressAttr, in.address(in.src.names[node]))
	if _, ok := IsComponent(node); ok {
		return x.instance(node, built, in)
	}
	children, err := x.nodes(node.Children, in)
	built.Children = children
	return []*markup.Node{built}, err
}

// charge counts what is made inside components, each node without its children.
func (x *expander) charge(made []*markup.Node) error {
	if len(x.open) == 0 {
		return nil
	}
	for _, node := range made {
		if node.Kind == markup.Element {
			x.elements++
		}
		x.bytes += len(node.Text)
		for _, attr := range node.Attrs {
			x.bytes += len(attr.Name) + len(attr.Value)
		}
	}
	if x.elements <= maxExpandedElements && x.bytes <= maxExpandedBytes {
		return nil
	}
	return fault.Newf(fault.Invalid, codeTooLarge, "the components expand to more than %d elements or %d bytes: %s",
		maxExpandedElements, maxExpandedBytes, strings.Join(x.open, " > ")).
		WithFix("Use fewer instances or <slot> elements inside these components")
}

// chargeInside counts what a slot shows again below the nodes it hands over.
func (x *expander) chargeInside(nodes []*markup.Node) error {
	for _, node := range nodes {
		if err := x.charge(node.Children); err != nil {
			return err
		}
		if err := x.chargeInside(node.Children); err != nil {
			return err
		}
	}
	return nil
}

// attrs fills in the attributes of an element, except those the expander reads itself.
func (s *scope) attrs(node *markup.Node) []markup.Attr {
	var attrs []markup.Attr
	for _, attr := range node.Attrs {
		switch {
		case attr.Name == idAttr || attr.Name == ifAttr || attr.Name == eachAttr:
			continue
		case strings.HasPrefix(attr.Name, eventAttr):
			attrs = append(attrs, markup.Attr{Name: attr.Name, Value: s.actions(attr.Value)})
			continue
		case attr.Bare:
			attrs = append(attrs, markup.Attr{Name: attr.Name, Bare: true})
			continue
		}
		if text, keep := s.fillAttr(attr.Value); keep {
			attrs = append(attrs, markup.Attr{Name: attr.Name, Value: text})
		}
	}
	return attrs
}

// actions puts props into the actions of an event, written as {{prop}} or by name.
func (s *scope) actions(source string) string {
	return expr.SubstituteActions(s.fill(source), s.replacement)
}

// instance builds the component behind an instance whose attributes are already filled in.
func (x *expander) instance(node, filled *markup.Node, in *scope) ([]*markup.Node, error) {
	name, _ := IsComponent(node)
	component, ok := x.components[name]
	if !ok {
		return nil, in.src.fault(node, codeMissing, "there is no component %q", name).
			WithFix("Write components/%s.html first, or use one of: %s", name, x.known())
	}
	if slices.Contains(x.open, name) {
		return nil, in.src.fault(node, codeCircular, "component %q contains itself: %s", name, strings.Join(append(x.open, name), " > "))
	}
	// A prop repeated into another doubles at every level, long before it is shown.
	if err := x.charge([]*markup.Node{filled}); err != nil {
		return nil, err
	}
	values, err := component.propValues(filled)
	if err != nil {
		return nil, in.src.locate(node, err)
	}
	slots, err := x.slots(node, in)
	if err != nil {
		return nil, err
	}
	if err := component.accepts(slots); err != nil {
		return nil, in.src.locate(node, err)
	}
	x.used = added(x.used, name)
	x.open = append(x.open, name)
	defer func() { x.open = x.open[:len(x.open)-1] }()
	address, _ := filled.Attr(AddressAttr)
	inside := &scope{src: &component.source, prefix: address, values: values, slots: slots}
	roots, err := x.node(component.Content[0], inside)
	for _, root := range roots {
		mergeRoot(root, filled, name)
	}
	return roots, err
}

// added returns the names with one more, unless it is among them.
func added(names []string, name string) []string {
	if slices.Contains(names, name) {
		return names
	}
	return append(names, name)
}

// accepts refuses children that no slot would show.
func (c *Component) accepts(children map[string][]*markup.Node) error {
	for name := range children {
		if slices.Contains(c.Slots, name) {
			continue
		}
		if name != "" {
			return fault.Newf(fault.Invalid, codeSlot, "<c-%s> has no slot %q", c.Name, name).
				WithFix("Add <slot name=%q></slot> to components/%s.html, or leave the child out", name, c.Name)
		}
		return fault.Newf(fault.Invalid, codeSlot, "<c-%s> shows no children", c.Name).
			WithFix("Use its props (%s), or add <slot></slot> to components/%s.html", c.propList(), c.Name)
	}
	return nil
}

func (x *expander) known() string {
	var names []string
	for name := range x.components {
		names = append(names, name)
	}
	if len(names) == 0 {
		return "none yet"
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// slots builds the children of an instance, which belong to the file that wrote them.
func (x *expander) slots(node *markup.Node, in *scope) (map[string][]*markup.Node, error) {
	slots := map[string][]*markup.Node{}
	for _, child := range node.Children {
		if child.Kind == markup.Text && strings.TrimSpace(child.Text) == "" {
			continue
		}
		built, err := x.node(child, in)
		if err != nil {
			return nil, err
		}
		name, _ := child.Attr("slot")
		for _, element := range built {
			element.RemoveAttr("slot")
		}
		slots[name] = append(slots[name], built...)
	}
	return slots, nil
}

// mergeRoot gives the root of a component what its instance carries.
func mergeRoot(root, instance *markup.Node, component string) {
	inner, _ := root.Attr(componentAttr)
	root.SetAttr(componentAttr, strings.TrimSpace(component+" "+inner))
	for _, attr := range instance.Attrs {
		if !goesToRoot(attr.Name) {
			continue
		}
		own, has := root.Attr(attr.Name)
		root.SetAttr(attr.Name, mergeAttr(attr.Name, own, attr.Value, has))
	}
}

func mergeAttr(name, own, given string, has bool) string {
	switch {
	case !has:
		return given
	case name == "class":
		return own + " " + given
	case name == "style" || strings.HasPrefix(name, eventAttr):
		return strings.TrimRight(own, "; ") + "; " + given
	case name == ifAttr:
		return "(" + given + ") && (" + own + ")"
	}
	return given
}

// locate adds the place in the file to a fault that has none.
func (s *source) locate(node *markup.Node, err error) error {
	located, ok := err.(*fault.Error)
	if !ok {
		return err
	}
	return s.fault(node, located.Code, "%s", located.Message).WithFix("%s", located.Fix)
}

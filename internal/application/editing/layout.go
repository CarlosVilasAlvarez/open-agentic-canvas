package editing

import (
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// position is where markup goes, seen from an element.
type position int

const (
	before position = iota
	after
	first
	last
)

const indentUnit = "  "

const space = " \t\r\n"

// lineIndent returns the space before an offset on its line, and false when something else is
// there too.
func lineIndent(src string, offset int) (string, bool) {
	line := src[strings.LastIndexByte(src[:offset], '\n')+1 : offset]
	text := strings.TrimLeft(line, " \t")
	return line[:len(line)-len(text)], text == ""
}

// reindent lists the edits that move the lines after the first from one indentation to another.
func reindent(text, from, to string) []markup.Edit {
	var edits []markup.Edit
	for i := range len(text) {
		if text[i] != '\n' {
			continue
		}
		line, _, _ := strings.Cut(text[i+1:], "\n")
		if strings.TrimSpace(line) != "" && strings.HasPrefix(line, from) {
			edits = append(edits, markup.Edit{Start: i + 1, End: i + 1 + len(from), Text: to})
		}
	}
	return edits
}

// commonIndent is the smallest indentation of the lines after the first.
func commonIndent(text string) string {
	common, seen := "", false
	for _, line := range strings.Split(text, "\n")[1:] {
		trimmed := strings.TrimLeft(line, " \t")
		if indent := line[:len(line)-len(trimmed)]; trimmed != "" && (!seen || len(indent) < len(common)) {
			common, seen = indent, true
		}
	}
	return common
}

// spot is a place to insert at: what surrounds the markup and how to indent it.
type spot struct {
	at                     int
	prefix, indent, suffix string
}

// spotAt finds where markup goes. Around an element that has its own lines it gets its own lines
// too; inline content stays inline.
func spotAt(src string, node *markup.Node, where position) (spot, error) {
	indent, own := lineIndent(src, node.Start)
	switch where {
	case before:
		if own {
			return spot{at: node.Start, indent: indent, suffix: "\n" + indent}, nil
		}
		return spot{at: node.Start, indent: indent}, nil
	case after:
		if own {
			return spot{at: node.End, prefix: "\n" + indent, indent: indent}, nil
		}
		return spot{at: node.End, indent: indent}, nil
	}
	if err := hasContent(node); err != nil {
		return spot{}, err
	}
	return inside(src, node, where, indent), nil
}

func inside(src string, node *markup.Node, where position, indent string) spot {
	content := src[node.OpenEnd:node.CloseStart]
	child := indent + indentUnit
	for _, c := range node.Children {
		if found, own := lineIndent(src, c.Start); c.Kind == markup.Element && own {
			child = found
			break
		}
	}
	switch {
	case content == "" || strings.TrimSpace(content) == "" && strings.Contains(content, "\n"):
		return spot{at: node.OpenEnd, prefix: "\n" + child, indent: child, suffix: closing(content, indent)}
	case !strings.Contains(content, "\n"):
		at := node.OpenEnd
		if where == last {
			at = node.CloseStart
		}
		return spot{at: at, indent: indent}
	case where == first:
		return spot{at: node.OpenEnd, prefix: "\n" + child, indent: child}
	}
	return spot{at: node.OpenEnd + len(strings.TrimRight(content, space)), prefix: "\n" + child, indent: child}
}

// closing puts the close tag of an empty element on its own line.
func closing(content, indent string) string {
	if strings.Contains(content, "\n") {
		return ""
	}
	return "\n" + indent
}

// fragment reads markup an agent sends, as strictly as a file.
func fragment(html string) (*markup.Document, error) {
	doc, err := markup.Parse("html", strings.TrimSpace(html))
	if err != nil {
		return nil, err
	}
	if len(doc.Children) == 0 {
		return nil, fault.New(fault.Invalid, codeChange, "the markup to insert is empty", "Send an element, or use remove")
	}
	return doc, nil
}

// indented fits markup to the indentation of where it goes.
func indented(text, indent string) (string, error) {
	return markup.Apply(text, reindent(text, commonIndent(text), indent))
}

func (d *draft) insertStep(html string, where position) step {
	return func(_ *markup.Document, node *markup.Node) error {
		doc, err := fragment(html)
		if err != nil {
			return err
		}
		to, err := spotAt(d.src, node, where)
		if err != nil {
			return err
		}
		text, err := indented(doc.Source, to.indent)
		if err != nil {
			return err
		}
		return d.change(markup.Edit{Start: to.at, End: to.at, Text: to.prefix + text + to.suffix})
	}
}

func (d *draft) htmlStep(html string) step {
	return func(_ *markup.Document, node *markup.Node) error {
		doc, err := fragment(html)
		if err != nil {
			return err
		}
		source := keepID(doc, node)
		indent, _ := lineIndent(d.src, node.Start)
		text, err := indented(source, indent)
		if err != nil {
			return err
		}
		return d.change(markup.Edit{Start: node.Start, End: node.End, Text: text})
	}
}

// keepID gives a single replacement element the data-id of what it replaces, so that its address
// still works.
func keepID(doc *markup.Document, old *markup.Node) string {
	id, has := old.Attr("data-id")
	if !has || len(doc.Children) != 1 || doc.Children[0].Kind != markup.Element {
		return doc.Source
	}
	root := doc.Children[0]
	if _, own := root.Attr("data-id"); own {
		return doc.Source
	}
	edit := markup.AttrEdit(doc, root, "data-id", id)
	return doc.Source[:edit.Start] + edit.Text + doc.Source[edit.End:]
}

// removal is the edit that takes an element out, with its line when it has one to itself.
func removal(src string, node *markup.Node) markup.Edit {
	edit := markup.Edit{Start: node.Start, End: node.End}
	indent, own := lineIndent(src, node.Start)
	rest, _, found := strings.Cut(src[node.End:], "\n")
	if !own || strings.TrimSpace(rest) != "" {
		return edit
	}
	edit.Start -= len(indent)
	switch {
	case found:
		edit.End += len(rest) + 1
	case edit.Start > 0:
		edit.Start--
	}
	return edit
}

func (d *draft) removeStep(_ *markup.Document, node *markup.Node) error {
	return d.change(removal(d.src, node))
}

func (m Move) destination() (string, position, error) {
	var names []string
	var where position
	for _, option := range []struct {
		name  string
		where position
	}{{m.Before, before}, {m.After, after}, {m.Into, last}} {
		if option.name != "" {
			names, where = append(names, option.name), option.where
		}
	}
	if len(names) != 1 {
		return "", 0, fault.New(fault.Invalid, codeMove, "move needs exactly one of before, after or into",
			`Send "move":{"after":"name"}`)
	}
	return names[0], where, nil
}

// moveStep takes the element's source text to another place.
func (d *draft) moveStep(m Move) step {
	return func(_ *markup.Document, node *markup.Node) error {
		name, _, err := m.destination()
		if err != nil {
			return err
		}
		_, to, err := d.element(d.local(name))
		if err != nil {
			return err
		}
		if to.Start >= node.Start && to.Start < node.End {
			return fault.Newf(fault.Invalid, codeMove, "<%s> cannot move into or next to itself", node.Tag).
				WithFix("Name an element outside of it")
		}
		return d.carry(node, m)
	}
}

// within returns the marks inside an element, relative to its start.
func (d *draft) within(node *markup.Node) map[string]int {
	inner := map[string]int{}
	for name, offset := range d.marks {
		if offset >= node.Start && offset < node.End {
			inner[name] = offset - node.Start
		}
	}
	return inner
}

// settle marks again the elements that were carried to an offset and reindented.
func (d *draft) settle(inner map[string]int, edits []markup.Edit, at int) {
	for name, offset := range inner {
		if shifted, ok := mapped(edits, offset); ok {
			d.marks[name] = at + shifted
		}
	}
}

// carry cuts an element and pastes it elsewhere, taking the marks inside it along.
func (d *draft) carry(node *markup.Node, m Move) error {
	name, where, err := m.destination()
	if err != nil {
		return err
	}
	text := d.src[node.Start:node.End]
	indent, own := lineIndent(d.src, node.Start)
	if !own {
		indent = commonIndent(text)
	}
	inner := d.within(node)
	if err := d.change(removal(d.src, node)); err != nil {
		return err
	}
	_, to, err := d.element(d.local(name))
	if err != nil {
		return err
	}
	at, err := spotAt(d.src, to, where)
	if err != nil {
		return err
	}
	edits := reindent(text, indent, at.indent)
	moved, err := markup.Apply(text, edits)
	if err != nil {
		return err
	}
	if err := d.change(markup.Edit{Start: at.at, End: at.at, Text: at.prefix + moved + at.suffix}); err != nil {
		return err
	}
	d.settle(inner, edits, at.at+len(at.prefix))
	return nil
}

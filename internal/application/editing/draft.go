package editing

import (
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// draft is a file while it is being edited. It follows where each element of the original file
// goes, so that every change can use the names from before the call.
type draft struct {
	snapshot *workspace.Snapshot
	target   target.Target
	src      string
	// marks are the current offsets of the elements that have been there from the start, by
	// their name then. A removed element has no mark.
	marks map[string]int
}

func newDraft(s *workspace.Snapshot, found target.Target, src string) *draft {
	d := &draft{snapshot: s, target: found, src: src, marks: map[string]int{}}
	// A file that cannot be read has no marks: it can still be repaired with find and replace.
	if parsed, _, err := found.File(s); err == nil {
		for _, name := range parsed.Names() {
			node, _ := parsed.Element(name)
			d.marks[name] = node.Start
		}
	}
	return d
}

// mapped tells where an offset lands after edits, and false when they replace it.
func mapped(edits []markup.Edit, offset int) (int, bool) {
	moved := offset
	for _, e := range edits {
		switch {
		case offset >= e.End:
			moved += len(e.Text) - (e.End - e.Start)
		case offset >= e.Start:
			return 0, false
		}
	}
	return moved, true
}

// change applies edits to the source and keeps the marks on their elements.
func (d *draft) change(edits ...markup.Edit) error {
	next, err := markup.Apply(d.src, edits)
	if err != nil {
		return err
	}
	for name, offset := range d.marks {
		if moved, ok := mapped(edits, offset); ok {
			d.marks[name] = moved
		} else {
			delete(d.marks, name)
		}
	}
	d.src = next
	return nil
}

func (d *draft) parse() (*markup.Document, error) {
	return markup.Parse(d.target.Path, d.src)
}

// element finds an element by its name from before the call, or by the data-id of one that an
// earlier change inserted.
func (d *draft) element(name string) (*markup.Document, *markup.Node, error) {
	if d.target.Kind != workspace.Boards && d.target.Kind != workspace.Components {
		return nil, nil, fault.Newf(fault.Invalid, codeNotMarkup, "%s has no elements", d.target.Path).
			WithFix("Change it with find and replace, or write it whole")
	}
	doc, err := d.parse()
	if err != nil {
		return nil, nil, err
	}
	if name == "" {
		return nil, nil, fault.New(fault.Invalid, codeChange, "a change does not say which element", changesExample)
	}
	start, marked := d.marks[name]
	for node := range doc.Elements() {
		id, _ := node.Attr("data-id")
		if marked && node.Start == start || !marked && id == name {
			return doc, node, nil
		}
	}
	return nil, nil, d.missing(name)
}

func (d *draft) missing(name string) error {
	if _, err := d.target.Find(d.snapshot, name); err != nil {
		return err
	}
	return fault.Newf(fault.Conflict, codeGone, "%q was removed or replaced by an earlier change", name).
		WithFix("Order the changes so that it is used before, or give the new element that data-id")
}

// local reads an element name sent as a whole address, such as cart/pay, or with a repeat position.
func (d *draft) local(name string) string {
	if name == "" {
		return d.target.Element
	}
	for _, head := range []string{d.target.Name, "c-" + d.target.Name} {
		if rest, ok := strings.CutPrefix(name, head+"/"); ok {
			name = rest
		}
	}
	if head, _, ok := strings.Cut(name, ":"); ok {
		return head
	}
	return name
}

func (d *draft) apply(c Change) error {
	if c.Find != "" {
		return d.replace(c)
	}
	at := d.local(c.At)
	for _, step := range d.steps(c) {
		doc, node, err := d.element(at)
		if err != nil {
			return err
		}
		if err := step(doc, node); err != nil {
			return err
		}
	}
	return nil
}

type step func(doc *markup.Document, node *markup.Node) error

// steps lists what a change does, one edit of the file each, in an order where none undoes the
// element that the next one needs.
func (d *draft) steps(c Change) []step {
	return slices.Concat(d.restyleSteps(c), d.insertSteps(c), d.lastSteps(c))
}

func (d *draft) restyleSteps(c Change) []step {
	steps := d.attrSteps(c.Attrs)
	if len(c.Style) > 0 {
		steps = append(steps, d.styleStep(c.Style))
	}
	if c.Class != "" {
		steps = append(steps, d.classStep(c.Class))
	}
	if c.Text != nil {
		steps = append(steps, d.textStep(*c.Text))
	}
	return steps
}

func (d *draft) insertSteps(c Change) []step {
	var steps []step
	for _, insert := range []struct {
		html  *string
		where position
	}{{c.Prepend, first}, {c.Append, last}, {c.Before, before}, {c.After, after}} {
		if insert.html != nil {
			steps = append(steps, d.insertStep(*insert.html, insert.where))
		}
	}
	return steps
}

// lastSteps takes the element away from where it was.
func (d *draft) lastSteps(c Change) []step {
	switch {
	case c.HTML != nil:
		return []step{d.htmlStep(*c.HTML)}
	case c.Move != nil:
		return []step{d.moveStep(*c.Move)}
	case c.Remove:
		return []step{d.removeStep}
	}
	return nil
}

// finish pins the names that the changes would alter and lists the addresses of new elements.
func (d *draft) finish() []string {
	if d.target.Kind != workspace.Boards && d.target.Kind != workspace.Components {
		return nil
	}
	d.pin()
	parsed, doc := d.named()
	if parsed == nil {
		return nil
	}
	prefix := d.target.Name
	if d.target.Kind == workspace.Components {
		prefix = "c-" + prefix
	}
	old := d.survivors()
	var added []string
	for node := range doc.Elements() {
		if name := parsed.NameOf(node); name != "" && !slices.Contains(old, node.Start) {
			added = append(added, prefix+"/"+name)
		}
	}
	return added
}

func (d *draft) survivors() []int {
	offsets := make([]int, 0, len(d.marks))
	for _, offset := range d.marks {
		offsets = append(offsets, offset)
	}
	return offsets
}

// named parses the draft as what it is, to know the names of its elements. It is nil when the draft
// is not valid, which the commit then reports.
func (d *draft) named() (target.Source, *markup.Document) {
	if d.target.Kind == workspace.Components {
		c, err := board.ParseComponent(d.target.Name, d.target.Path, d.src)
		if err != nil {
			return nil, nil
		}
		return c, c.Doc
	}
	b, err := board.Parse(d.target.Name, d.target.Path, d.src)
	if err != nil {
		return nil, nil
	}
	return b, b.Doc
}

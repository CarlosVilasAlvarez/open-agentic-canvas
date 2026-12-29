package editing

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeChange     = "edit.change"
	codeNotMarkup  = "edit.not_markup"
	codeGone       = "edit.removed"
	codeChildren   = "edit.has_children"
	codeEmptyTag   = "edit.no_content"
	codeAttrName   = "edit.attribute"
	codeClass      = "edit.class"
	codeMove       = "edit.move"
	codeNotFound   = "edit.not_found"
	codeAmbiguous  = "edit.ambiguous"
	changesExample = `Send changes such as [{"at":"pay","text":"Pay now"}]`
)

// Move says where an element goes. Set exactly one.
type Move struct {
	Before string `json:"before,omitempty" doc:"element it goes before"`
	After  string `json:"after,omitempty" doc:"element it goes after"`
	Into   string `json:"into,omitempty" doc:"element it goes into, last"`
}

// Change is one change of an edit: an element and what to do to it, or a find and replace.
type Change struct {
	At      string         `json:"at,omitempty" doc:"element name, such as pay; default the element of the target"`
	Text    *string        `json:"text,omitempty" doc:"new text of an element without child elements"`
	Attrs   map[string]any `json:"attrs,omitempty" doc:"attributes to set; null removes, true writes a bare one"`
	Style   map[string]any `json:"style,omitempty" doc:"inline style properties to set; null removes"`
	Class   string         `json:"class,omitempty" doc:"classes to add and remove: +big -small"`
	HTML    *string        `json:"html,omitempty" doc:"markup that replaces the element; keeps its data-id"`
	Before  *string        `json:"before,omitempty" doc:"markup to insert before the element"`
	After   *string        `json:"after,omitempty" doc:"markup to insert after the element"`
	Prepend *string        `json:"prepend,omitempty" doc:"markup to insert as first content"`
	Append  *string        `json:"append,omitempty" doc:"markup to insert as last content"`
	Move    *Move          `json:"move,omitempty" doc:"moves the element"`
	Remove  bool           `json:"remove,omitempty" doc:"removes the element"`
	Find    string         `json:"find,omitempty" doc:"exact source text to find, in any text file"`
	Replace *string        `json:"replace,omitempty" doc:"what find becomes"`
	All     bool           `json:"all,omitempty" doc:"replace every occurrence of find"`
}

// EditInput changes one file.
type EditInput struct {
	Target  string   `json:"target" required:"true" doc:"board (cart), element (cart/pay), component (c-button) or path (styles.css)"`
	Changes []Change `json:"changes" required:"true" doc:"applied in order, all or nothing; names are those from before the call, or data-ids inserted by an earlier change"`
}

// EditOutput says what was edited.
type EditOutput = Output

func (c Change) isElement() bool {
	return c.Text != nil || len(c.Attrs) > 0 || len(c.Style) > 0 || c.Class != "" || c.HTML != nil ||
		c.inserts() || c.Move != nil || c.Remove
}

func (c Change) inserts() bool {
	return c.Before != nil || c.After != nil || c.Prepend != nil || c.Append != nil
}

func (c Change) restyles() bool {
	return c.Text != nil || len(c.Attrs) > 0 || len(c.Style) > 0 || c.Class != ""
}

// check refuses a change that says nothing, or two things that undo each other.
func (c Change) check() error {
	wrong := func(message, fix string) error { return fault.New(fault.Invalid, codeChange, message, fix) }
	textual := c.Find != "" || c.Replace != nil || c.All
	switch {
	case textual && c.At != "":
		return wrong("at does not go with find and replace, which search the whole file",
			"Leave at out, and send enough text to find one place")
	case textual && c.isElement():
		return wrong("find and element changes are mixed in one change", "Send them as two changes")
	case textual && (c.Find == "" || c.Replace == nil):
		return wrong("find and replace go together", `Send {"find":"old","replace":"new"}`)
	case !textual && !c.isElement():
		return wrong("a change does nothing", changesExample)
	case c.Remove && (c.restyles() || c.inserts() || c.HTML != nil || c.Move != nil):
		return wrong("remove goes alone", "Send the other changes separately")
	case c.HTML != nil && (c.restyles() || c.Move != nil):
		return wrong("html replaces the element, so it cannot go with text, attrs, style, class or move",
			"Put them in the html")
	}
	return nil
}

// Edit changes elements or text of one file, all or nothing.
func (s *Service) Edit(ctx context.Context, in EditInput) (EditOutput, error) {
	if len(in.Changes) == 0 {
		return Output{}, fault.New(fault.Invalid, codeChange, "there are no changes", changesExample)
	}
	for _, change := range in.Changes {
		if err := change.check(); err != nil {
			return Output{}, err
		}
	}
	snapshot := s.workspace.Snapshot()
	found, err := target.Resolve(snapshot, in.Target)
	if err != nil {
		return Output{}, err
	}
	file, ok := snapshot.File(found.Path)
	if !ok {
		return Output{}, fault.Newf(fault.NotFound, "file.missing", "there is no file %s", found.Path).
			WithFix("Create it with write %s", found.Path)
	}
	d := newDraft(snapshot, found, string(file.Data))
	for _, change := range in.Changes {
		if err := d.apply(change); err != nil {
			return Output{}, err
		}
	}
	elements := d.finish()
	name := found.Name
	if name == "" {
		name = found.Path
	}
	out, err := s.commit(ctx, "edit", name+": "+count(len(in.Changes), "change"),
		[]workspace.Change{{Path: found.Path, Data: []byte(d.src)}})
	out.Elements = elements
	return out, err
}

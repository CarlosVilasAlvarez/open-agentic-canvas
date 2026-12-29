package canvas

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// Change is one edit of the canvas as an agent sends it. Which fields count depends on Op.
type Change struct {
	Op      string         `json:"op"`
	ID      string         `json:"id,omitempty"`
	Board   string         `json:"board,omitempty"`
	Size    *string        `json:"size,omitempty"`
	Sizes   []string       `json:"sizes,omitempty"`
	State   map[string]any `json:"state,omitempty"`
	States  []NamedState   `json:"states,omitempty"`
	Theme   *string        `json:"theme,omitempty"`
	Themes  []string       `json:"themes,omitempty"`
	Title   *string        `json:"title,omitempty"`
	Note    *string        `json:"note,omitempty"`
	Section string         `json:"section,omitempty"`
	Page    string         `json:"page,omitempty"`
	After   string         `json:"after,omitempty"`
	First   bool           `json:"first,omitempty"`
	Choose  *bool          `json:"choose,omitempty"`
}

// NamedState is one state of a matrix.
type NamedState struct {
	Name  string         `json:"name"`
	State map[string]any `json:"state"`
}

// Result lists the ids of the frames that Apply added, removed and changed or moved.
type Result struct {
	Added, Removed, Changed []string
}

type operation struct {
	required, optional []string
	run                func(e *editor, ch Change) error
}

var operations = map[string]operation{
	"add-frame":      {[]string{"board", "size"}, []string{"state", "theme", "title", "id", "section", "page", "after"}, (*editor).addFrame},
	"matrix":         {[]string{"board", "sizes"}, []string{"states", "themes", "section", "page"}, (*editor).matrix},
	"update-frame":   {[]string{"id"}, []string{"size", "state", "theme", "title"}, (*editor).updateFrame},
	"move-frame":     {[]string{"id"}, []string{"section", "page", "after", "first"}, (*editor).moveFrame},
	"remove-frame":   {[]string{"id"}, nil, (*editor).removeFrame},
	"add-section":    {[]string{"title"}, []string{"id", "note", "choose", "page", "after"}, (*editor).addSection},
	"update-section": {[]string{"id"}, []string{"title", "note", "choose"}, (*editor).updateSection},
	"move-section":   {[]string{"id"}, []string{"page", "after", "first"}, (*editor).moveSection},
	"remove-section": {[]string{"id"}, nil, (*editor).removeSection},
	"add-page":       {[]string{"title"}, []string{"id"}, (*editor).addPage},
	"update-page":    {[]string{"id", "title"}, nil, (*editor).updatePage},
	"remove-page":    {[]string{"id"}, nil, (*editor).removePage},
	"set-title":      {[]string{"title"}, nil, (*editor).setTitle},
}

// Apply makes the changes in order, all or none.
func (c *Canvas) Apply(changes []Change) (Result, error) {
	e := &editor{canvas: c.Clone(), touched: map[string]bool{}}
	for i, ch := range changes {
		if err := e.apply(ch); err != nil {
			return Result{}, prefixed(fmt.Sprintf("change %d (%s)", i, ch.Op), err)
		}
	}
	result := e.result(c)
	*c = *e.canvas
	return result, nil
}

func changeFault(message, fix string) error {
	return fault.New(fault.Invalid, codeChange, message, fix)
}

func (e *editor) apply(ch Change) error {
	op, ok := operations[ch.Op]
	if !ok {
		names := slices.Sorted(maps.Keys(operations))
		return changeFault(fmt.Sprintf("unknown op %q", ch.Op), "Use one of: "+strings.Join(names, ", "))
	}
	if err := checkFields(ch, op); err != nil {
		return err
	}
	return op.run(e, ch)
}

// checkFields refuses fields the op does not use and demands the ones it needs.
func checkFields(ch Change, op operation) error {
	var sent []string
	for field, value := range reflect.ValueOf(ch).Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name != "op" && !value.IsZero() {
			sent = append(sent, name)
		}
	}
	allowed := append(slices.Clone(op.required), op.optional...)
	fix := "Its fields are " + strings.Join(allowed, ", ")
	for _, name := range sent {
		if !slices.Contains(allowed, name) {
			return changeFault(fmt.Sprintf("%s does not use the field %q", ch.Op, name), fix)
		}
	}
	for _, name := range op.required {
		if !slices.Contains(sent, name) {
			return changeFault(fmt.Sprintf("%s needs the field %q", ch.Op, name), fix)
		}
	}
	return nil
}

func (e *editor) result(before *Canvas) Result {
	old, now := before.placed(), e.canvas.placed()
	var r Result
	for _, f := range e.canvas.Frames() {
		was, existed := old[f.ID]
		switch {
		case !existed:
			r.Added = append(r.Added, f.ID)
		case e.touched[f.ID] || !reflect.DeepEqual(was, now[f.ID]):
			r.Changed = append(r.Changed, f.ID)
		}
	}
	for _, f := range before.Frames() {
		if _, ok := now[f.ID]; !ok {
			r.Removed = append(r.Removed, f.ID)
		}
	}
	return r
}

type placedFrame struct {
	frame         Frame
	page, section string
}

func (c *Canvas) placed() map[string]placedFrame {
	all := map[string]placedFrame{}
	for _, p := range c.Pages {
		for _, s := range p.Sections {
			for _, f := range s.Frames {
				all[f.ID] = placedFrame{f, p.ID, s.ID}
			}
		}
	}
	return all
}

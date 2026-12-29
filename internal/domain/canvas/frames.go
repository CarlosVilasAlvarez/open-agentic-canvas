package canvas

import (
	"cmp"
	"maps"
	"reflect"
	"slices"
	"strings"
)

func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// stateName derives a short name from the values of a state: {"status":"error"} gives "error".
func stateName(state map[string]any) string {
	var words []string
	for _, key := range slices.Sorted(maps.Keys(state)) {
		switch v := state[key].(type) {
		case string:
			words = append(words, v)
		case bool:
			if v {
				words = append(words, key)
			}
		}
	}
	return slug(strings.Join(words, " "))
}

// frameID is the board's name when free, otherwise the board followed by what sets the frame
// apart from the one that has that name.
func (e *editor) frameID(f Frame, state string) string {
	taken := e.canvas.frameIDs()
	base, ok := e.canvas.Frame(f.Board)
	if !ok {
		return free(f.Board, taken)
	}
	parts := []string{f.Board}
	if state != "" && !reflect.DeepEqual(base.State, f.State) {
		parts = append(parts, state)
	}
	if base.Size != f.Size {
		parts = append(parts, slug(f.Size))
	}
	if theme := slug(f.Theme); theme != "" && base.Theme != f.Theme {
		parts = append(parts, theme)
	}
	return free(strings.Join(parts, "-"), taken)
}

func (e *editor) addFrame(ch Change) error {
	f := Frame{Board: ch.Board, Size: value(ch.Size), State: plainState(ch.State), Theme: value(ch.Theme), Title: value(ch.Title)}
	f.ID = e.frameID(f, stateName(f.State))
	if ch.ID != "" {
		id, err := chooseID("frame", ch.ID, "", e.canvas.frameIDs())
		if err != nil {
			return err
		}
		f.ID = id
	}
	if err := checkFrame(f); err != nil {
		return err
	}
	sectionID := ch.Section
	if sectionID == "" && ch.After != "" {
		at, err := e.findFrame(ch.After)
		if err != nil {
			return err
		}
		sectionID = e.sectionAt(at).ID
	}
	at, err := e.destination(cmp.Or(sectionID, ch.Board), ch.Page)
	if err != nil {
		return err
	}
	return e.insertFrame(at, f, ch.After, false)
}

type variant struct {
	name  string
	frame Frame
}

// variants lists one frame per state, size and theme, grouped by state.
func variants(ch Change) ([]variant, error) {
	states := ch.States
	if len(states) == 0 {
		states = []NamedState{{}}
	}
	themes := ch.Themes
	if len(themes) == 0 {
		themes = []string{""}
	}
	var list []variant
	for _, s := range states {
		if s.Name != "" && !ValidName(s.Name) {
			return nil, changeFault("state name "+s.Name+" is not valid", "Use lowercase letters, digits and -")
		}
		for _, size := range ch.Sizes {
			for _, theme := range themes {
				f := Frame{Board: ch.Board, Size: size, State: plainState(s.State), Theme: theme}
				list = append(list, variant{cmp.Or(s.Name, stateName(f.State)), f})
			}
		}
	}
	return list, nil
}

func (c *Canvas) shows(wanted Frame) bool {
	return slices.ContainsFunc(c.FramesOf(wanted.Board), func(f Frame) bool {
		return f.Size == wanted.Size && f.Theme == wanted.Theme && reflect.DeepEqual(f.State, wanted.State)
	})
}

func (e *editor) matrix(ch Change) error {
	list, err := variants(ch)
	if err != nil {
		return err
	}
	for _, v := range list {
		if e.canvas.shows(v.frame) {
			continue
		}
		f := v.frame
		f.ID = e.frameID(f, v.name)
		if err := checkFrame(f); err != nil {
			return err
		}
		at, err := e.destination(cmp.Or(ch.Section, ch.Board), ch.Page)
		if err != nil {
			return err
		}
		if err := e.insertFrame(at, f, "", false); err != nil {
			return err
		}
	}
	return nil
}

func set[T any](target, source *T) {
	if source != nil {
		*target = *source
	}
}

func (e *editor) updateFrame(ch Change) error {
	at, err := e.findFrame(ch.ID)
	if err != nil {
		return err
	}
	f := &e.sectionAt(at).Frames[at.frame]
	set(&f.Size, ch.Size)
	set(&f.Theme, ch.Theme)
	set(&f.Title, ch.Title)
	if ch.State != nil {
		f.State = plainState(ch.State)
	}
	return checkFrame(*f)
}

func (e *editor) removeFrame(ch Change) error {
	at, err := e.findFrame(ch.ID)
	if err != nil {
		return err
	}
	e.takeFrame(at)
	return nil
}

// moveTarget is the section a moved frame goes to: the named one, else the one of the frame it
// follows, else the board's section on a named page, else the one it is in.
func (e *editor) moveTarget(ch Change, from position) (string, error) {
	switch {
	case ch.Section != "":
		return ch.Section, nil
	case ch.After != "":
		at, err := e.findFrame(ch.After)
		if err != nil {
			return "", err
		}
		return e.sectionAt(at).ID, nil
	case ch.Page != "":
		return e.sectionAt(from).Frames[from.frame].Board, nil
	}
	return e.sectionAt(from).ID, nil
}

func (e *editor) moveFrame(ch Change) error {
	if ch.Section == "" && ch.Page == "" && ch.After == "" && !ch.First {
		return changeFault("move-frame has nowhere to go", "Send section, page, after or first")
	}
	from, err := e.findFrame(ch.ID)
	if err != nil {
		return err
	}
	target, err := e.moveTarget(ch, from)
	if err != nil {
		return err
	}
	f := e.takeFrame(from)
	to, err := e.destination(target, ch.Page)
	if err != nil {
		return err
	}
	e.touched[f.ID] = true
	return e.insertFrame(to, f, ch.After, ch.First)
}

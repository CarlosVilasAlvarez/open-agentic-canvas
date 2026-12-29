package tokens

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/jsonfile"
)

type textStyle struct {
	written, resolved TextStyle
}

var (
	variableFields = []string{"size", "weight", "line", "spacing"}
	textFields     = append([]string{"font"}, variableFields...)
)

func (t *TextStyle) field(name string) *string {
	switch name {
	case "font":
		return &t.Font
	case "size":
		return &t.Size
	case "weight":
		return &t.Weight
	case "line":
		return &t.Line
	}
	return &t.Spacing
}

func (s *Set) readTexts(base *scope) error {
	all, err := group(s.path, s.root, textKey)
	if err != nil {
		return err
	}
	for _, name := range all.Keys() {
		if err := s.readText(all, name, base); err != nil {
			return err
		}
	}
	return nil
}

func (s *Set) readText(all *jsonfile.Object, name string, base *scope) error {
	path := []string{textKey, name}
	if !segment.MatchString(name) {
		return badName(s.path, path)
	}
	v, _ := all.Get(name)
	entry, ok := v.(*jsonfile.Object)
	if !ok {
		return badValue(s.path, path, "must be an object with "+strings.Join(textFields, ", "))
	}
	return s.addStyle(name, entry, base)
}

func (s *Set) addStyle(name string, entry *jsonfile.Object, base *scope) error {
	style := textStyle{written: TextStyle{Name: name}, resolved: TextStyle{Name: name}}
	for _, key := range entry.Keys() {
		path := []string{textKey, name, key}
		if !slices.Contains(textFields, key) {
			return badValue(s.path, path, "is not a text style field, which are "+strings.Join(textFields, ", "))
		}
		v, _ := entry.Get(key)
		switch v.(type) {
		case string, json.Number:
		default:
			return badValue(s.path, path, "must be text or a number")
		}
		written := fmt.Sprint(v)
		resolved, err := base.resolve(strings.Join(path, "."), written, nil)
		if err != nil {
			return err
		}
		*style.written.field(key) = written
		*style.resolved.field(key) = resolved.value
	}
	if style.resolved.Size == "" {
		return badValue(s.path, []string{textKey, name}, "needs a size")
	}
	s.texts = append(s.texts, style)
	return nil
}

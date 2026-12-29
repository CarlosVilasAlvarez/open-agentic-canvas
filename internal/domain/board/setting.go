package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// sharedPrefix marks a value of the state that boards share.
const sharedPrefix = "app."

// Refusal is a value that a board cannot be set to.
type Refusal struct{ Message, Fix string }

// Refused lists what of the values the board cannot take: names that neither it nor app declares,
// and values that are not among the choices of a declaration.
func (b *Board) Refused(set, app map[string]any) []Refusal {
	var refused []Refusal
	for _, name := range slices.Sorted(maps.Keys(set)) {
		declarations, key, owner := b.State, name, b.Name
		if shared, ok := strings.CutPrefix(name, sharedPrefix); ok {
			declarations, key, owner = app, shared, "app.json"
		}
		declared, ok := declarations[key]
		if !ok {
			refused = append(refused, Refusal{
				Message: fmt.Sprintf("%s declares no state %q", owner, name),
				Fix:     "Declared: " + strings.Join(slices.Sorted(maps.Keys(declarations)), ", "),
			})
			continue
		}
		if choices := choicesOf(declared); len(choices) > 0 && !slices.Contains(choices, written(set[name])) {
			refused = append(refused, Refusal{
				Message: fmt.Sprintf("%s is not one of the values of %s in %s", written(set[name]), name, owner),
				Fix:     "Its values are " + strings.Join(choices, ", "),
			})
		}
	}
	return refused
}

// Setting is one value of the state of a board.
type Setting struct {
	Name  string
	Value any
}

// Settings lists the values that the state of the board can take besides those it starts with: the
// other choices of a declaration, the opposite of a yes or no, and a list left empty when the board
// changes that list.
func (b *Board) Settings(app map[string]any) []Setting {
	source := b.Doc.Source
	found := settings(b.State, "", source)
	return append(found, settings(app, sharedPrefix, source)...)
}

func settings(declarations map[string]any, prefix, source string) []Setting {
	var found []Setting
	for _, name := range slices.Sorted(maps.Keys(declarations)) {
		full := prefix + name
		if prefix != "" && !strings.Contains(source, full) {
			continue
		}
		for _, value := range others(declarations[name], changes(source, full)) {
			found = append(found, Setting{full, value})
		}
	}
	return found
}

// changes says whether an action or a script writes to a list.
func changes(source, list string) bool {
	name := regexp.QuoteMeta(list)
	return regexp.MustCompile(`(?:push|remove)\(\s*` + name + `\b|\b` + name + `\s*=\s*[^="\s]`).MatchString(source)
}

// others are the values that a declaration allows and does not start with.
func others(declared any, isChanged bool) []any {
	start := initial(declared)
	object, _ := declared.(map[string]any)
	if values, ok := object["values"].([]any); ok {
		return slices.DeleteFunc(slices.Clone(values), func(v any) bool { return written(v) == written(start) })
	}
	switch value := start.(type) {
	case bool:
		return []any{!value}
	case []any:
		if isChanged && len(value) > 0 {
			return []any{[]any{}}
		}
	}
	return nil
}

// Shows says whether a frame that sets some state has a value of the board in it.
func (b *Board) Shows(set, app map[string]any, wanted Setting) bool {
	value, ok := set[wanted.Name]
	if !ok {
		name, shared := strings.CutPrefix(wanted.Name, sharedPrefix)
		declarations := b.State
		if shared {
			declarations = app
		}
		value = initial(declarations[name])
	}
	return written(value) == written(wanted.Value)
}

// initial is the value that a declaration starts with.
func initial(declared any) any {
	object, ok := declared.(map[string]any)
	if !ok {
		return declared
	}
	if value, ok := object["default"]; ok {
		return value
	}
	return declared
}

func choicesOf(declared any) []string {
	object, ok := declared.(map[string]any)
	if !ok {
		return nil
	}
	values, _ := object["values"].([]any)
	choices := make([]string, len(values))
	for i, value := range values {
		choices[i] = written(value)
	}
	return choices
}

// written is a value as JSON, which compares numbers however they were decoded.
func written(value any) string {
	// Values come from JSON, so writing them back cannot fail.
	data, _ := json.Marshal(value)
	return string(data)
}

package board

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

const sharedPrefix = "app."

type Refusal struct{ Message, Fix string }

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

type Setting struct {
	Name  string
	Value any
}

// Settings lists the values the state can take besides those it starts with.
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

func changes(source, list string) bool {
	name := regexp.QuoteMeta(list)
	return regexp.MustCompile(`(?:push|remove)\(\s*` + name + `\b|\b` + name + `\s*=\s*[^="\s]`).MatchString(source)
}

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

// Comparing as JSON matches numbers however they were decoded.
func written(value any) string {
	// Values come from JSON, so writing them back cannot fail.
	data, _ := json.Marshal(value)
	return string(data)
}

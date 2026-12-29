package board

import (
	"encoding/json"
	"fmt"
	"maps"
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

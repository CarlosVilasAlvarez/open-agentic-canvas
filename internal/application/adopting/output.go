package adopting

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/uikit"
)

// Theme is a theme of the tokens and how many values it changes.
type Theme struct {
	Name   string `json:"name"`
	Values int    `json:"values"`
}

// Output says what was adopted.
type Output struct {
	Rev     int      `json:"rev"`
	Changed []string `json:"changed"`
	// Read are the files the tokens come from.
	Read []string `json:"read,omitempty"`
	// Tokens counts what was read, by group.
	Tokens     map[string]int      `json:"tokens,omitempty"`
	Themes     []Theme             `json:"themes,omitempty"`
	Notes      []string            `json:"notes,omitempty"`
	Components []uikit.Component   `json:"components,omitempty"`
	More       int                 `json:"moreComponents,omitempty"`
	Next       string              `json:"next"`
	Problems   []workspace.Problem `json:"problems,omitempty"`
}

// Text is the compact answer for an agent.
func (o Output) Text() string {
	var b strings.Builder
	switch {
	case len(o.Changed) > 0:
		fmt.Fprintf(&b, "rev %d: tokens.json from %s", o.Rev, strings.Join(o.Read, ", "))
	case len(o.Read) > 0:
		fmt.Fprintf(&b, "rev %d: nothing changed, tokens.json already holds %s", o.Rev, strings.Join(o.Read, ", "))
	default:
		fmt.Fprintf(&b, "rev %d: nothing changed", o.Rev)
	}
	o.writeLook(&b)
	for _, note := range o.Notes {
		b.WriteString("\nnote: " + note)
	}
	o.writeComponents(&b)
	for _, p := range o.Problems {
		b.WriteString("\nproblem: " + p.Message)
	}
	b.WriteString("\nnext: " + o.Next)
	return b.String()
}

func (o Output) writeLook(b *strings.Builder) {
	var counts, themes []string
	for _, group := range slices.Sorted(maps.Keys(o.Tokens)) {
		counts = append(counts, fmt.Sprintf("%s %d", group, o.Tokens[group]))
	}
	for _, t := range o.Themes {
		themes = append(themes, fmt.Sprintf("%s (%d values)", t.Name, t.Values))
	}
	if len(counts) > 0 {
		b.WriteString("\ntokens: " + strings.Join(counts, ", "))
	}
	if len(themes) > 0 {
		b.WriteString("\nthemes: " + strings.Join(themes, ", "))
	}
}

func (o Output) writeComponents(b *strings.Builder) {
	if len(o.Components) == 0 {
		return
	}
	b.WriteString("\ncomponents:")
	for _, c := range o.Components {
		fmt.Fprintf(b, "\n  %s  %s", c.Name, c.Path)
		for _, v := range c.Variants {
			fmt.Fprintf(b, "  %s=%s", v.Name, strings.Join(v.Options, "|"))
		}
		if len(c.Props) > 0 {
			b.WriteString("  props: " + strings.Join(c.Props, ", "))
		}
	}
	if o.More > 0 {
		fmt.Fprintf(b, "\n  and %d more", o.More)
	}
}

// example is the variable of a token of a group, the preferred one when there is it.
func example(set *tokens.Set, group, preferred string) string {
	found := ""
	for _, t := range set.All() {
		if t.Path == group+"."+preferred {
			return "var(--" + t.Name + ")"
		}
		if found == "" && strings.HasPrefix(t.Path, group+".") {
			found = "var(--" + t.Name + ")"
		}
	}
	return found
}

// nextStep says what to do with what was adopted, naming variables that exist.
func nextStep(set *tokens.Set, components bool) string {
	var names []string
	for _, name := range []string{example(set, "color", "primary"), example(set, "radius", "lg"), example(set, "font", "sans")} {
		if name != "" {
			names = append(names, name)
		}
	}
	step := "write a board"
	if len(names) > 0 {
		step += " with " + strings.Join(names, ", ")
	}
	if components {
		step += ", drawing the components it needs as components/<name>.html (read the file of each first)"
	}
	if len(set.Themes()) > 0 {
		step += `; a frame takes "theme":"` + set.Themes()[0] + `"`
	}
	return step
}

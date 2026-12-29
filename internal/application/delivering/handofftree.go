package delivering

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// shownStyles are the styles that say how to lay an element out and paint it, in writing order.
var shownStyles = []struct{ property, short string }{
	{"display", "display"}, {"position", "position"}, {"flex-direction", "dir"}, {"grid-template-columns", "cols"},
	{"justify-content", "justify"}, {"align-items", "align"}, {"gap", "gap"}, {"padding", "pad"},
	{"margin", "margin"}, {"color", "color"}, {"background-color", "bg"}, {"background-image", "bg-image"},
	{"border-top", "border"}, {"border-radius", "radius"}, {"box-shadow", "shadow"}, {"opacity", "opacity"},
	{"font-family", "font"}, {"font-size", "size"}, {"font-weight", "weight"}, {"line-height", "leading"},
}

// shortName is the element part of an address.
func shortName(boardName, id string) string {
	return strings.TrimPrefix(id, boardName+"/")
}

func named(value Style) string {
	if value.Token != "" {
		return value.Token
	}
	if len(value.Value) > 48 {
		return value.Value[:45] + "..."
	}
	return value.Value
}

func stylesOf(e Measured) string {
	var parts []string
	for _, s := range shownStyles {
		value, ok := e.Styles[s.property]
		// A text style already says the font.
		if ok && (e.TextStyle == "" || !strings.HasPrefix(s.property, "font")) {
			parts = append(parts, s.short+"="+named(value))
		}
	}
	if e.TextStyle != "" {
		parts = append(parts, "text-style="+e.TextStyle)
	}
	return strings.Join(parts, " ")
}

func elementLine(boardName string, e Measured) string {
	line := strings.Repeat("  ", e.Depth) + shortName(boardName, e.ID) + " " + e.Tag
	if e.Component != "" {
		line += " [c-" + e.Component + "]"
	}
	if e.Hidden {
		return line + " (hidden)"
	}
	line += fmt.Sprintf(" %.0fx%.0f", e.Width, e.Height)
	if e.Text != "" {
		line += fmt.Sprintf(" %q", clip(e.Text, 60))
	}
	if styles := stylesOf(e); styles != "" {
		line += " " + styles
	}
	return line
}

func clip(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-3]) + "..."
}

// repeated is the position of an address inside a repeat, 0 for the first or none.
func repeated(id string) bool {
	i := strings.LastIndexByte(id, ':')
	return i >= 0 && id[i+1:] != "0"
}

const treeLimit = 160

// tree writes the elements of a frame. Entries of a repeat after the first are only counted.
func (w *Spec) tree(boardName string, frame canvas.Frame, layout Layout) {
	w.line("Elements (frame %s, %dx%d):", frame.ID, layout.Width, layout.Height)
	written, skipped := 0, 0
	for _, e := range layout.Elements {
		switch {
		case repeated(e.ID):
			skipped++
		case written < treeLimit:
			w.line("%s", elementLine(boardName, e))
			written++
		default:
			skipped++
		}
	}
	if skipped > 0 {
		w.line("(%d more elements: repeats of the above or past the limit; see boards/ in the package or call inspect)", skipped)
	}
}

// compared are the properties whose change between sizes a developer has to build.
var compared = []string{"display", "position", "flex-direction", "grid-template-columns", "gap", "padding", "font-size", "text-align"}

func difference(a, b Measured) []string {
	var changes []string
	if a.Hidden != b.Hidden {
		return []string{fmt.Sprintf("hidden %v → %v", a.Hidden, b.Hidden)}
	}
	for _, property := range compared {
		if from, to := named(a.Styles[property]), named(b.Styles[property]); from != to {
			changes = append(changes, fmt.Sprintf("%s %s → %s", property, orNone(from), orNone(to)))
		}
	}
	return changes
}

func orNone(value string) string {
	if value == "" {
		return "default"
	}
	return value
}

const differenceLimit = 30

// responsive lists what changes between the first frame and each frame of another size.
func (w *Spec) responsive(sc Screen, layouts []Layout) {
	if media := layouts[0].Media; len(media) > 0 {
		w.line("Its styles change at: %s", strings.Join(media, "; "))
	}
	for i := 1; i < len(layouts); i++ {
		if layouts[i].Width != layouts[0].Width {
			w.line("From %d wide to %d wide (%s):", layouts[0].Width, layouts[i].Width, sc.frames[i].ID)
			w.changes(differences(sc.board, [2]Layout{layouts[0], layouts[i]}))
		}
	}
}

func (w *Spec) changes(lines []string) {
	if len(lines) == 0 {
		w.line("- only widths stretch")
	}
	for _, line := range lines[:min(len(lines), differenceLimit)] {
		w.line("- %s", line)
	}
}

func differences(boardName string, layouts [2]Layout) []string {
	a, b := layouts[0], layouts[1]
	other := map[string]Measured{}
	for _, e := range b.Elements {
		other[e.ID] = e
	}
	var lines []string
	for _, e := range a.Elements {
		match, ok := other[e.ID]
		delete(other, e.ID)
		switch {
		case !ok:
			lines = append(lines, shortName(boardName, e.ID)+": not there")
		case len(difference(e, match)) > 0:
			lines = append(lines, shortName(boardName, e.ID)+": "+strings.Join(difference(e, match), ", "))
		}
	}
	for _, e := range b.Elements {
		if _, added := other[e.ID]; added {
			lines = append(lines, shortName(boardName, e.ID)+": only here")
		}
	}
	return lines
}

// rulesOf says when an element is there, what it repeats over and what it does.
func rulesOf(attrs []markup.Attr) string {
	var parts []string
	for _, a := range attrs {
		switch {
		case a.Name == "data-if":
			parts = append(parts, "shown if "+a.Value)
		case a.Name == "data-each":
			parts = append(parts, "one per "+a.Value)
		case a.Name == "data-model":
			parts = append(parts, "two-way bound to "+a.Value)
		case a.Name == "data-state":
			continue
		case strings.HasPrefix(a.Name, "data-on-"):
			parts = append(parts, strings.TrimPrefix(a.Name, "data-on-")+": "+a.Value)
		case strings.Contains(a.Value, "{{"):
			parts = append(parts, a.Name+"="+a.Value)
		}
	}
	return strings.Join(parts, "; ")
}

const motionLimit = 24

// animations writes what moves, from where to where and how.
func (w *Spec) animations(boardName string, layout Layout) {
	var lines []string
	for _, m := range layout.Animations {
		line := fmt.Sprintf("- %s: %s (%s) %s", shortName(boardName, m.ID), m.Name, m.Type, strings.Join(fromTo(m), ", "))
		line += fmt.Sprintf(" %.0fms %s", m.Duration, m.Easing)
		if m.Delay != 0 {
			line += fmt.Sprintf(" delay %.0fms", m.Delay)
		}
		switch {
		case m.Iterations < 0:
			line += " loops"
		case m.Iterations > 1:
			line += fmt.Sprintf(" ×%.0f", m.Iterations)
		}
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return
	}
	w.line("Animations:\n%s", strings.Join(lines[:min(len(lines), motionLimit)], "\n"))
}

// fromTo writes each animated property from its first to its last keyframe.
func fromTo(m Motion) []string {
	var parts []string
	for _, property := range m.Properties {
		if len(m.Keyframes) == 0 {
			parts = append(parts, property)
			continue
		}
		from, to := m.Keyframes[0][property], m.Keyframes[len(m.Keyframes)-1][property]
		parts = append(parts, fmt.Sprintf("%s %v → %v", property, from, to))
	}
	return parts
}

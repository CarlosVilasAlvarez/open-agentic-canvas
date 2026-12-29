package delivering

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// Spec writes the description of boards.
type Spec struct {
	strings.Builder
	now    *workspace.Snapshot
	canvas *canvas.Canvas
	react  bool
	// components are the ones the boards use, in order.
	components []string
}

func (w *Spec) line(format string, args ...any) {
	w.WriteString(fmt.Sprintf(format, args...) + "\n")
}

func (s *Service) describe(ctx context.Context, screens []Screen, react bool) (string, error) {
	now := s.deps.Workspace.Snapshot()
	c, err := now.Canvas()
	if err != nil {
		return "", err
	}
	w := &Spec{now: now, canvas: c, react: react}
	w.line("# Handoff: %s", cmpTitle(c.Title))
	w.line("Names below are element addresses (data-id). Values written as name (color-ink, space-4) are design tokens: see tokens.css; theme.css is the same for Tailwind 4.")
	if react {
		w.line("React: state → useState; computed → derived constant; data-if → conditional render; data-each → map with a key; data-model → controlled input; data-on-x → onX; go('b') → route to screen b.")
	}
	if err := w.tokens(); err != nil {
		return "", err
	}
	w.shared()
	for _, sc := range screens {
		if err := s.describeScreen(ctx, w, sc); err != nil {
			return "", err
		}
	}
	w.componentContracts()
	w.flows(screens)
	return w.String(), nil
}

func cmpTitle(title string) string {
	if title == "" {
		return "design"
	}
	return title
}

func (w *Spec) tokens() error {
	set, err := w.now.Tokens()
	if err != nil {
		return err
	}
	all, texts := set.All(), set.TextStyles()
	if len(all)+len(texts) == 0 {
		return nil
	}
	var values []string
	for _, t := range all {
		values = append(values, t.Name+"="+t.Resolved)
	}
	w.line("\n## Tokens\n%s", strings.Join(values, "; "))
	for _, t := range texts {
		w.line("text %s: %s %s/%s %s %s", t.Name, t.Font, t.Size, t.Line, t.Weight, t.Spacing)
	}
	for _, theme := range set.Themes() {
		var changed []string
		for _, t := range set.ThemeTokens(theme) {
			changed = append(changed, t.Name+"="+t.Resolved)
		}
		w.line("theme %s: %s", theme, strings.Join(changed, "; "))
	}
	return nil
}

func (w *Spec) shared() {
	app, err := w.now.App()
	if err != nil || len(app) == 0 {
		return
	}
	w.line("\n## State shared by all screens (app.*)")
	w.declarations(app)
}

// declarations lists state or props: a value, its choices or how it is computed.
func (w *Spec) declarations(declared map[string]any) {
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		w.line("- %s: %s", name, describeValue(declared[name]))
	}
}

func compact(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	if len(data) > 120 {
		return string(data[:117]) + "..."
	}
	return string(data)
}

func describeValue(value any) string {
	object, ok := value.(map[string]any)
	if ok {
		if is, computed := object["is"].(string); computed {
			return "computed = " + is
		}
		if initial, has := object["default"]; has {
			if values, choice := object["values"].([]any); choice {
				return compact(initial) + " (one of " + compact(values) + ")"
			}
			return compact(initial)
		}
	}
	return compact(value)
}

// describeScreen writes one board with all its frames.
func (s *Service) describeScreen(ctx context.Context, w *Spec, sc Screen) error {
	source, err := w.now.Board(sc.board)
	if err != nil {
		return err
	}
	w.line("\n## Screen %s", sc.board)
	w.context(sc)
	if len(source.State) > 0 {
		w.line("State:")
		w.declarations(source.State)
	}
	layouts := make([]Layout, len(sc.frames))
	for i, frame := range sc.frames {
		if layouts[i], err = s.deps.Measure.Measure(ctx, frame.ID); err != nil {
			return fmt.Errorf("measure %s: %w", frame.ID, err)
		}
	}
	w.tree(sc.board, sc.frames[0], layouts[0])
	w.responsive(sc, layouts)
	w.behaviour(source)
	w.links(source)
	w.animations(sc.board, layouts[0])
	if doc, err := w.now.Build(sc.frames[0]); err == nil {
		w.use(doc.Components)
	}
	return nil
}

func (w *Spec) use(components []string) {
	for _, name := range components {
		if !slices.Contains(w.components, name) {
			w.components = append(w.components, name)
		}
	}
}

// context says what the screen is for: the canvas titles and notes around its frames.
func (w *Spec) context(sc Screen) {
	for _, frame := range sc.frames {
		text := fmt.Sprintf("- frame %s: %s", frame.ID, frame.Size)
		if frame.Title != "" {
			text += " \"" + frame.Title + "\""
		}
		if len(frame.State) > 0 {
			text += " state " + compact(frame.State)
		}
		if frame.Theme != "" {
			text += " theme " + frame.Theme
		}
		w.line("%s", text)
	}
	for _, page := range w.canvas.Pages {
		for _, section := range page.Sections {
			w.sectionContext(section, sc)
		}
	}
}

func (w *Spec) sectionContext(section canvas.Section, sc Screen) {
	holds := func(f canvas.Frame) bool { return f.Board == sc.board }
	if !slices.ContainsFunc(section.Frames, holds) {
		return
	}
	w.line("Part of \"%s\"%s", section.Title, noted(section.Note))
	var others []string
	for _, f := range section.Frames {
		if !holds(f) {
			others = append(others, f.Board+" ("+f.Size+")")
		}
	}
	if len(others) > 0 {
		w.line("Next to it: %s", listOf(others, 8))
	}
}

func noted(note string) string {
	if note == "" {
		return ""
	}
	return ": " + note
}

// behaviour lists what appears, repeats and reacts, from the source.
func (w *Spec) behaviour(source *board.Board) {
	var lines []string
	for _, root := range source.Content {
		for node := range root.Elements() {
			if rules := rulesOf(node.Attrs); rules != "" {
				lines = append(lines, "- "+source.NameOf(node)+": "+rules)
			}
		}
	}
	if len(lines) > 0 {
		w.line("Behaviour:\n%s", strings.Join(lines, "\n"))
	}
}

func (w *Spec) links(source *board.Board) {
	for _, link := range source.Links {
		transition := ""
		if link.Transition != "" {
			transition = " (" + link.Transition + ")"
		}
		w.line("- link %s → %s%s", link.Element, link.Board, transition)
	}
}

func (w *Spec) componentContracts() {
	if len(w.components) == 0 {
		return
	}
	w.line("\n## Components")
	for _, name := range w.components {
		c, err := w.now.Component(name)
		if err != nil {
			continue
		}
		w.line("### c-%s", name)
		w.props(c)
		w.parts(c)
	}
}

func (w *Spec) props(c *board.Component) {
	for _, prop := range slices.Sorted(maps.Keys(c.Props)) {
		p := c.Props[prop]
		variants := ""
		if len(p.Values) > 0 {
			variants = " (variants " + compact(p.Values) + ")"
		}
		w.line("- prop %s: default %s%s", prop, compact(p.Default), variants)
	}
}

// parts writes what the elements of a component do and where its slots are.
func (w *Spec) parts(c *board.Component) {
	var slots []string
	for _, root := range c.Content {
		for node := range root.Elements() {
			if node.Tag == "slot" {
				slot, _ := node.Attr("name")
				slots = append(slots, cmpSlot(slot))
			}
			if rules := rulesOf(node.Attrs); rules != "" {
				w.line("- %s: %s", c.NameOf(node), rules)
			}
		}
	}
	if len(slots) > 0 {
		w.line("- slots: %s", strings.Join(slots, ", "))
	}
}

func cmpSlot(name string) string {
	if name == "" {
		return "children"
	}
	return name
}

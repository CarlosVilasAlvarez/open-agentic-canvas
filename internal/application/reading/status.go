package reading

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	problemsShown = 20
	// framesListed is the most frames that are told one by one without asking for their page.
	framesListed = 60
	closestPages = 5
)

// StatusInput asks for everything, or for one page.
type StatusInput struct {
	Page string `json:"page,omitempty" doc:"List only the frames of this page"`
}

// Page is a page with its frames or, on a big canvas, how many it has.
type Page struct {
	canvas.Page
	SectionCount int `json:"section_count,omitempty"`
	FrameCount   int `json:"frame_count,omitempty"`
}

// Component is a component and the props it takes.
type Component struct {
	Name  string   `json:"name"`
	Props []string `json:"props,omitempty"`
}

// Flow is a walkthrough and its length.
type Flow struct {
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
	Steps int    `json:"steps"`
}

// StatusOutput is everything there is, or one page of it.
type StatusOutput struct {
	Title      string              `json:"title,omitempty"`
	URL        string              `json:"url"`
	Rev        int                 `json:"rev"`
	Pages      []Page              `json:"pages"`
	Boards     []string            `json:"boards,omitempty"`
	BoardCount int                 `json:"board_count,omitempty"`
	Unplaced   []string            `json:"unplaced,omitempty"`
	Components []Component         `json:"components,omitempty"`
	Flows      []Flow              `json:"flows,omitempty"`
	Problems   []workspace.Problem `json:"problems,omitempty"`
	// Notes counts what the person has asked for on the canvas and is not done.
	Notes int `json:"notes,omitempty"`
}

func (s *Service) withoutBrowser() []workspace.Problem {
	if s.deps.Browser == nil {
		return nil
	}
	var f *fault.Error
	if !errors.As(s.deps.Browser(), &f) {
		return nil
	}
	return []workspace.Problem{{Code: f.Code, Message: f.Message, Fix: f.Fix}}
}

// Status describes the design. A big canvas is summarized, so that it costs little to start with.
func (s *Service) Status(_ context.Context, in StatusInput) (StatusOutput, error) {
	now := s.deps.Workspace.Snapshot()
	open := 0
	if s.deps.OpenNotes != nil {
		open = s.deps.OpenNotes()
	}
	if in.Page != "" {
		out, err := s.page(now, in.Page)
		out.Notes = open
		return out, err
	}
	out := StatusOutput{
		URL: s.deps.ViewerURL(), Rev: now.Rev, Boards: now.Names(workspace.Boards), Problems: append(s.withoutBrowser(), now.Problems()...), Notes: open,
	}
	// A broken canvas.json is one of the problems: everything else is still told.
	if c, err := now.Canvas(); err == nil {
		out.Title, out.Pages = c.Title, whole(c.Pages)
		out.Unplaced = slices.DeleteFunc(slices.Clone(out.Boards), func(name string) bool { return len(c.FramesOf(name)) > 0 })
	}
	out.Components = components(now)
	out.Flows = flows(now)
	if frames(out.Pages) > framesListed {
		out.summarize()
	}
	return out, nil
}

func (s *Service) page(now *workspace.Snapshot, id string) (StatusOutput, error) {
	c, err := now.Canvas()
	if err != nil {
		return StatusOutput{}, fmt.Errorf("read the canvas: %w", err)
	}
	var ids []string
	for _, page := range c.Pages {
		if page.ID == id {
			return StatusOutput{Title: c.Title, URL: s.deps.ViewerURL(), Rev: now.Rev, Pages: []Page{{Page: page}}}, nil
		}
		ids = append(ids, page.ID)
	}
	return StatusOutput{}, fault.Newf(fault.NotFound, "canvas.missing", "there is no page %q", id).
		WithFix("Closest names: %s", strings.Join(target.Closest(id, ids, closestPages), ", "))
}

func whole(pages []canvas.Page) []Page {
	all := make([]Page, len(pages))
	for i, page := range pages {
		all[i] = Page{Page: page}
	}
	return all
}

func frames(pages []Page) int {
	count := 0
	for _, page := range pages {
		for _, section := range page.Sections {
			count += len(section.Frames)
		}
	}
	return count
}

// summarize puts numbers in the place of frames and boards.
func (o *StatusOutput) summarize() {
	for i, page := range o.Pages {
		o.Pages[i] = Page{
			Page:         canvas.Page{ID: page.ID, Title: page.Title},
			SectionCount: len(page.Sections), FrameCount: frames(o.Pages[i : i+1]),
		}
	}
	o.BoardCount, o.Boards = len(o.Boards), nil
}

func components(now *workspace.Snapshot) []Component {
	var found []Component
	for _, name := range now.Names(workspace.Components) {
		component := Component{Name: name}
		if parsed, err := now.Component(name); err == nil {
			component.Props = slices.Sorted(maps.Keys(parsed.Props))
		}
		found = append(found, component)
	}
	return found
}

func flows(now *workspace.Snapshot) []Flow {
	var found []Flow
	for _, name := range now.Names(workspace.Flows) {
		flow := Flow{ID: name}
		if parsed, err := now.Flow(name); err == nil {
			flow.Title, flow.Steps = parsed.Title, len(parsed.Steps)
		}
		found = append(found, flow)
	}
	return found
}

// frameLine says what sets a frame apart from a plain frame of the board it is named after.
func frameLine(f canvas.Frame) string {
	parts := []string{f.ID}
	if f.Board != f.ID {
		parts = append(parts, f.Board)
	}
	parts = append(parts, f.Size)
	for _, name := range slices.Sorted(maps.Keys(f.State)) {
		value, err := json.Marshal(f.State[name])
		if err != nil {
			value = fmt.Append(nil, f.State[name])
		}
		parts = append(parts, name+"="+strings.Trim(string(value), `"`))
	}
	if f.Theme != "" {
		parts = append(parts, "theme="+f.Theme)
	}
	if f.Title != "" {
		parts = append(parts, fmt.Sprintf("%q", f.Title))
	}
	return strings.Join(parts, " ")
}

func labelled(title, id string) string {
	if title == "" || title == id {
		return id
	}
	return fmt.Sprintf("%s (%s)", title, id)
}

func writeCanvas(b *strings.Builder, pages []Page) {
	b.WriteString("canvas\n")
	for _, page := range pages {
		fmt.Fprintf(b, "  page %s", labelled(page.Title, page.ID))
		if page.FrameCount > 0 {
			fmt.Fprintf(b, ": %d frames in %d sections", page.FrameCount, page.SectionCount)
		}
		b.WriteByte('\n')
		for _, section := range page.Sections {
			fmt.Fprintf(b, "    %s\n", labelled(section.Title, section.ID))
			for _, frame := range section.Frames {
				fmt.Fprintf(b, "      %s\n", frameLine(frame))
			}
		}
	}
}

func list[T any](b *strings.Builder, heading string, items []T, name func(T) string) {
	if len(items) == 0 {
		return
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = name(item)
	}
	fmt.Fprintf(b, "%s %d: %s\n", heading, len(items), strings.Join(names, ", "))
}

func (c Component) line() string {
	if len(c.Props) == 0 {
		return c.Name
	}
	return fmt.Sprintf("%s(%s)", c.Name, strings.Join(c.Props, ", "))
}

func writeProblems(b *strings.Builder, problems []workspace.Problem) {
	if len(problems) == 0 {
		return
	}
	fmt.Fprintf(b, "problems %d\n", len(problems))
	for _, p := range problems[:min(len(problems), problemsShown)] {
		b.WriteString("  " + p.Message)
		if p.Fix != "" {
			b.WriteString(" → " + p.Fix)
		}
		b.WriteByte('\n')
	}
	if rest := len(problems) - problemsShown; rest > 0 {
		fmt.Fprintf(b, "  … %d more\n", rest)
	}
}

// Text is the design at a glance, the canvas as an indented list.
func (o StatusOutput) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · rev %d · %s\n", cmp.Or(o.Title, "untitled"), o.Rev, o.URL)
	if o.Notes > 0 {
		fmt.Fprintf(&b, "open notes of the person %d: read them with notes\n", o.Notes)
	}
	writeCanvas(&b, o.Pages)
	plain := func(s string) string { return s }
	if o.BoardCount > 0 {
		fmt.Fprintf(&b, "boards %d: give status a page to list its frames, or use find\n", o.BoardCount)
	}
	list(&b, "boards", o.Boards, plain)
	list(&b, "not on the canvas", o.Unplaced, plain)
	list(&b, "components", o.Components, Component.line)
	list(&b, "flows", o.Flows, func(f Flow) string { return fmt.Sprintf("%s (%d steps)", f.ID, f.Steps) })
	writeProblems(&b, o.Problems)
	return b.String()
}

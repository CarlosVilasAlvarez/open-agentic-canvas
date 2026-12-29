package reading

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace/target"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const (
	codeFind  = "find.input"
	findLimit = 20
)

type FindInput struct {
	Text      string `json:"text,omitempty" doc:"Text it shows or is labelled with, ignoring case and accents"`
	Role      string `json:"role,omitempty" doc:"button, link, heading, textbox, checkbox, image, list..."`
	Tag       string `json:"tag,omitempty" doc:"HTML tag, or c-<component>"`
	Component string `json:"component,omitempty" doc:"Name of a component: finds its instances"`
	Token     string `json:"token,omitempty" doc:"A token or text style it is styled with, such as accent or space-4"`
	Area      string `json:"area,omitempty" doc:"Place in the frame: top, bottom, left, right, center, or two such as top right"`
	In        string `json:"in,omitempty" doc:"Look only in this frame, board, component or element"`
	Limit     int    `json:"limit,omitempty" doc:"Most results (default 20)"`
}

type Match struct {
	Address string      `json:"address"`
	Role    string      `json:"role,omitempty"`
	Tag     string      `json:"tag"`
	Text    string      `json:"text,omitempty"`
	Frame   string      `json:"frame,omitempty"`
	Box     *ports.Rect `json:"box,omitempty"`
}

type FindOutput struct {
	Matches []Match `json:"matches"`
	Total   int     `json:"total"`
}

func (o FindOutput) Text() string {
	if o.Total == 0 {
		return "nothing matches\n"
	}
	var b strings.Builder
	for _, m := range o.Matches {
		b.WriteString(m.Address + "  " + m.kind())
		if m.Box != nil {
			r := func(v float64) int { return int(math.Round(v)) }
			fmt.Fprintf(&b, "  (frame %s %d,%d %dx%d)", m.Frame, r(m.Box.X), r(m.Box.Y), r(m.Box.Width), r(m.Box.Height))
		}
		b.WriteByte('\n')
	}
	if rest := o.Total - len(o.Matches); rest > 0 {
		fmt.Fprintf(&b, "… %d more: narrow it or raise limit\n", rest)
	}
	return b.String()
}

func (m Match) kind() string {
	kind := m.Role
	if kind == "" {
		kind = m.Tag
	}
	if m.Text != "" {
		kind += " " + strconv.Quote(m.Text)
	}
	return kind
}

func checkFind(in FindInput) error {
	if in.Text+in.Role+in.Tag+in.Component+in.Token+in.Area == "" {
		return fault.New(fault.Invalid, codeFind, "nothing to look for", "Send text, role, tag, component, token or area")
	}
	_, err := parseArea(in.Area)
	return err
}

func (s *Service) Find(ctx context.Context, in FindInput) (FindOutput, error) {
	matches, err := s.matching(ctx, in)
	if err != nil {
		return FindOutput{}, err
	}
	limit := in.Limit
	if limit <= 0 {
		limit = findLimit
	}
	return FindOutput{Matches: matches[:min(len(matches), limit)], Total: len(matches)}, nil
}

func (s *Service) matching(ctx context.Context, in FindInput) ([]Match, error) {
	if err := checkFind(in); err != nil {
		return nil, err
	}
	now := s.deps.Workspace.Snapshot()
	covered, err := scopeOf(now, in.In)
	if err != nil {
		return nil, err
	}
	query := newQuery(in, covered.under)
	groups := query.inBoards(now, covered)
	if in.Area != "" {
		// Components have no frame, so they are left out when a place in one is asked for.
		return s.restrict(ctx, groups, in.Area)
	}
	all := []Match{}
	for _, g := range groups {
		all = append(all, g.matches...)
	}
	if covered.withComponents {
		for _, name := range covered.components {
			all = append(all, query.search(componentFacts(now, name))...)
		}
	}
	return all, nil
}

type group struct {
	shownAs string
	matches []Match
}

func (q query) inBoards(now *workspace.Snapshot, covered scope) []group {
	var groups []group
	for _, name := range covered.boards {
		if matches := q.search(boardFacts(now, name)); len(matches) > 0 {
			groups = append(groups, group{covered.shownAs(name), matches})
		}
	}
	return groups
}

func (s *Service) restrict(ctx context.Context, groups []group, area string) ([]Match, error) {
	kept := []Match{}
	for _, g := range groups {
		frame, err := frameOf(s.deps.Workspace.Snapshot(), g.shownAs)
		if err != nil {
			return nil, err
		}
		shown, err := s.locate(ctx, frame, area)
		if err != nil {
			return nil, err
		}
		kept = append(kept, shown.keep(g.matches)...)
	}
	return kept, nil
}

type scope struct {
	boards, components []string
	// withComponents also searches component sources, not only their uses.
	withComponents bool
	under, frame   string
}

func (s scope) shownAs(board string) string {
	if s.frame != "" {
		return s.frame
	}
	return board
}

func scopeOf(now *workspace.Snapshot, in string) (scope, error) {
	covered := scope{components: now.Names(workspace.Components)}
	if in == "" {
		covered.boards, covered.withComponents = now.Names(workspace.Boards), true
		return covered, nil
	}
	found, err := target.Resolve(now, in)
	if err != nil {
		return scope{}, err
	}
	if found.Frame != nil {
		covered.frame = found.Frame.ID
	}
	switch found.Kind {
	case workspace.Boards:
		covered.boards = []string{found.Name}
	case workspace.Components:
		covered.components, covered.withComponents = []string{found.Name}, true
	default:
		return scope{}, fault.Newf(fault.Invalid, codeFind, "%s has no elements", found.Path).WithFix("Send a board, frame or component in in")
	}
	if found.Element != "" {
		covered.under = found.Name + "/" + found.Element
	}
	return covered, nil
}

func frameOf(now *workspace.Snapshot, name string) (canvas.Frame, error) {
	if c, err := now.Canvas(); err == nil {
		if frames := c.FramesOf(name); len(frames) > 0 {
			if _, isFrame := c.Frame(name); !isFrame {
				return frames[0], nil
			}
		}
	}
	return now.Frame(name)
}

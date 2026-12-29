package rendering

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	codeTarget  = "render.target"
	codeState   = "render.state"
	codeTheme   = "render.theme"
	codeElement = "element.missing"
)

// overrides change how a frame is shown for one request.
type overrides struct {
	size, theme string
	state       map[string]any
}

// view is what is looked at: a built frame, and perhaps one element of it.
type view struct {
	frame canvas.Frame
	doc   *workspace.Document
	// element is the address of the element asked for, empty for the whole frame.
	element string
	// rev is the revision it is shown at, 0 for the design as it is now.
	rev int
}

// view finds what a target shows, with the overrides applied to its frame.
func (s *Service) view(now *workspace.Snapshot, name string, o overrides) (view, error) {
	found, err := target.Resolve(now, name)
	if err != nil {
		return view{}, err
	}
	if found.Kind != workspace.Boards {
		return view{}, fault.Newf(fault.Invalid, codeTarget, "%s cannot be rendered on its own", name).
			WithFix("Send a frame, a board or one of their elements; find component=<name> lists where a component is used")
	}
	id := found.Name
	if found.Frame != nil {
		id = found.Frame.ID
	}
	frame, err := now.Frame(id)
	if err != nil {
		return view{}, err
	}
	if err := o.check(now); err != nil {
		return view{}, err
	}
	frame, err = apply(now, frame, o)
	if err != nil {
		return view{}, err
	}
	doc, err := now.Build(frame)
	if err != nil {
		return view{}, err
	}
	v := view{frame: frame, doc: doc}
	if found.Element != "" {
		v.element, err = elementOf(doc, frame.Board+"/"+found.Element)
	}
	return v, err
}

// check refuses a size or theme that does not exist.
func (o overrides) check(now *workspace.Snapshot) error {
	if o.size != "" {
		if _, err := canvas.ParseSize(o.size); err != nil {
			return err
		}
	}
	if o.theme != "" {
		return checkTheme(now, o.theme)
	}
	return nil
}

func apply(now *workspace.Snapshot, frame canvas.Frame, o overrides) (canvas.Frame, error) {
	frame.Size, frame.Theme = cmp.Or(o.size, frame.Size), cmp.Or(o.theme, frame.Theme)
	if len(o.state) == 0 {
		return frame, nil
	}
	if err := checkOverride(now, frame.Board, o.state); err != nil {
		return frame, err
	}
	state := map[string]any{}
	maps.Copy(state, frame.State)
	maps.Copy(state, o.state)
	frame.State = state
	return frame, nil
}

func checkTheme(now *workspace.Snapshot, theme string) error {
	set, err := now.Tokens()
	if err != nil {
		return err
	}
	if slices.Contains(set.Themes(), theme) {
		return nil
	}
	known := strings.Join(set.Themes(), ", ")
	if known == "" {
		known = "none: add themes to tokens.json first"
	}
	return fault.Newf(fault.Invalid, codeTheme, "there is no theme %q", theme).WithFix("Themes: %s", known)
}

// checkOverride refuses what the board does not take, which would change nothing or show what
// cannot be.
func checkOverride(now *workspace.Snapshot, name string, state map[string]any) error {
	b, err := now.Board(name)
	if err != nil {
		return err
	}
	app, err := now.App()
	if err != nil {
		return err
	}
	if refused := b.Refused(state, app); len(refused) > 0 {
		return fault.Newf(fault.Invalid, codeState, "%s", refused[0].Message).WithFix("%s", refused[0].Fix)
	}
	return nil
}

// elementOf checks that the frame has the element, so that a wrong name is told before any page is
// opened.
func elementOf(doc *workspace.Document, address string) (string, error) {
	var names []string
	for _, root := range doc.Content {
		for node := range root.Elements() {
			name := addressOf(node)
			if board.Bare(name) == board.Bare(address) {
				return address, nil
			}
			names = append(names, name)
		}
	}
	closest := target.Closest(address, names, 3)
	return "", fault.Newf(fault.NotFound, codeElement, "there is no element %q", address).
		WithFix("Closest names: %s", strings.Join(closest, ", "))
}

func addressOf(node *markup.Node) string {
	address, _ := node.Attr(board.AddressAttr)
	return address
}

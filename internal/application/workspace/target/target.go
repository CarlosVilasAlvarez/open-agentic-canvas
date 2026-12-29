// Package target turns the string an agent uses to point at something into the file and element it
// means. Reading, editing and rendering share it, so a name means the same everywhere.
package target

import (
	"path"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeMissing = "target.missing"
	codeName    = "target.name"

	componentPrefix = "c-"
	// closestCount is how many names a fault suggests.
	closestCount = 3
)

// Target is what a target string points at.
type Target struct {
	// Kind is zero for plain files, such as tokens.json or an asset.
	Kind workspace.Kind
	// Name is the board, component or flow, empty for plain files.
	Name string
	// Path is where the file lives inside design/.
	Path string
	// Element is the part after the file, such as "pay" or "pay/label".
	Element string
	// Frame is set when the first part is the id of a frame.
	Frame *canvas.Frame
}

func named(kind workspace.Kind, name, element string) Target {
	return Target{Kind: kind, Name: name, Path: kind.Path(name), Element: element}
}

// fixed tells whether a path is one of the files that have their own place. They resolve even
// before they exist, because they have a meaning when empty.
func fixed(p string) bool {
	switch p {
	case workspace.CanvasFile, workspace.TokensFile, workspace.StylesFile, workspace.AppFile:
		return true
	}
	return false
}

var families = []workspace.Kind{workspace.Boards, workspace.Components, workspace.Flows}

// familyOf reads a path of a board, component or flow, such as boards/cart.html.
func familyOf(p string) (workspace.Kind, string, bool) {
	for _, kind := range families {
		dir, extension := path.Split(kind.Path(""))
		rest, ok := strings.CutPrefix(p, dir)
		name, hasExtension := strings.CutSuffix(rest, extension)
		if ok && hasExtension && canvas.ValidName(name) {
			return kind, name, true
		}
	}
	return workspace.Kind{}, "", false
}

func isPath(target string) bool {
	head, _, nested := strings.Cut(target, "/")
	if !nested {
		return fixed(target)
	}
	return head == "boards" || head == "components" || head == "flows" || head == "assets"
}

// Resolve finds an existing file, and the element part when there is one.
func Resolve(s *workspace.Snapshot, target string) (Target, error) {
	if target == "" {
		return Target{}, fault.New(fault.Invalid, codeName, "the target is empty",
			"Send a board (cart), an element (cart/pay), a component (c-button) or a path (tokens.json)")
	}
	if fixed(target) || isPath(target) {
		return resolvePath(s, target)
	}
	head, element, _ := strings.Cut(target, "/")
	if found, ok := component(s, head, element); ok {
		return found, nil
	}
	return resolveBoard(s, head, element)
}

func resolvePath(s *workspace.Snapshot, p string) (Target, error) {
	kind, name, inFamily := familyOf(p)
	found := Target{Path: p}
	if inFamily {
		found = named(kind, name, "")
	}
	if _, ok := s.File(p); ok || fixed(p) {
		return found, nil
	}
	dir, _, _ := strings.Cut(p, "/")
	missing := fault.Newf(fault.NotFound, "file.missing", "there is no file %s", p)
	if inFamily {
		missing = fault.Newf(fault.NotFound, kind.Name+".missing", "there is no file %s", p)
	}
	return Target{}, suggest(missing, p, s.Paths(dir+"/"), "Create it with write "+p)
}

func component(s *workspace.Snapshot, head, element string) (Target, bool) {
	name, ok := strings.CutPrefix(head, componentPrefix)
	if !ok {
		return Target{}, false
	}
	if _, exists := s.File(workspace.Components.Path(name)); !exists {
		return Target{}, false
	}
	return named(workspace.Components, name, element), true
}

// resolveBoard reads the head as a frame id first, as Snapshot.Frame does, then as a board.
func resolveBoard(s *workspace.Snapshot, head, element string) (Target, error) {
	c, err := s.Canvas()
	if err != nil {
		// A broken canvas.json must not hide the boards: it is repaired by naming them.
		c = &canvas.Canvas{}
	}
	if frame, ok := c.Frame(head); ok {
		found := named(workspace.Boards, frame.Board, element)
		found.Frame = &frame
		if _, exists := s.File(found.Path); !exists {
			return Target{}, s.Missing(workspace.Boards, frame.Board)
		}
		return found, nil
	}
	if _, ok := s.File(workspace.Boards.Path(head)); ok {
		return named(workspace.Boards, head, element), nil
	}
	return Target{}, unknown(s, c, head)
}

// unknown says that nothing is called head, and what is called something like it.
func unknown(s *workspace.Snapshot, c *canvas.Canvas, head string) error {
	code, what := codeMissing, "board, frame or component"
	if strings.HasPrefix(head, componentPrefix) {
		code, what = "component.missing", "component"
	}
	names := s.Names(workspace.Boards)
	for _, f := range c.Frames() {
		if !slices.Contains(names, f.ID) {
			names = append(names, f.ID)
		}
	}
	for _, name := range s.Names(workspace.Components) {
		names = append(names, componentPrefix+name)
	}
	for _, name := range s.Names(workspace.Flows) {
		names = append(names, workspace.Flows.Path(name))
	}
	missing := fault.Newf(fault.NotFound, code, "there is no %s %q", what, head)
	return suggest(missing, head, names, "The design is empty: create a board with write "+head)
}

// suggest adds the closest names to a fault, or what to do when there are none.
func suggest(missing *fault.Error, want string, names []string, none string) *fault.Error {
	if len(names) == 0 {
		return missing.WithFix("%s", none)
	}
	return missing.WithFix("Closest names: %s", strings.Join(Closest(want, names, closestCount), ", "))
}

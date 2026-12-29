package editing

import (
	"context"
	"regexp"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	codeRename = "rename.target"
	codeExists = "rename.exists"
	codeTo     = "rename.name"
)

var elementName = regexp.MustCompile(`^[A-Za-z0-9][\w-]*$`)

// RenameInput renames something and what refers to it.
type RenameInput struct {
	Target string `json:"target" required:"true" doc:"board (cart), component (c-button), flow (flows/buy.json) or element (cart/pay)"`
	To     string `json:"to" required:"true" doc:"the new name, without path: receipt, c-action or pay-now"`
}

// RenameOutput lists the files that changed.
type RenameOutput = Output

// Rename renames a board, component, flow or element and everything that refers to it.
func (s *Service) Rename(ctx context.Context, in RenameInput) (RenameOutput, error) {
	snapshot := s.workspace.Snapshot()
	found, err := target.Resolve(snapshot, in.Target)
	if err != nil {
		return Output{}, err
	}
	b := newBatch(snapshot)
	rename := renameFile
	if found.Element != "" {
		in.To = strings.TrimPrefix(in.To, strings.TrimSuffix(in.Target, found.Element))
		rename = renameElement
	} else if err := whole(in.Target, found); err != nil {
		return Output{}, err
	}
	if err := rename(b, found, in.To); err != nil {
		return Output{}, err
	}
	out, err := s.commit(ctx, "rename", in.Target+" to "+in.To, b.changes())
	if err == nil && found.Element == "" && found.Kind == workspace.Boards {
		renamed, _ := target.ResolveNew(in.To)
		out.ChangedFrames = s.framesOf(renamed.Name)
	}
	return out, err
}

// framesOf lists the frames of a board as the design is now.
func (s *Service) framesOf(board string) []string {
	current, err := s.workspace.Snapshot().Canvas()
	if err != nil {
		return nil
	}
	var ids []string
	for _, f := range current.FramesOf(board) {
		ids = append(ids, f.ID)
	}
	return ids
}

// newName reads the name that a file of the kind gets, from a name or a path.
func newName(b *batch, kind workspace.Kind, to string) (string, error) {
	name := to
	if kind == workspace.Components {
		name = strings.TrimPrefix(to, "c-")
	}
	if path, err := target.ResolveNew(to); err == nil && path.Kind == kind {
		name = path.Name
	}
	if !canvas.ValidName(name) || kind == workspace.Boards && strings.HasPrefix(name, "c-") {
		return "", fault.Newf(fault.Invalid, codeTo, "%q cannot name a %s", to, kind.Name).
			WithFix("Use lowercase letters, digits and -; boards cannot start with c-")
	}
	if b.has(kind.Path(name)) {
		return "", fault.Newf(fault.Conflict, codeExists, "there is already a %s %q", kind.Name, name).
			WithFix("Choose another name, or delete %s first", kind.Path(name))
	}
	return name, nil
}

// whole checks that a target names a whole board, component or flow, as rename and copy need.
func whole(sent string, found target.Target) error {
	if found.Kind == (workspace.Kind{}) {
		return fault.Newf(fault.Invalid, codeRename, "%s is not a board, component, flow or element", sent).
			WithFix("Write the new file and delete the old one")
	}
	if found.Frame != nil && sent != found.Name && sent != found.Path {
		return fault.Newf(fault.Invalid, codeRename, "%s is a frame of the board %s", sent, found.Name).
			WithFix("Send %s, or retitle the frame with canvas update-frame", found.Name)
	}
	return nil
}

func renameFile(b *batch, found target.Target, to string) error {
	name, err := newName(b, found.Kind, to)
	if err != nil {
		return err
	}
	if err := referable(b, found); err != nil {
		return err
	}
	path := found.Kind.Path(name)
	b.put(path, b.text(found.Path))
	b.remove(found.Path)
	switch found.Kind {
	case workspace.Boards:
		return renameBoard(b, found.Name, name)
	case workspace.Components:
		return renameTags(b, "c-"+found.Name, "c-"+name)
	}
	return nil
}

// referable refuses a rename when a file that may refer to the old name cannot be read.
func referable(b *batch, found target.Target) error {
	switch found.Kind {
	case workspace.Boards:
		return b.readableFlows(found.Name)
	case workspace.Components:
		return b.readableMarkup("c-" + found.Name)
	}
	return nil
}

// renameBoard updates the links, frames and flows that lead to a board.
func renameBoard(b *batch, from, to string) error {
	if err := relink(b, from, to); err != nil {
		return err
	}
	names := map[string]string{from: to}
	if err := reframe(b, from, names); err != nil {
		return err
	}
	redirect(b, from, names)
	return nil
}

func relink(b *batch, from, to string) error {
	// A board that links to itself was also copied to its new path, where it is edited.
	for _, path := range b.sources() {
		if err := b.edit(path, renamed(b.text(path), to, linkPatterns(from)...)); err != nil {
			return err
		}
	}
	return nil
}

// reframe points the frames of a board to its new name and adds the ids that change to names.
func reframe(b *batch, from string, names map[string]string) error {
	current, err := b.snapshot.Canvas()
	if err != nil {
		return err
	}
	if len(current.FramesOf(from)) == 0 {
		return nil
	}
	next := current.Clone()
	next.RenameBoard(from, names[from])
	is := next.Frames()
	for i, was := range current.Frames() {
		if was.Board == from && was.ID != is[i].ID {
			names[was.ID] = is[i].ID
		}
	}
	b.put(workspace.CanvasFile, string(next.Encode()))
	return nil
}

// redirect updates where flows start, go and expect to be. A flow starts at a board or a frame,
// but only a board can be gone to or expected: the rest are elements, as is whatever is expected
// to say a text.
func redirect(b *batch, from string, names map[string]string) {
	board := map[string]string{from: names[from]}
	b.eachFlow(func(flow *jsonfile.Object) bool {
		changed := replaceFields(flow, names, "start")
		for _, step := range steps(flow) {
			keys := []string{"go", "expect"}
			if field(step, "text") != "" {
				keys = keys[:1]
			}
			changed = replaceFields(step, board, keys...) || changed
		}
		return changed
	})
}

// renameTags renames the instances of a component.
func renameTags(b *batch, from, to string) error {
	for _, path := range b.sources() {
		if err := b.edit(path, tagEdits(path, b.text(path), from, to)); err != nil {
			return err
		}
	}
	return nil
}

// tagEdits renames the open and close tags of a file that can be read.
func tagEdits(path, text, from, to string) []markup.Edit {
	doc, err := markup.Parse(path, text)
	if err != nil {
		return nil
	}
	var edits []markup.Edit
	for node := range doc.Elements() {
		if node.Tag != from {
			continue
		}
		edits = append(edits, markup.Edit{Start: node.Start + 1, End: node.Start + 1 + len(from), Text: to})
		if node.CloseStart < node.End {
			at := node.CloseStart + len("</")
			edits = append(edits, markup.Edit{Start: at, End: at + len(from), Text: to})
		}
	}
	return edits
}

// renameElement gives an element a new data-id and updates the actions and flows that use it.
func renameElement(b *batch, found target.Target, to string) error {
	parsed, _, err := found.File(b.snapshot)
	if err != nil {
		return err
	}
	node, err := found.Find(b.snapshot, found.Element)
	if err != nil {
		return err
	}
	if err := freeElement(parsed, node, to); err != nil {
		return err
	}
	from := parsed.NameOf(node)
	if err := b.readableFlows(from); err != nil {
		return err
	}
	d := newDraft(b.snapshot, found, b.text(found.Path))
	if err := d.apply(Change{At: from, Attrs: map[string]any{"data-id": to}}); err != nil {
		return err
	}
	d.pin()
	b.put(found.Path, d.src)
	if err := b.edit(found.Path, renamed(d.src, to, call("scroll|focus|replay", from))); err != nil {
		return err
	}
	return renameSteps(b, elementRename{b.snapshot, found, from, to, instancesOf(b.snapshot)})
}

// renameSteps updates the steps of flows that act on the element.
func renameSteps(b *batch, renamed elementRename) error {
	c, err := b.snapshot.Canvas()
	if err != nil {
		return err
	}
	frames := map[string]string{}
	for _, f := range c.Frames() {
		frames[f.ID] = f.Board
	}
	b.eachFlow(func(flow *jsonfile.Object) bool {
		walk := boardWalk{snapshot: b.snapshot, frames: frames}
		walk.enter(field(flow, "start"))
		changed := false
		for _, step := range steps(flow) {
			on := walk.board
			walk.pass(step)
			changed = renamed.step(on, step) || changed
		}
		return changed
	})
	return nil
}

// freeElement refuses a name that another element has or that is not one.
func freeElement(parsed target.Source, node *markup.Node, to string) error {
	if other, taken := parsed.Element(to); taken && other != node {
		return fault.Newf(fault.Conflict, codeExists, "there is already an element %q", to).
			WithFix("Choose a name that no element of the file has")
	}
	if !elementName.MatchString(to) {
		return fault.Newf(fault.Invalid, codeTo, "%q cannot name an element", to).
			WithFix("Use letters, digits and -, without the board: pay-now")
	}
	return nil
}

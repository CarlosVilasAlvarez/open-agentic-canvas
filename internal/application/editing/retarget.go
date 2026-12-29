package editing

import (
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const codeUnreadable = "rename.unreadable"

// elementRename is a new name for an element of one board or component.
type elementRename struct {
	snapshot *workspace.Snapshot
	file     target.Target
	from, to string
	// instances is the component file of each element that is an instance, by file and element.
	instances map[string]string
}

// address rewrites what a step on a board says, such as box/pay/label or more:1. Each part is a
// name in the file that the part before it is an instance of.
func (r elementRename) address(boardName, address string) string {
	rest, whole := strings.CutPrefix(address, boardName+"/")
	parts := strings.Split(rest, "/")
	path := workspace.Boards.Path(boardName)
	for i := range parts {
		element, _, _ := strings.Cut(parts[i], ":")
		if path == r.file.Path && element == r.from {
			parts[i] = r.to + strings.TrimPrefix(parts[i], element)
		}
		path = r.instances[path+" "+element]
	}
	rewritten := strings.Join(parts, "/")
	if whole {
		return boardName + "/" + rewritten
	}
	return rewritten
}

// instancesOf lists the instances that the boards and components have.
func instancesOf(s *workspace.Snapshot) map[string]string {
	found := map[string]string{}
	for _, path := range append(s.Paths(boardsDir), s.Paths(componentsDir)...) {
		file, err := target.ResolveNew(path)
		if err != nil {
			continue
		}
		source, _, err := file.File(s)
		if err != nil {
			continue // What cannot be read has no elements to name.
		}
		for _, element := range source.Names() {
			node, _ := source.Element(element)
			if used, ok := board.IsComponent(node); ok {
				found[path+" "+element] = workspace.Components.Path(used)
			}
		}
	}
	return found
}

// step rewrites the addresses of one step taken on a board. What is expected can also be a board,
// which keeps its name.
func (r elementRename) step(boardName string, step *jsonfile.Object) bool {
	changed := false
	for _, key := range []string{"tap", "type", "scroll", "expect"} {
		was := field(step, key)
		if was == "" || key == "expect" && r.isBoard(was) {
			continue
		}
		if is := r.address(boardName, was); is != was {
			step.Set(key, is)
			changed = true
		}
	}
	return changed
}

func (r elementRename) isBoard(name string) bool {
	_, ok := r.snapshot.File(workspace.Boards.Path(name))
	return ok
}

func unreadable(path, name string) error {
	return fault.Newf(fault.Conflict, codeUnreadable, "%s cannot be read and mentions %s, so it would not be renamed there", path, name).
		WithFix("Repair %s first (edit with find and replace, or write it), or delete it", path)
}

// readableMarkup refuses to rename a tag that a file which cannot be read uses.
func (b *batch) readableMarkup(tag string) error {
	for _, path := range b.sources() {
		text := b.text(path)
		if _, err := markup.Parse(path, text); err != nil && strings.Contains(text, "<"+tag) {
			return unreadable(path, tag)
		}
	}
	return nil
}

// readableFlows refuses a rename that a flow which cannot be read may need.
func (b *batch) readableFlows(name string) error {
	for _, path := range b.snapshot.Paths(flowsDir) {
		if !b.has(path) {
			continue
		}
		text := b.text(path)
		if _, err := jsonfile.Decode([]byte(text)); err != nil && strings.Contains(text, name) {
			return unreadable(path, name)
		}
	}
	return nil
}

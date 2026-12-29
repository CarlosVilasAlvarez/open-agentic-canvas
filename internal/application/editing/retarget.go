package editing

import (
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace/target"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/jsonfile"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

const codeUnreadable = "rename.unreadable"

type elementRename struct {
	snapshot *workspace.Snapshot
	file     target.Target
	from, to string
	// instances maps "file element" to the component file of that instance.
	instances map[string]string
}

// Each part of an address names an element in the file that the previous part instantiates.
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

func instancesOf(s *workspace.Snapshot) map[string]string {
	found := map[string]string{}
	for _, path := range append(s.Paths(workspace.Boards.Dir()), s.Paths(workspace.Components.Dir())...) {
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

// An expect may name a board, which keeps its name.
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

func (b *batch) readableMarkup(tag string) error {
	for _, path := range b.sources() {
		text := b.text(path)
		if _, err := markup.Parse(path, text); err != nil && strings.Contains(text, "<"+tag) {
			return unreadable(path, tag)
		}
	}
	return nil
}

func (b *batch) readableFlows(name string) error {
	for _, path := range b.snapshot.Paths(workspace.Flows.Dir()) {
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

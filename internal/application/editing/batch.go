package editing

import (
	"maps"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const boardsDir, componentsDir, flowsDir = "boards/", "components/", "flows/"

func isMarkup(path string) bool {
	return strings.HasSuffix(path, ".html") && (strings.HasPrefix(path, boardsDir) || strings.HasPrefix(path, componentsDir))
}

// batch gathers the changes of an operation that touches several files.
type batch struct {
	snapshot *workspace.Snapshot
	// pending holds the new contents by path, nil for a deletion.
	pending map[string][]byte
}

func newBatch(s *workspace.Snapshot) *batch {
	return &batch{snapshot: s, pending: map[string][]byte{}}
}

// text returns a file as the batch leaves it so far.
func (b *batch) text(path string) string {
	if data, ok := b.pending[path]; ok {
		return string(data)
	}
	file, _ := b.snapshot.File(path)
	return string(file.Data)
}

func (b *batch) has(path string) bool {
	if data, ok := b.pending[path]; ok {
		return data != nil
	}
	_, ok := b.snapshot.File(path)
	return ok
}

func (b *batch) put(path, text string) {
	b.pending[path] = []byte(text)
}

func (b *batch) remove(path string) { b.pending[path] = nil }

// edit changes parts of a file. A file without edits stays out of the batch.
func (b *batch) edit(path string, edits []markup.Edit) error {
	if len(edits) == 0 {
		return nil
	}
	text, err := markup.Apply(b.text(path), edits)
	if err != nil {
		return err
	}
	b.put(path, text)
	return nil
}

// written lists the files of a family that the batch creates or replaces.
func (b *batch) written(kind workspace.Kind) []string {
	var names []string
	for _, change := range b.changes() {
		if found, err := target.ResolveNew(change.Path); err == nil && found.Kind == kind && change.Data != nil {
			names = append(names, found.Name)
		}
	}
	return names
}

// sources lists the boards and components that are not being deleted: the files with markup.
func (b *batch) sources() []string {
	paths := slices.Concat(b.snapshot.Paths(boardsDir), b.snapshot.Paths(componentsDir))
	for path := range b.pending {
		if _, existed := b.snapshot.File(path); !existed {
			paths = append(paths, path)
		}
	}
	return slices.DeleteFunc(paths, func(path string) bool {
		return !b.has(path) || !isMarkup(path)
	})
}

func (b *batch) changes() []workspace.Change {
	var changes []workspace.Change
	for _, path := range slices.Sorted(maps.Keys(b.pending)) {
		changes = append(changes, workspace.Change{Path: path, Data: b.pending[path]})
	}
	return changes
}

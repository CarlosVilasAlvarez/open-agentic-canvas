package rendering

import (
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
)

// addresses lists the addresses of every element of a board, components expanded. A board that
// cannot be built has none: the problem is told elsewhere.
func addresses(now *workspace.Snapshot, name string, kit board.Kit) []string {
	source, err := now.Board(name)
	if err != nil {
		return nil
	}
	built, err := source.Expand(kit)
	if err != nil {
		return nil
	}
	var found []string
	for _, root := range built.Content {
		for node := range root.Elements() {
			found = append(found, addressOf(node))
		}
	}
	return found
}

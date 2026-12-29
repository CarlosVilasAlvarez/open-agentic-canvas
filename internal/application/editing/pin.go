package editing

import (
	"maps"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// pin writes a data-id on every element whose derived name the changes would alter, so that the
// addresses an agent already has stay valid. Pinning one can free or take the name of another, so
// it repeats until nothing moves.
func (d *draft) pin() {
	for d.pinOne() {
	}
}

func (d *draft) pinOne() bool {
	parsed, doc := d.named()
	if parsed == nil {
		return false
	}
	nodes := map[int]*markup.Node{}
	ids := map[string]bool{}
	for node := range doc.Elements() {
		nodes[node.Start] = node
		if id, ok := node.Attr("data-id"); ok {
			ids[id] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(d.marks)) {
		if node, ok := nodes[d.marks[name]]; ok && needsPin(parsed, node, name, ids) {
			// The edit only adds an attribute inside an open tag, so it cannot fail.
			return d.change(markup.AttrEdit(doc, node, "data-id", name)) == nil
		}
	}
	return false
}

func needsPin(parsed target.Source, node *markup.Node, old string, ids map[string]bool) bool {
	_, has := node.Attr("data-id")
	now := parsed.NameOf(node)
	return !has && !ids[old] && now != "" && now != old
}

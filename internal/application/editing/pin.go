package editing

import (
	"maps"
	"slices"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace/target"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

// pin adds a data-id where a derived name would change, so addresses stay valid. One pin can rename another, hence the loop.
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
			// Adding an attribute inside an open tag cannot fail.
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

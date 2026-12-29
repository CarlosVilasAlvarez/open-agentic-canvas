package board

import (
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/expr"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// LinkScheme starts an href that opens another board.
const LinkScheme = "board:"

// Destinations are the boards an element of a built tree can go to. computed says that it can also
// go to one that is only known while the board runs.
func Destinations(node *markup.Node) (boards []string, computed bool) {
	for _, attr := range node.Attrs {
		found, unknown := destinations(attr)
		boards = append(boards, found...)
		computed = computed || unknown
	}
	return boards, computed
}

// destinations are those of one attribute: a link, or the actions of an event.
func destinations(attr markup.Attr) (boards []string, computed bool) {
	if name, ok := strings.CutPrefix(attr.Value, LinkScheme); ok && attr.Name == "href" {
		return []string{name}, strings.Contains(name, "{{")
	}
	if !strings.HasPrefix(attr.Name, eventAttr) {
		return nil, false
	}
	actions, err := expr.ParseActions(attr.Value)
	if err != nil {
		return nil, false // Parsing the board has already refused it.
	}
	for _, action := range actions {
		if action.Do != "go" {
			continue
		}
		if name, ok := action.Literal(0); ok {
			boards = append(boards, name)
		} else {
			computed = true
		}
	}
	return boards, computed
}

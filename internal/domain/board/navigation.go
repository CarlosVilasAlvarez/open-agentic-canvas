package board

import (
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/expr"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

const LinkScheme = "board:"

// computed says that it can also go to a board that is only known while it runs.
func Destinations(node *markup.Node) (boards []string, computed bool) {
	for _, attr := range node.Attrs {
		found, unknown := destinations(attr)
		boards = append(boards, found...)
		computed = computed || unknown
	}
	return boards, computed
}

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

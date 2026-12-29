package board

import (
	"cmp"
	"fmt"
	"regexp"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/expr"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	codeRepeat = "board.repeat"

	ifAttr     = "data-if"
	eachAttr   = "data-each"
	modelAttr  = "data-model"
	eventAttr  = "data-on-"
	transition = "data-transition"
)

// check reads every expression of the file, so a mistake is found when it is written and not when
// it runs. It returns the navigations it finds on the way.
func check(s *source) ([]Link, error) {
	var links []Link
	for node := range s.elements() {
		if err := s.checkTexts(node); err != nil {
			return nil, err
		}
		found, err := s.checkAttrs(node)
		if err != nil {
			return nil, err
		}
		links = append(links, found...)
	}
	return links, nil
}

func (s *source) checkTexts(node *markup.Node) error {
	for _, child := range node.Children {
		if child.Kind != markup.Text {
			continue
		}
		if _, err := expr.Holes(child.Text); err != nil {
			return s.within(node, "text", err)
		}
	}
	return nil
}

func (s *source) checkAttrs(node *markup.Node) ([]Link, error) {
	var links []Link
	usual, _ := node.Attr(transition)
	for _, attr := range node.Attrs {
		found, err := checkAttr(attr)
		if err != nil {
			return nil, s.within(node, attr.Name, err)
		}
		for _, link := range found {
			link.Element = s.names[node]
			link.Transition = cmp.Or(link.Transition, usual)
			links = append(links, link)
		}
	}
	return links, nil
}

// within says where in the file an expression is wrong.
func (s *source) within(node *markup.Node, place string, err error) error {
	message := err.Error()
	return s.fault(node, "board.expression", "<%s> %s: %s", node.Tag, place, message).
		WithFix("Read guide topic \"format\" for the expressions and actions")
}

func checkAttr(attr markup.Attr) ([]Link, error) {
	switch {
	case strings.Contains(attr.Value, "{{"):
		_, err := expr.Holes(attr.Value)
		return nil, err
	case attr.Name == ifAttr:
		_, err := expr.Parse(attr.Value)
		return nil, err
	case attr.Name == eachAttr:
		_, err := parseRepeat(attr.Value)
		return nil, err
	case attr.Name == modelAttr:
		_, err := expr.ParseActions(attr.Value + " = null")
		return nil, err
	case strings.HasPrefix(attr.Name, eventAttr):
		return actionLinks(attr.Value)
	case attr.Name == "href" && strings.HasPrefix(attr.Value, LinkScheme):
		return []Link{{Board: strings.TrimPrefix(attr.Value, LinkScheme)}}, nil
	}
	return nil, nil
}

func actionLinks(source string) ([]Link, error) {
	actions, err := expr.ParseActions(source)
	if err != nil {
		return nil, err
	}
	var links []Link
	for _, action := range actions {
		if board, ok := action.Literal(0); ok && action.Do == "go" {
			transition, _ := action.Literal(1)
			links = append(links, Link{Board: board, Transition: transition})
		}
	}
	return links, nil
}

// repeat is a parsed data-each.
type repeat struct {
	item, index string
	list        *expr.Expr
}

// The names are those of the expression language.
const itemName = `([\p{L}_$][\p{L}\p{N}_$]*)`

var repeatPattern = regexp.MustCompile(`(?s)^\s*` + itemName + `(?:\s*,\s*` + itemName + `)?(?:\s+|\s*,\s*)in\b(.*)$`)

func parseRepeat(source string) (repeat, error) {
	parts := repeatPattern.FindStringSubmatch(source)
	if parts == nil {
		return repeat{}, fault.Newf(fault.Invalid, codeRepeat, "%q is not \"item in list\"", source)
	}
	list, err := expr.Parse(parts[3])
	return repeat{item: parts[1], index: parts[2], list: list}, err
}

// checkState reads the computed values of a state declaration.
func checkState(path string, state map[string]any) error {
	for name, value := range state {
		declared, _ := value.(map[string]any)
		source, ok := declared["is"].(string)
		if !ok {
			continue
		}
		if _, err := expr.Parse(source); err != nil {
			return fault.New(fault.Invalid, codeState, fmt.Sprintf("%s: state %q: %s", path, name, err), "")
		}
	}
	return nil
}

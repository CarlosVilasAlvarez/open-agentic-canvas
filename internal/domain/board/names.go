package board

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/slug"
)

const idAttr = "data-id"

var validID = regexp.MustCompile(`^[A-Za-z0-9][\w-]*$`)

// Authored names go first, so a derived one never takes them.
func (s *source) nameElements() error {
	s.names = map[*markup.Node]string{}
	s.byName = map[string]*markup.Node{}
	s.numbered = slug.Numbering{}
	for node := range s.elements() {
		id, ok := node.Attr(idAttr)
		if !ok {
			continue
		}
		if !validID.MatchString(id) {
			return s.fault(node, codeName, "data-id=%q is not a name", id).
				WithFix("Use letters, digits and dashes, such as data-id=%q", shortName(id))
		}
		if _, taken := s.byName[id]; taken {
			return s.fault(node, codeDuplicateID, "data-id=%q is used twice", id).
				WithFix("Give each element of the file its own name")
		}
		s.name(node, id)
	}
	for node := range s.elements() {
		if _, named := s.names[node]; !named {
			s.name(node, s.numbered.Free(deriveName(node), s.taken))
		}
	}
	return nil
}

func (s *source) taken(name string) bool { return s.byName[name] != nil }

func (s *source) name(node *markup.Node, name string) {
	s.names[node] = name
	s.byName[name] = node
}

// Best first.
var tellingAttrs = []string{"id", "aria-label", "name", "alt", "label", "title", "placeholder", "type"}

const (
	nameWords  = 4
	nameLength = 32
	textLength = 80
)

func deriveName(node *markup.Node) string {
	tag := strings.ToLower(strings.TrimPrefix(node.Tag, componentPrefix))
	if hint := nameHint(node); hint != "" && hint != tag {
		return tag + "-" + hint
	}
	return tag
}

func nameHint(node *markup.Node) string {
	for _, name := range tellingAttrs {
		if value, _ := node.Attr(name); value != "" && !strings.Contains(value, "{{") {
			return shortName(value)
		}
	}
	if text := ownText(node); text != "" {
		return shortName(text)
	}
	class, _ := node.Attr("class")
	first, _, _ := strings.Cut(strings.TrimSpace(class), " ")
	if strings.Contains(first, "{{") {
		return ""
	}
	return shortName(first)
}

func ownText(node *markup.Node) string {
	var b strings.Builder
	for _, child := range node.Children {
		if child.Kind == markup.Text {
			b.WriteString(holes.ReplaceAllString(child.Text, " "))
		}
	}
	text := strings.TrimSpace(b.String())
	if len(text) > textLength {
		return text[:strings.LastIndexFunc(text[:textLength], unicode.IsSpace)+1]
	}
	return text
}

var holes = regexp.MustCompile(`\{\{.*?\}\}`)

func shortName(text string) string { return slug.Make(text, nameWords, nameLength) }

package board

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const idAttr = "data-id"

var validID = regexp.MustCompile(`^[A-Za-z0-9][\w-]*$`)

// nameElements gives every element its name: its data-id, or one made from its tag and text. The
// names an author chose win over the derived ones.
func (s *source) nameElements() error {
	s.names = map[*markup.Node]string{}
	s.byName = map[string]*markup.Node{}
	s.numbered = map[string]int{}
	for node := range s.elements() {
		id, ok := node.Attr(idAttr)
		if !ok {
			continue
		}
		if !validID.MatchString(id) {
			return s.fault(node, codeName, "data-id=%q is not a name", id).
				WithFix("Use letters, digits and dashes, such as data-id=%q", slug(id))
		}
		if _, taken := s.byName[id]; taken {
			return s.fault(node, codeDuplicateID, "data-id=%q is used twice", id).
				WithFix("Give each element of the file its own name")
		}
		s.name(node, id)
	}
	for node := range s.elements() {
		if _, named := s.names[node]; !named {
			s.name(node, s.free(deriveName(node)))
		}
	}
	return nil
}

func (s *source) name(node *markup.Node, name string) {
	s.names[node] = name
	s.byName[name] = node
}

// free returns the name, with a number when it is taken.
func (s *source) free(name string) string {
	candidate := name
	// Names are only added, so the numbers below the last one given are still taken.
	for n := max(2, s.numbered[name]); s.byName[candidate] != nil; n++ {
		candidate = name + "-" + strconv.Itoa(n)
		s.numbered[name] = n + 1
	}
	return candidate
}

// Attributes that say what an element without short text is, best first.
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
			return slug(value)
		}
	}
	if text := ownText(node); text != "" {
		return slug(text)
	}
	class, _ := node.Attr("class")
	first, _, _ := strings.Cut(strings.TrimSpace(class), " ")
	if strings.Contains(first, "{{") {
		return ""
	}
	return slug(first)
}

// ownText is the visible text of an element that is mostly text: short, and without blocks inside.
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

var plain = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c")

// slug keeps the first words of a text as a name.
func slug(text string) string {
	words := strings.FieldsFunc(plain.Replace(strings.ToLower(text)), func(r rune) bool {
		return (r < 'a' || r > 'z') && !unicode.IsDigit(r)
	})
	name := strings.Join(words[:min(nameWords, len(words))], "-")
	if len(name) > nameLength {
		name = strings.Trim(name[:nameLength], "-")
	}
	return name
}

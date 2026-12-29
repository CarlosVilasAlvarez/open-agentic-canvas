// Package uikit reads what a UI component of a project offers, from the text of its file: the
// variants it declares and the names of its props. It takes any input, in linear time.
package uikit

import (
	"path"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsliteral"
)

// Component is one component of a project.
type Component struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Variants []Variant `json:"variants,omitempty"`
	Props    []string  `json:"props,omitempty"`
}

// Variant is one choice a component takes, such as size, and its options.
type Variant struct {
	Name    string   `json:"name"`
	Options []string `json:"options,omitempty"`
}

var extensions = []string{".tsx", ".jsx", ".vue", ".svelte"}

// IsFile tells whether a path is a component: a markup file under a folder named ui or
// components that is not a test or a story.
func IsFile(name string) bool {
	if !slices.Contains(extensions, path.Ext(name)) {
		return false
	}
	base := path.Base(name)
	if strings.Contains(base, ".test.") || strings.Contains(base, ".spec.") || strings.Contains(base, ".stories.") {
		return false
	}
	folders := strings.Split(path.Dir(name), "/")
	return slices.Contains(folders, "ui") || slices.Contains(folders, "components")
}

// Primitive tells whether a component is one of the base pieces, kept in a folder named ui.
func Primitive(name string) bool {
	return slices.Contains(strings.Split(path.Dir(name), "/"), "ui")
}

// NameOf is the file name without its extension, or the folder of an index file.
func NameOf(file string) string {
	name := strings.TrimSuffix(path.Base(file), path.Ext(file))
	if strings.EqualFold(name, "index") {
		return path.Base(path.Dir(file))
	}
	return name
}

// Limits of one line of a listing.
const (
	maxProps    = 12
	maxVariants = 12
	maxOptions  = 12
)

// Parse reads the file of a component.
func Parse(file, source string) Component {
	c := Component{Name: NameOf(file), Path: file}
	if ext := path.Ext(file); ext == ".vue" || ext == ".svelte" {
		source = scripts(source)
	}
	s := &scanner{tokens: jsliteral.Lex(source), seen: map[string]bool{}}
	for s.at = 0; s.at < len(s.tokens); s.at++ {
		s.read(&c)
	}
	for _, v := range c.Variants {
		s.seen[v.Name] = true
	}
	for _, name := range s.props {
		if !slices.ContainsFunc(c.Variants, func(v Variant) bool { return v.Name == name }) && len(c.Props) < maxProps {
			c.Props = append(c.Props, name)
		}
	}
	return c
}

// scripts keeps the script blocks of a single file component: its markup is not JavaScript.
func scripts(source string) string {
	var b strings.Builder
	for {
		_, after, found := strings.Cut(source, "<script")
		if !found {
			return b.String()
		}
		_, body, _ := strings.Cut(after, ">")
		body, source, _ = strings.Cut(body, "</script>")
		b.WriteString(body + "\n;\n")
	}
}

type scanner struct {
	tokens []jsliteral.Token
	at     int
	props  []string
	seen   map[string]bool
}

// word returns the token at an offset from the current one, empty past the end.
func (s *scanner) word(offset int) jsliteral.Token {
	if i := s.at + offset; i >= 0 && i < len(s.tokens) {
		return s.tokens[i]
	}
	return jsliteral.Token{}
}

func (s *scanner) add(name string) {
	switch name {
	case "", "className", "class", "children", "ref", "key", "style":
		return
	}
	if !s.seen[name] {
		s.seen[name] = true
		s.props = append(s.props, name)
	}
}

// read looks for a declaration that starts at the current token, and moves past what it takes.
func (s *scanner) read(c *Component) {
	t := s.word(0)
	switch {
	case t.Is("variants") && s.word(1).Is(":") && s.word(2).Is("{"):
		s.variants(c)
	case (t.Is("interface") || t.Is("type")) && strings.HasSuffix(s.word(1).Text, "Props"):
		s.typed()
	case t.Is("defineProps"):
		s.defined()
	case t.Is("export") && s.word(1).Is("let"):
		s.add(s.word(2).Text)
	case t.Is("let") || t.Is("const"):
		s.runes()
		s.arrow()
	case t.Is("function") && component(s.word(1)):
		s.parameters(2)
	case t.Is("forwardRef"):
		s.forwarded()
	}
}

func component(t jsliteral.Token) bool {
	return t.Kind == jsliteral.Ident && t.Text != "" && t.Text[0] >= 'A' && t.Text[0] <= 'Z'
}

// value reads the literal at an offset and moves past it, so nothing is read twice.
func (s *scanner) value(offset int) jsliteral.Value {
	v, end := jsliteral.Parse(s.tokens, s.at+offset)
	s.at = end - 1
	return v
}

func keys(v jsliteral.Value) []string {
	var names []string
	for _, e := range v.Entries {
		if !strings.HasPrefix(e.Key, "...") && e.Key != "[computed]" {
			names = append(names, e.Key)
		}
	}
	return names
}

func (s *scanner) variants(c *Component) {
	for _, e := range s.value(2).Entries {
		options := keys(e.Value)
		known := slices.ContainsFunc(c.Variants, func(v Variant) bool { return v.Name == e.Key })
		if len(c.Variants) < maxVariants && len(options) > 0 && !known {
			c.Variants = append(c.Variants, Variant{Name: e.Key, Options: options[:min(len(options), maxOptions)]})
		}
	}
}

// typed reads the members of the object type that follows an interface or type declaration.
func (s *scanner) typed() {
	for i := 2; s.at+i < len(s.tokens); i++ {
		switch t := s.word(i); {
		case t.Is("{"):
			s.members(i)
			return
		case t.Is(";") || t.Is("interface") || t.Is("type"):
			s.at += i - 1
			return
		}
	}
	s.at = len(s.tokens)
}

// members takes the names that stand at the first level of a type: followed by ":" or "?:".
func (s *scanner) members(open int) {
	s.at += open
	depth := 0
	for ; s.at < len(s.tokens); s.at++ {
		switch depth += s.nesting(); {
		case depth <= 0:
			return
		case depth == 1 && s.namesMember():
			s.add(s.word(0).Text)
		}
	}
}

// nesting is how the current token changes the depth of a type.
func (s *scanner) nesting() int {
	t := s.word(0)
	switch {
	case t.Is("{") || t.Is("(") || t.Is("[") || t.Is("<"):
		return 1
	// The arrow of a function type closes nothing.
	case t.Is(">") && s.word(-1).Is("="):
		return 0
	case t.Is("}") || t.Is(")") || t.Is("]") || t.Is(">"):
		return -1
	}
	return 0
}

func (s *scanner) namesMember() bool {
	kind := s.word(0).Kind
	named := kind == jsliteral.Ident || kind == jsliteral.String
	return named && (s.word(1).Is(":") || s.word(1).Is("?") && s.word(2).Is(":"))
}

// defined reads the forms of Vue: defineProps<{...}>(), defineProps({...}) and defineProps([...]).
func (s *scanner) defined() {
	switch {
	case s.word(1).Is("<") && s.word(2).Is("{"):
		s.members(2)
	case s.word(1).Is("(") && s.word(2).Is("{"):
		for _, name := range keys(s.value(2)) {
			s.add(name)
		}
	case s.word(1).Is("(") && s.word(2).Is("["):
		for _, item := range s.value(2).Items {
			s.add(item.Text)
		}
	}
}

// runes reads the props of Svelte 5: let {a, b} = $props().
func (s *scanner) runes() {
	if !s.word(1).Is("{") {
		return
	}
	names, end := s.pattern(1)
	for i := end; i < end+maxAnnotation && s.at+i < len(s.tokens) && !s.word(i).Is(";") && !s.word(i).Is("let"); i++ {
		if s.word(i).Is("$props") {
			s.addAll(names)
			return
		}
	}
}

// arrow reads const Name = ({a, b}) => ...
func (s *scanner) arrow() {
	if component(s.word(1)) && s.word(2).Is("=") {
		s.parameters(3)
	}
}

// forwarded reads forwardRef<...>(({a, b}, ref) => ...).
func (s *scanner) forwarded() {
	for i := 1; i < 40; i++ {
		if s.word(i).Is("(") && s.word(i+1).Is("(") {
			s.parameters(i + 1)
			return
		}
	}
}

// parameters takes the names destructured by the first parameter of a component.
func (s *scanner) parameters(offset int) {
	for offset < 40 && !s.word(offset).Is("(") && s.word(offset).Text != "" {
		offset++
	}
	if s.word(offset).Is("(") && s.word(offset+1).Is("{") {
		names, _ := s.pattern(offset + 1)
		s.addAll(names)
	}
}

func (s *scanner) addAll(names []string) {
	for _, name := range names {
		s.add(name)
	}
}

// These bound the reading of one destructuring and of its type, which keeps the whole scan linear.
const (
	maxPattern    = 300
	maxAnnotation = 40
)

// pattern returns the names of a destructuring that opens at an offset, and where it closes.
func (s *scanner) pattern(open int) ([]string, int) {
	var names []string
	depth := 0
	for i := open; i < open+maxPattern && s.at+i < len(s.tokens); i++ {
		t, before := s.word(i), s.word(i-1)
		switch {
		case t.Is("{") || t.Is("[") || t.Is("("):
			depth++
		case t.Is("}") || t.Is("]") || t.Is(")"):
			depth--
			if depth == 0 {
				return names, i + 1
			}
		case depth == 1 && t.Kind == jsliteral.Ident && (before.Is("{") || before.Is(",")):
			names = append(names, t.Text)
		}
	}
	return names, open + 1
}

// Package tokens is tokens.json: design tokens, text styles and themes, their CSS variables,
// lookup by value and import from CSS or W3C design tokens.
package tokens

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

const (
	codeSyntax    = "tokens.syntax"
	codeName      = "tokens.name"
	codeReference = "tokens.reference"
	codeValue     = "tokens.value"
)

const (
	themesKey = "themes"
	textKey   = "text"
)

// Token is one value. Path is "color.ink", Name is "color-ink", Value is as written and
// Resolved has its {references} followed.
type Token struct {
	Path, Name, Value, Resolved string
}

// TextStyle is one entry of "text", with references followed.
type TextStyle struct {
	Name, Font, Size, Weight, Line, Spacing string
}

type theme struct {
	name   string
	tokens []Token
}

// Set is a validated tokens.json that keeps the order of the file.
type Set struct {
	path   string
	root   *jsonfile.Object
	tokens []Token
	texts  []textStyle
	themes []theme
}

var segment = regexp.MustCompile(`^[a-z0-9][a-zA-Z0-9-]*$`)

// Parse reads and validates tokens.json. Empty data is an empty set.
func Parse(path string, data []byte) (*Set, error) {
	root := jsonfile.NewObject()
	if len(strings.TrimSpace(string(data))) > 0 {
		decoded, err := jsonfile.Decode(data)
		if err != nil {
			return nil, syntaxFault(path, err.Error())
		}
		object, ok := decoded.(*jsonfile.Object)
		if !ok {
			return nil, syntaxFault(path, "the file must be a JSON object of groups")
		}
		root = object
	}
	return build(path, root)
}

func syntaxFault(path, reason string) error {
	return fault.New(fault.Invalid, codeSyntax, path+": "+reason, "")
}

// Encode writes the file, in the same order.
func (s *Set) Encode() []byte { return jsonfile.Encode(s.root) }

// All returns every token outside "themes" and "text".
func (s *Set) All() []Token { return slices.Clone(s.tokens) }

// TextStyles returns the entries of "text".
func (s *Set) TextStyles() []TextStyle {
	styles := make([]TextStyle, len(s.texts))
	for i, t := range s.texts {
		styles[i] = t.resolved
	}
	return styles
}

// ThemeTokens returns the values a theme overrides or adds.
func (s *Set) ThemeTokens(name string) []Token {
	for _, t := range s.themes {
		if t.name == name {
			return slices.Clone(t.tokens)
		}
	}
	return nil
}

// Themes returns the theme names.
func (s *Set) Themes() []string {
	names := make([]string, len(s.themes))
	for i, t := range s.themes {
		names[i] = t.name
	}
	return names
}

type leaf struct{ path, value string }

// flatten lists the leaves under an object, checking names and value types.
func flatten(file string, o *jsonfile.Object, prefix []string) ([]leaf, error) {
	var leaves []leaf
	for _, key := range o.Keys() {
		path := append(slices.Clip(prefix), key)
		if !segment.MatchString(key) {
			return nil, badName(file, path)
		}
		v, _ := o.Get(key)
		switch v := v.(type) {
		case *jsonfile.Object:
			below, err := flatten(file, v, path)
			if err != nil {
				return nil, err
			}
			leaves = append(leaves, below...)
		case string, json.Number:
			leaves = append(leaves, leaf{strings.Join(path, "."), fmt.Sprint(v)})
		default:
			return nil, badValue(file, path, "must be text or a number")
		}
	}
	return leaves, nil
}

func badName(file string, path []string) error {
	message := fmt.Sprintf("%s: %q is not a valid token name", file, strings.Join(path, "."))
	return fault.New(fault.Invalid, codeName, message, "Start with a lowercase letter or digit, then letters, digits or -")
}

func badValue(file string, path []string, reason string) error {
	message := fmt.Sprintf("%s: %s %s", file, strings.Join(path, "."), reason)
	return fault.New(fault.Invalid, codeValue, message, "")
}

// group returns a top-level object, which may be absent.
func group(file string, root *jsonfile.Object, key string) (*jsonfile.Object, error) {
	v, ok := root.Get(key)
	if !ok {
		return jsonfile.NewObject(), nil
	}
	o, isObject := v.(*jsonfile.Object)
	if !isObject {
		return nil, badValue(file, []string{key}, "must be an object")
	}
	return o, nil
}

func build(file string, root *jsonfile.Object) (*Set, error) {
	s := &Set{path: file, root: root}
	base, err := s.readTokens()
	if err != nil {
		return nil, err
	}
	if err := s.readTexts(base); err != nil {
		return nil, err
	}
	if err := s.readThemes(base); err != nil {
		return nil, err
	}
	return s, s.checkNames()
}

// checkNames refuses two entries that would be written as the same CSS variable.
func (s *Set) checkNames() error {
	taken := map[string]string{}
	claim := func(name, path string) error {
		other, ok := taken[name]
		if !ok || other == path {
			taken[name] = path
			return nil
		}
		message := fmt.Sprintf("%s: %s and %s are both the variable --%s", s.path, other, path, name)
		return fault.New(fault.Invalid, codeName, message, "Rename one of them")
	}
	for _, t := range s.texts {
		for _, suffix := range append([]string{""}, textFields[1:]...) {
			name := strings.TrimSuffix("text-"+t.written.Name+"-"+suffix, "-")
			if err := claim(name, textKey+"."+t.written.Name); err != nil {
				return err
			}
		}
	}
	themed := slices.Clone(s.tokens)
	for _, t := range s.themes {
		themed = append(themed, t.tokens...)
	}
	for _, t := range themed {
		if err := claim(t.Name, t.Path); err != nil {
			return err
		}
	}
	return nil
}

// readTokens reads the values outside themes and text, and returns what references can see.
func (s *Set) readTokens() (*scope, error) {
	plain := s.root.Clone()
	plain.Delete(themesKey)
	plain.Delete(textKey)
	leaves, err := flatten(s.path, plain, nil)
	if err != nil {
		return nil, err
	}
	base := newScope(s.path, leaves)
	s.tokens, err = base.resolveAll(leaves)
	return base, err
}

func (s *Set) readThemes(base *scope) error {
	all, err := group(s.path, s.root, themesKey)
	if err != nil {
		return err
	}
	for _, name := range all.Keys() {
		if !segment.MatchString(name) {
			return badName(s.path, []string{themesKey, name})
		}
		tokens, err := readTheme(all, name, base)
		if err != nil {
			return err
		}
		s.themes = append(s.themes, theme{name, tokens})
	}
	return nil
}

func readTheme(all *jsonfile.Object, name string, base *scope) ([]Token, error) {
	tree, err := group(base.file, all, name)
	if err != nil {
		return nil, err
	}
	if _, ok := tree.Get(textKey); ok {
		return nil, badValue(base.file, []string{themesKey, name, textKey}, "cannot be themed: override the tokens the text style refers to")
	}
	leaves, err := flatten(base.file, tree, nil)
	if err != nil {
		return nil, err
	}
	return base.with(leaves).resolveAll(leaves)
}

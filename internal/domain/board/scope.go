package board

import (
	"maps"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/expr"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// scope is where the elements of one file are built: the board, or one instance of a component.
type scope struct {
	src *source
	// prefix is the address of the file's elements: "cart", or "cart/pay" inside an instance.
	prefix string
	// suffix is the position in the repeats already expanded: ":0".
	suffix string
	values map[string]value
	// slots are the built children of the instance by slot name.
	slots map[string][]*markup.Node
}

// address returns the address of an element of the scope's file.
func (s *scope) address(name string) string { return s.prefix + "/" + name + s.suffix }

// with returns the scope of one entry of a repeat.
func (s *scope) with(names map[string]value, position string) *scope {
	entry := *s
	entry.values = maps.Clone(s.values)
	maps.Copy(entry.values, names)
	entry.suffix += position
	return &entry
}

// without returns the scope where names belong to a repeat that only runs in the browser.
func (s *scope) without(names ...string) *scope {
	inner := *s
	inner.values = maps.Clone(s.values)
	for _, name := range names {
		delete(inner.values, name)
	}
	return &inner
}

func (s *scope) lookup(name string) any { return s.values[name].known }

// isKnown tells whether an expression can be evaluated now.
func (s *scope) isKnown(e *expr.Expr) bool {
	for _, name := range e.Names() {
		if v, ok := s.values[name]; !ok || v.live != "" {
			return false
		}
	}
	return true
}

// replacement is what a name becomes in an expression that stays for the browser.
func (s *scope) replacement(name string) (string, bool) {
	v, ok := s.values[name]
	if !ok {
		return "", false
	}
	if v.live != "" {
		return "(" + v.live + ")", true
	}
	return expr.Literal(v.known)
}

func (s *scope) rewrite(source string) string { return expr.Substitute(source, s.replacement) }

// fill resolves the holes of a text that are known now and rewrites the others.
func (s *scope) fill(text string) string {
	if len(s.values) == 0 || !strings.Contains(text, "{{") {
		return text
	}
	segments, err := expr.Holes(text)
	if err != nil {
		return text
	}
	var b strings.Builder
	for _, segment := range segments {
		// Enough for the limit of what components may expand to, which refuses it.
		if b.Len() > maxExpandedBytes {
			break
		}
		switch {
		case segment.Expr == nil:
			b.WriteString(segment.Text)
		case s.isKnown(segment.Expr):
			b.WriteString(expr.Format(segment.Expr.Eval(s.lookup)))
		default:
			b.WriteString("{{" + s.rewrite(segment.Expr.Source()) + "}}")
		}
	}
	return b.String()
}

// fillAttr is fill for an attribute, which disappears when its only expression is false or null.
func (s *scope) fillAttr(text string) (filled string, keep bool) {
	segments, err := expr.Holes(text)
	if err != nil || len(segments) != 1 || segments[0].Expr == nil || !s.isKnown(segments[0].Expr) {
		return s.fill(text), true
	}
	switch v := segments[0].Expr.Eval(s.lookup).(type) {
	case nil:
		return "", false
	case bool:
		return "", v
	default:
		return expr.Format(v), true
	}
}

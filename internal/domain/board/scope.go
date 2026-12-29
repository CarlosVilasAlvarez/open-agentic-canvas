package board

import (
	"maps"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/expr"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

type scope struct {
	src    *source
	prefix string
	suffix string
	values map[string]value
	slots  map[string][]*markup.Node
}

func (s *scope) address(name string) string { return s.prefix + "/" + name + s.suffix }

func (s *scope) with(names map[string]value, position string) *scope {
	entry := *s
	entry.values = maps.Clone(s.values)
	maps.Copy(entry.values, names)
	entry.suffix += position
	return &entry
}

func (s *scope) without(names ...string) *scope {
	inner := *s
	inner.values = maps.Clone(s.values)
	for _, name := range names {
		delete(inner.values, name)
	}
	return &inner
}

func (s *scope) lookup(name string) any { return s.values[name].known }

func (s *scope) isKnown(e *expr.Expr) bool {
	for _, name := range e.Names() {
		if v, ok := s.values[name]; !ok || v.live != "" {
			return false
		}
	}
	return true
}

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
		// Stop early: a text this long is refused by the expansion limit anyway.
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

// Package expr is the small language of the design files: the expressions inside {{}} and the
// actions of data-on-* attributes. The browser implements the same language; both run
// testdata/expressions.json.
package expr

import "slices"

// Expr is a parsed expression.
type Expr struct {
	source string
	root   node
	names  []string
}

// Env looks up a root name. A missing name is nil.
type Env func(name string) any

// Parse reads one expression.
func Parse(source string) (*Expr, error) {
	p, err := newParser(source)
	if err != nil {
		return nil, err
	}
	e, err := p.expr()
	if err != nil {
		return nil, err
	}
	if p.peek().kind != eof {
		return nil, p.expected("an operator or the end")
	}
	return e, nil
}

// Source returns the expression as written, without surrounding space.
func (e *Expr) Source() string { return e.source }

// Names returns the distinct root names the expression reads, in order of appearance.
func (e *Expr) Names() []string { return slices.Clone(e.names) }

// Eval computes the value. It never fails: what cannot be computed is nil or false.
func (e *Expr) Eval(env Env) any { return e.root.eval(env) }

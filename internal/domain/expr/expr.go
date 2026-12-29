// Package expr is the small language of the design files: the expressions inside {{}} and the
// actions of data-on-* attributes. The browser implements the same language; both run
// testdata/expressions.json.
package expr

import "slices"

type Expr struct {
	source string
	root   node
	names  []string
}

// A missing name is nil.
type Env func(name string) any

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

func (e *Expr) Source() string { return e.source }

func (e *Expr) Names() []string { return slices.Clone(e.names) }

// Eval never fails: what cannot be computed is nil or false.
func (e *Expr) Eval(env Env) any { return e.root.eval(env) }

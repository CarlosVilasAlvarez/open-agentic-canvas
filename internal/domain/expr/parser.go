package expr

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

type parser struct {
	source string
	tokens []token
	at     int
	names  []string // root names read by the expression being parsed
	depth  int
}

func newParser(source string) (*parser, error) {
	tokens, err := lex(source)
	if err != nil {
		return nil, err
	}
	return &parser{source: source, tokens: tokens}, nil
}

func (p *parser) peek() token { return p.tokens[p.at] }

func (p *parser) next() token {
	t := p.peek()
	if t.kind != eof {
		p.at++
	}
	return t
}

// accept consumes the next token when it is the given punctuation.
func (p *parser) accept(symbol string) bool {
	if t := p.peek(); t.kind != punct || t.value != symbol {
		return false
	}
	p.at++
	return true
}

func (p *parser) require(symbol string) error {
	if p.accept(symbol) {
		return nil
	}
	return p.expected(fmt.Sprintf("%q", symbol))
}

func (p *parser) expected(what string) error {
	return syntaxAt(p.source, p.peek().start, what)
}

// since returns the source from a token offset to the last consumed token.
func (p *parser) since(start int) string {
	return p.source[start:p.tokens[p.at-1].end]
}

// expr parses a whole expression with its own list of names.
func (p *parser) expr() (*Expr, error) {
	start := p.peek().start
	p.names = nil
	root, err := p.ternary()
	if err != nil {
		return nil, err
	}
	return &Expr{source: p.since(start), root: root, names: p.names}, nil
}

// enter counts one level of nesting; each call is paired with a decrement of depth.
func (p *parser) enter() error {
	if p.depth++; p.depth <= maxNesting {
		return nil
	}
	message := fmt.Sprintf("an expression is nested more than %d deep", maxNesting)
	return fault.New(fault.Invalid, codeTooDeep, message, "Split it into computed values of the state")
}

func (p *parser) ternary() (node, error) {
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	condition, err := p.binary(0)
	if err != nil || !p.accept("?") {
		return condition, err
	}
	then, err := p.ternary()
	if err != nil {
		return nil, err
	}
	if err := p.require(":"); err != nil {
		return nil, err
	}
	otherwise, err := p.ternary()
	return conditional{condition, then, otherwise}, err
}

// levels are the binary operators, loosest first.
var levels = [][]string{
	{"||"},
	{"&&"},
	{"==", "!="},
	{"<", "<=", ">", ">="},
	{"+", "-"},
	{"*", "/", "%"},
}

func (p *parser) binary(level int) (node, error) {
	if level == len(levels) {
		return p.unary()
	}
	left, err := p.binary(level + 1)
	for err == nil {
		t := p.peek()
		if t.kind != punct || !slices.Contains(levels[level], t.value) {
			break
		}
		p.next()
		var right node
		right, err = p.binary(level + 1)
		left = binary{t.value, left, right}
	}
	return left, err
}

func (p *parser) unary() (node, error) {
	for _, op := range []string{"!", "-"} {
		if p.accept(op) {
			if err := p.enter(); err != nil {
				return nil, err
			}
			defer func() { p.depth-- }()
			operand, err := p.unary()
			return unary{op, operand}, err
		}
	}
	value, err := p.primary()
	if err != nil {
		return nil, err
	}
	return p.path(value)
}

// path reads the .name and [index] parts that follow a value.
func (p *parser) path(value node) (node, error) {
	for {
		switch {
		case p.accept("."):
			if p.peek().kind != name {
				return nil, p.expected("a name")
			}
			value = member{value, literal{p.next().value}}
		case p.accept("["):
			index, err := p.ternary()
			if err != nil {
				return nil, err
			}
			if err := p.require("]"); err != nil {
				return nil, err
			}
			value = member{value, index}
		default:
			return value, nil
		}
	}
}

var keywords = map[string]any{"true": true, "false": false, "null": nil}

func (p *parser) primary() (node, error) {
	switch t := p.peek(); t.kind {
	case number:
		f, err := strconv.ParseFloat(t.value, 64)
		if err != nil {
			return nil, p.expected("a smaller number")
		}
		p.next()
		return literal{f}, nil
	case text:
		p.next()
		return literal{t.value}, nil
	case name:
		p.next()
		return p.word(t)
	case punct:
		if p.accept("(") {
			inner, err := p.ternary()
			if err != nil {
				return nil, err
			}
			return inner, p.require(")")
		}
	}
	return nil, p.expected("a value")
}

// word resolves a name token: a keyword, a function call or a variable.
func (p *parser) word(t token) (node, error) {
	if value, ok := keywords[t.value]; ok {
		return literal{value}, nil
	}
	if p.accept("(") {
		return p.call(t)
	}
	if !slices.Contains(p.names, t.value) {
		p.names = append(p.names, t.value)
	}
	return variable(t.value), nil
}

// arguments reads a list up to the closing parenthesis, with the opening one consumed.
func (p *parser) arguments(one func() error) error {
	if p.accept(")") {
		return nil
	}
	for {
		if err := one(); err != nil {
			return err
		}
		if !p.accept(",") {
			return p.require(")")
		}
	}
}

func (p *parser) call(function token) (node, error) {
	f, ok := functions[function.value]
	if !ok {
		return nil, unknownFunction(p.source, function.value, functions)
	}
	var args []node
	err := p.arguments(func() error {
		arg, err := p.ternary()
		args = append(args, arg)
		return err
	})
	if err != nil {
		return nil, err
	}
	if len(args) < f.min || len(args) > f.max {
		return nil, syntaxAt(p.source, function.start, arity(function.value, f.min, f.max))
	}
	return call{f.apply, args}, nil
}

func arity(function string, least, most int) string {
	count := strconv.Itoa(least)
	if most != least {
		count = fmt.Sprintf("%d to %d", least, most)
	}
	return fmt.Sprintf("%s with %s arguments", function, count)
}

func unknownFunction[V any](source, function string, known map[string]V) error {
	list := make([]string, 0, len(known))
	for n := range known {
		list = append(list, n)
	}
	slices.Sort(list)
	message := fmt.Sprintf("expression %q: unknown function %q", source, function)
	return fault.New(fault.Invalid, codeUnknownFunction, message, "Use one of: "+strings.Join(list, ", "))
}

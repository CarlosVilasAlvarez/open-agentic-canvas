package expr

// Action is one statement of a data-on-* attribute.
type Action struct {
	// Do is "set" or the name of the function.
	Do string
	// Path is what set, toggle, push and remove change.
	Path string
	// Value is what set assigns.
	Value *Expr
	// Args are the arguments of a function, the path included.
	Args []*Expr
}

type signature struct {
	min, max int
	path     bool // the first argument names what changes
}

var actions = map[string]signature{
	"toggle": {1, 1, true},
	"push":   {2, 2, true},
	"remove": {2, 2, true},
	"go":     {1, 2, false},
	"back":   {0, 0, false},
	"wait":   {1, 1, false},
	"scroll": {1, 1, false},
	"focus":  {1, 1, false},
	"replay": {1, 1, false},
	"stop":   {1, 1, false},
}

// Literal returns argument i when it is a string literal.
func (a Action) Literal(i int) (string, bool) {
	if i < 0 || i >= len(a.Args) {
		return "", false
	}
	l, ok := a.Args[i].root.(literal)
	if !ok {
		return "", false
	}
	s, ok := l.value.(string)
	return s, ok
}

// ParseActions reads statements separated by semicolons.
func ParseActions(source string) ([]Action, error) {
	p, err := newParser(source)
	if err != nil {
		return nil, err
	}
	var list []Action
	for {
		a, err := p.action()
		if err != nil {
			return nil, err
		}
		list = append(list, a)
		separated := p.accept(";")
		if p.peek().kind == eof {
			return list, nil
		}
		if !separated {
			return nil, p.expected(`";" between actions`)
		}
	}
}

func (p *parser) action() (Action, error) {
	first := p.peek()
	if _, keyword := keywords[first.value]; first.kind != name || keyword {
		return Action{}, p.expected("a name to assign or an action")
	}
	p.next()
	if p.accept("(") {
		return p.invocation(first)
	}
	return p.assignment(first)
}

// assignment reads the rest of "path = value", its first name consumed.
func (p *parser) assignment(first token) (Action, error) {
	if _, err := p.path(variable(first.value)); err != nil {
		return Action{}, err
	}
	path := p.since(first.start)
	if err := p.require("="); err != nil {
		return Action{}, err
	}
	value, err := p.expr()
	return Action{Do: "set", Path: path, Value: value}, err
}

func (p *parser) invocation(function token) (Action, error) {
	s, ok := actions[function.value]
	if !ok {
		return Action{}, unknownFunction(p.source, function.value, actions)
	}
	a := Action{Do: function.value}
	err := p.arguments(func() error {
		arg, err := p.expr()
		a.Args = append(a.Args, arg)
		return err
	})
	if err != nil {
		return Action{}, err
	}
	if len(a.Args) < s.min || len(a.Args) > s.max {
		return Action{}, syntaxAt(p.source, function.start, arity(a.Do, s.min, s.max))
	}
	if !s.path {
		return a, nil
	}
	if !isPath(a.Args[0].root) {
		return Action{}, syntaxAt(p.source, function.start, a.Do+" with a name or path as first argument")
	}
	a.Path = a.Args[0].source
	return a, nil
}

func isPath(n node) bool {
	switch n := n.(type) {
	case variable:
		return true
	case member:
		return isPath(n.object)
	}
	return false
}

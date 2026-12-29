package expr

import (
	"math"
	"strings"
)

type node interface{ eval(env Env) any }

type (
	literal  struct{ value any }
	variable string
	member   struct{ object, index node }
	unary    struct {
		op      string
		operand node
	}
	binary struct {
		op          string
		left, right node
	}
	conditional struct{ condition, then, otherwise node }
	call        struct {
		apply func(args []any) any
		args  []node
	}
)

func (n literal) eval(Env) any      { return n.value }
func (n variable) eval(env Env) any { return env(string(n)) }

func (n member) eval(env Env) any {
	switch object := n.object.eval(env).(type) {
	case map[string]any:
		return object[Format(n.index.eval(env))]
	case []any:
		i, ok := n.index.eval(env).(float64)
		if ok && i == math.Trunc(i) && i >= 0 && i < float64(len(object)) {
			return object[int(i)]
		}
	}
	return nil
}

func (n unary) eval(env Env) any {
	v := n.operand.eval(env)
	if n.op == "!" {
		return !Truthy(v)
	}
	if f, ok := toNumber(v); ok {
		return finite(-f)
	}
	return nil
}

func (n conditional) eval(env Env) any {
	if Truthy(n.condition.eval(env)) {
		return n.then.eval(env)
	}
	return n.otherwise.eval(env)
}

func (n call) eval(env Env) any {
	args := make([]any, len(n.args))
	for i, arg := range n.args {
		args[i] = arg.eval(env)
	}
	return n.apply(args)
}

func (n binary) eval(env Env) any {
	left := n.left.eval(env)
	switch n.op {
	case "&&":
		if !Truthy(left) {
			return left
		}
		return n.right.eval(env)
	case "||":
		if Truthy(left) {
			return left
		}
		return n.right.eval(env)
	}
	return operators[n.op](left, n.right.eval(env))
}

var operators = map[string]func(a, b any) any{
	"==": func(a, b any) any { return equal(a, b) },
	"!=": func(a, b any) any { return !equal(a, b) },
	"<":  ordered(func(c int) bool { return c < 0 }),
	"<=": ordered(func(c int) bool { return c <= 0 }),
	">":  ordered(func(c int) bool { return c > 0 }),
	">=": ordered(func(c int) bool { return c >= 0 }),
	"+":  plus,
	"-":  arithmetic(func(a, b float64) float64 { return a - b }),
	"*":  arithmetic(func(a, b float64) float64 { return a * b }),
	"/":  arithmetic(func(a, b float64) float64 { return a / b }),
	"%":  arithmetic(math.Mod),
}

// arithmetic applies f to two numbers. Division by zero gives no finite number, hence nil.
func arithmetic(f func(a, b float64) float64) func(a, b any) any {
	return func(a, b any) any {
		x, okX := toNumber(a)
		y, okY := toNumber(b)
		if !okX || !okY {
			return nil
		}
		return finite(f(x, y))
	}
}

var sum = arithmetic(func(a, b float64) float64 { return a + b })

func plus(a, b any) any {
	_, textA := a.(string)
	_, textB := b.(string)
	if !textA && !textB {
		return sum(a, b)
	}
	joined := Format(a) + Format(b)
	if len(joined) > longestJoined {
		return nil
	}
	return joined
}

// longestJoined keeps a short expression from filling the memory: a + a + a...
const longestJoined = 1 << 20

func ordered(holds func(int) bool) func(a, b any) any {
	return func(a, b any) any {
		textA, okA := a.(string)
		textB, okB := b.(string)
		if okA && okB {
			return holds(strings.Compare(textA, textB))
		}
		x, okX := toNumber(a)
		y, okY := toNumber(b)
		if !okX || !okY {
			return false
		}
		switch {
		case x < y:
			return holds(-1)
		case x > y:
			return holds(1)
		}
		return holds(0)
	}
}

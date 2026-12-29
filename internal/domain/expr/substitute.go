package expr

import (
	"encoding/json"
	"slices"
	"strings"
)

// Substitute replaces the root names an expression reads by other source text. The source must
// parse.
func Substitute(source string, replace func(name string) (string, bool)) string {
	return substitute(source, replace, func([]token) bool { return false })
}

// SubstituteActions does the same for actions, and leaves alone the names they change.
func SubstituteActions(source string, replace func(name string) (string, bool)) string {
	return substitute(source, replace, isChanged)
}

func substitute(source string, replace func(string) (string, bool), skip func(before []token) bool) string {
	tokens, err := lex(source)
	if err != nil {
		return source
	}
	var b strings.Builder
	from := 0
	for i, t := range tokens {
		if !isRoot(tokens, i) || skip(tokens[:i]) {
			continue
		}
		if text, ok := replace(t.value); ok {
			b.WriteString(source[from:t.start])
			b.WriteString(text)
			from = t.end
		}
	}
	b.WriteString(source[from:])
	return b.String()
}

// isRoot tells whether a token names a value, not a member, a function or a constant.
func isRoot(tokens []token, i int) bool {
	t := tokens[i]
	if t.kind != name || slices.Contains([]string{"true", "false", "null"}, t.value) {
		return false
	}
	return !isPunct(tokens, i-1, ".") && !isPunct(tokens, i+1, "(")
}

// isChanged tells whether the name after these tokens is what an action changes: the start of
// `name = value`, or the first argument of toggle, push and remove.
func isChanged(before []token) bool {
	last := len(before) - 1
	if last < 0 || isPunct(before, last, ";") {
		return true
	}
	return last > 0 && isPunct(before, last, "(") &&
		slices.Contains([]string{"toggle", "push", "remove"}, before[last-1].value)
}

func isPunct(tokens []token, i int, symbol string) bool {
	return i >= 0 && i < len(tokens) && tokens[i].kind == punct && tokens[i].value == symbol
}

// Literal writes a value as an expression. Lists and objects have no literal.
func Literal(value any) (string, bool) {
	switch v := value.(type) {
	case string:
		return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`).Replace(v) + "'", true
	case nil, bool, float64:
		text, err := json.Marshal(v)
		return string(text), err == nil
	}
	return "", false
}

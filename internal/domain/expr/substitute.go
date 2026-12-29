package expr

import (
	"encoding/json"
	"slices"
	"strings"
)

// The source must parse.
func Substitute(source string, replace func(name string) (string, bool)) string {
	return substitute(source, replace, func([]token) bool { return false })
}

// SubstituteActions leaves alone the names that actions change.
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

func isRoot(tokens []token, i int) bool {
	t := tokens[i]
	if t.kind != name || slices.Contains([]string{"true", "false", "null"}, t.value) {
		return false
	}
	return !isPunct(tokens, i-1, ".") && !isPunct(tokens, i+1, "(")
}

// A statement starts with what it assigns; toggle, push and remove change their first argument.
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

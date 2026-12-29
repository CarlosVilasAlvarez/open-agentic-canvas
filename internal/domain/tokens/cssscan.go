package tokens

import (
	"regexp"
	"strings"
)

// cssRule is a block of a style sheet: what precedes the brace, its declarations and the blocks
// inside it.
type cssRule struct {
	prelude      string
	declarations [][2]string
	rules        []*cssRule
}

var cssComment = regexp.MustCompile(`(?s)/\*.*?\*/`)

// scanCSS reads just enough CSS to find the custom properties and where they are declared.
func scanCSS(css string) *cssRule {
	css = cssComment.ReplaceAllString(css, " ")
	root := &cssRule{}
	stack := []*cssRule{root}
	start, depth := 0, 0
	var quote byte
	for i := 0; i < len(css); i++ {
		c := css[i]
		switch {
		case c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(':
			depth++
		case c == ')':
			depth--
		case depth > 0:
		case c == '{':
			child := &cssRule{prelude: strings.TrimSpace(css[start:i])}
			top := stack[len(stack)-1]
			top.rules = append(top.rules, child)
			stack = append(stack, child)
			start = i + 1
		case c == ';' || c == '}':
			stack[len(stack)-1].declare(css[start:i])
			if c == '}' && len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			start = i + 1
		}
	}
	return root
}

func (r *cssRule) declare(text string) {
	property, value, ok := strings.Cut(strings.TrimSpace(text), ":")
	if ok && !strings.HasPrefix(property, "@") {
		r.declarations = append(r.declarations, [2]string{strings.TrimSpace(property), strings.TrimSpace(value)})
	}
}

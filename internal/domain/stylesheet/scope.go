package stylesheet

import "strings"

// grouping at-rules hold style rules. Others, such as @keyframes and @font-face, are left alone.
var grouping = map[string]bool{
	"@media": true, "@supports": true, "@container": true, "@layer": true, "@starting-style": true, "@scope": true,
}

// Scope rewrites a style sheet so that its rules only reach the elements that match root and what
// is inside them. Root is a selector that can be attached to another, such as `:where(.card)`.
// Unlike @scope, it works the same in every browser, for the root element too.
func Scope(css, root string) string {
	var out strings.Builder
	css = blankComments(css)
	for css != "" {
		end := ruleEnd(css)
		out.WriteString(scopeRule(css[:end], root))
		css = css[end:]
	}
	return out.String()
}

func scopeRule(rule, root string) string {
	open := strings.IndexByte(rule, '{')
	if open < 0 {
		return rule
	}
	prelude, body := strings.TrimSpace(rule[:open]), rule[open:]
	if name, _ := atRule(prelude); name != "" {
		if !grouping[name] {
			return rule
		}
		inner := strings.TrimSuffix(strings.TrimPrefix(body, "{"), "}")
		if name == "@scope" {
			// Its rules are already relative to what it starts at.
			return scopeStart(prelude, root) + "{" + inner + "}\n"
		}
		return prelude + "{" + Scope(inner, root) + "}\n"
	}
	return scopeList(prelude, root) + body + "\n"
}

func scopeList(list, root string) string {
	var selectors []string
	for _, selector := range splitTop(list, ',') {
		selectors = append(selectors, scopeSelector(strings.TrimSpace(selector), root)...)
	}
	return strings.Join(selectors, ",")
}

// scopeStart keeps where an @scope begins inside the root.
func scopeStart(prelude, root string) string {
	_, rest := atRule(prelude)
	if !strings.HasPrefix(rest, "(") {
		return strings.TrimSpace("@scope (" + root + ") " + rest)
	}
	end := closingParen(rest, 1)
	return "@scope (" + scopeList(rest[1:end-1], root) + ")" + rest[end:]
}

// splitDocument cuts off the leading compounds that select the document, such as the theme:
// they are outside every component.
func splitDocument(selector string) (document, rest string) {
	rest = selector
	for selectsDocument(rest) {
		end := compoundEnd(rest)
		next := strings.TrimLeft(rest[end:], " \t\r\n\f>")
		document, rest = selector[:len(selector)-len(next)], next
	}
	return document, rest
}

func selectsDocument(selector string) bool {
	if strings.HasPrefix(selector, "[data-theme") || strings.HasPrefix(selector, ":root") {
		return true
	}
	end := nameEnd(selector, 0)
	return selector[:end] == "html" || selector[:end] == "body"
}

// compoundEnd returns where the first compound selector ends.
func compoundEnd(selector string) int {
	depth := 0
	for i := 0; i < len(selector); i++ {
		switch c := selector[i]; {
		case c == '"' || c == '\'':
			i = stringEnd(selector, i) - 1
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case depth == 0 && strings.IndexByte(" \t\r\n\f>+~", c) >= 0:
			return i
		}
	}
	return len(selector)
}

// scopeSelector returns the selector for elements inside the root, and for when its first element
// is the root itself.
func scopeSelector(selector, root string) []string {
	document, rest := splitDocument(selector)
	switch {
	case document != "" && rest != "":
		scoped := scopeSelector(rest, root)
		for i := range scoped {
			scoped[i] = document + scoped[i]
		}
		return scoped
	case strings.Contains(document, "[data-theme"):
		return []string{strings.TrimSpace(document) + " " + root}
	case strings.Contains(selector, ":scope"):
		return []string{strings.ReplaceAll(selector, ":scope", root)}
	case strings.HasPrefix(selector, "&"):
		return []string{root + selector[1:]}
	case selector == "" || strings.ContainsRune(">+~", rune(selector[0])):
		return []string{root + " " + selector}
	}
	tag := 0
	if selector[0] == '*' {
		tag = 1
	} else if isNameByte(selector[0]) {
		tag = nameEnd(selector, 0)
	}
	return []string{root + " " + selector, selector[:tag] + root + selector[tag:]}
}

// splitTop splits at a byte that is not inside brackets or strings.
func splitTop(text string, at byte) []string {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; {
		case c == '"' || c == '\'':
			i = stringEnd(text, i) - 1
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case c == at && depth == 0:
			parts = append(parts, text[start:i])
			start = i + 1
		}
	}
	return append(parts, text[start:])
}

// ruleEnd returns where the first rule or statement of a style sheet without comments ends.
func ruleEnd(css string) int {
	depth := 0
	for i := 0; i < len(css); i++ {
		switch c := css[i]; {
		case c == '"' || c == '\'':
			i = stringEnd(css, i) - 1
		case c == '{':
			depth++
		case c == '}':
			if depth--; depth <= 0 {
				return i + 1
			}
		case c == ';' && depth == 0:
			return i + 1
		}
	}
	return len(css)
}

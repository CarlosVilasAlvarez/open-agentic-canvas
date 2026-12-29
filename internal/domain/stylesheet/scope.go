package stylesheet

import "strings"

// Only these at-rules hold style rules to rewrite.
var grouping = map[string]bool{
	"@media": true, "@supports": true, "@container": true, "@layer": true, "@starting-style": true, "@scope": true,
}

// root must attach to another selector, as `:where(.card)` does. Not @scope, which differs between browsers.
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

func scopeStart(prelude, root string) string {
	_, rest := atRule(prelude)
	if !strings.HasPrefix(rest, "(") {
		return strings.TrimSpace("@scope (" + root + ") " + rest)
	}
	end := closingParen(rest, 1)
	return "@scope (" + scopeList(rest[1:end-1], root) + ")" + rest[end:]
}

// Selectors of the document, such as the theme, are outside every component.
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

// One selector for elements inside the root, one for when its first element is the root.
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

// css must have no comments.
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

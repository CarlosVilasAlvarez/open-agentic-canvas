package stylesheet

import "strings"

// URLs lists the targets of url(...) and @import "..." in order.
func URLs(css string) []string {
	css = blankComments(css)
	var found []string
	for i := 0; i < len(css); i++ {
		switch {
		case css[i] == '"' || css[i] == '\'':
			i = stringEnd(css, i) - 1
		case startsURL(css, i):
			end := urlEnd(css, i)
			found = appendTarget(found, strings.TrimSuffix(css[i+len("url("):end], ")"))
			i = end - 1
		case hasPrefixFold(css[i:], "@import"):
			rest := strings.TrimLeft(css[i+len("@import"):], " \t\r\n\f")
			if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
				end := stringEnd(rest, 0)
				found = appendTarget(found, rest[:end])
				i = len(css) - len(rest) + end - 1
			}
		}
	}
	return found
}

func appendTarget(found []string, written string) []string {
	target := strings.TrimSpace(written)
	if target != "" && (target[0] == '"' || target[0] == '\'') {
		target = strings.TrimSuffix(target[1:], target[:1])
	}
	if target == "" {
		return found
	}
	return append(found, target)
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
}

func startsURL(css string, i int) bool {
	return (css[i] == 'u' || css[i] == 'U') && hasPrefixFold(css[i:], "url(") && (i == 0 || !isNameByte(css[i-1]))
}

// urlEnd returns the offset after the ")" that closes the url( starting at i.
func urlEnd(css string, i int) int {
	for j := i + len("url("); j < len(css); j++ {
		switch css[j] {
		case '"', '\'':
			j = stringEnd(css, j) - 1
		case '\\':
			j++
		case ')':
			return j + 1
		}
	}
	return len(css)
}

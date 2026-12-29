package stylesheet

import "strings"

type tokenKind int

const (
	tokenWord tokenKind = iota
	tokenFunction
	tokenHash
	tokenNumber
)

type token struct {
	kind       tokenKind
	text       string
	start, end int
}

func tokens(value string) []token {
	var found []token
	for i := 0; i < len(value); {
		switch c := value[i]; {
		case c == '"' || c == '\'':
			i = stringEnd(value, i)
		case startsURL(value, i):
			i = urlEnd(value, i)
		case startsNumber(value[i:]):
			t := numberToken(value, i)
			found, i = append(found, t), t.end
		case c == '#' || isNameByte(c):
			t := wordToken(value, i)
			found, i = append(found, t), t.end
		default:
			i++
		}
	}
	return found
}

func wordToken(value string, i int) token {
	end := nameEnd(value, i+1)
	t := token{kind: tokenWord, start: i, end: end}
	switch {
	case value[i] == '#':
		t.kind = tokenHash
	case end < len(value) && value[end] == '(':
		t.kind, t.end = tokenFunction, end+1
	}
	t.text = value[i:end]
	return t
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isNameByte(c byte) bool {
	return isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '-' || c == '_' || c >= 0x80
}

func nameEnd(value string, i int) int {
	for i < len(value) && isNameByte(value[i]) {
		i++
	}
	return i
}

func startsNumber(s string) bool {
	if s != "" && (s[0] == '-' || s[0] == '+') {
		s = s[1:]
	}
	s = strings.TrimPrefix(s, ".")
	return s != "" && isDigit(s[0])
}

func numberToken(value string, i int) token {
	end := i + 1
	for end < len(value) && (isDigit(value[end]) || value[end] == '.') {
		end++
	}
	end = nameEnd(value, end)
	if end < len(value) && value[end] == '%' {
		end++
	}
	return token{kind: tokenNumber, text: value[i:end], start: i, end: end}
}

func Variables(value string) []string {
	var names []string
	afterVar := false
	for _, t := range tokens(value) {
		if name, ok := strings.CutPrefix(t.text, "--"); ok && afterVar {
			names = append(names, name)
		}
		afterVar = t.kind == tokenFunction && strings.EqualFold(t.text, "var")
	}
	return names
}

// Zero lengths are left out.
func Lengths(value string) []string {
	var found []string
	for _, t := range tokens(value) {
		if t.kind == tokenNumber && isLength(t.text) {
			found = append(found, t.text)
		}
	}
	return found
}

func isLength(text string) bool {
	number := strings.TrimRight(text, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
	switch strings.ToLower(text[len(number):]) {
	case "px", "rem", "em":
		return strings.ContainsAny(number, "123456789")
	}
	return false
}

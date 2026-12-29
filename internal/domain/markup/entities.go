package markup

import (
	"html"
	"strings"
	"unicode/utf8"
)

// DecodeAttribute decodes the character references of an attribute value as browsers do there,
// which is not as in text: a named one without ";" stays as written before "=", a letter or a
// digit, so the query of an address keeps its "&copy=2".
func DecodeAttribute(written string) string {
	parts := strings.Split(written, "&")
	var b strings.Builder
	b.WriteString(parts[0])
	for _, part := range parts[1:] {
		b.WriteString(decodeReference(part))
	}
	return b.String()
}

// decodeReference decodes what follows one "&".
func decodeReference(after string) string {
	end := 0
	for end < len(after) && isAlphanumeric(after[end]) {
		end++
	}
	name, rest := after[:end], after[end:]
	switch {
	case name == "":
		// A number, or an "&" on its own.
		return html.UnescapeString("&" + after)
	case strings.HasPrefix(rest, ";"):
		// Go also decodes a prefix of an unknown name, which leaves the ";" behind.
		if decoded := html.UnescapeString("&" + name + ";"); decoded == ";" || !strings.HasSuffix(decoded, ";") {
			return decoded + rest[1:]
		}
	case !strings.HasPrefix(rest, "="):
		// One rune means the whole name is a legacy one and not only its start.
		if decoded := html.UnescapeString("&" + name); utf8.RuneCountInString(decoded) == 1 {
			return decoded + rest
		}
	}
	return "&" + after
}

func isAlphanumeric(c byte) bool { return isLetter(c) || c >= '0' && c <= '9' }

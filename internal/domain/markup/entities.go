package markup

import (
	"html"
	"strings"
	"unicode/utf8"
)

// Unlike in text, a named reference without ";" stays as written before "=", a letter or a digit,
// so "&copy=2" in a URL survives.
func DecodeAttribute(written string) string {
	parts := strings.Split(written, "&")
	var b strings.Builder
	b.WriteString(parts[0])
	for _, part := range parts[1:] {
		b.WriteString(decodeReference(part))
	}
	return b.String()
}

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

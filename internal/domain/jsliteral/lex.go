// Package jsliteral reads the literal parts of JavaScript and TypeScript sources: objects, lists,
// texts and numbers, without ever running code. It takes any input, in linear time.
package jsliteral

import "strings"

// Kind says what a token is.
type Kind uint8

// The kinds of tokens.
const (
	// Punct is one punctuation character, or "...".
	Punct Kind = iota
	Ident
	// String is a quoted text, or a template literal without holes; Text is what it says.
	String
	Number
	// Opaque is a regular expression or a template literal with holes.
	Opaque
)

// Token is one word of a source.
type Token struct {
	Kind Kind
	Text string
}

// Is tells whether the token is this punctuation or this identifier.
func (t Token) Is(text string) bool {
	return (t.Kind == Punct || t.Kind == Ident) && t.Text == text
}

type lexer struct {
	source string
	at     int
	tokens []Token
	// unclosed remembers, for each delimiter, up to where it is known not to close: without it a
	// line of unmatched quotes would be read once for every quote.
	unclosed map[byte]int
}

// Lex splits a source into tokens, leaving out spaces and comments.
func Lex(source string) []Token {
	l := &lexer{source: source, unclosed: map[byte]int{}}
	for l.at < len(l.source) {
		l.next()
	}
	return l.tokens
}

func (l *lexer) next() {
	c := l.source[l.at]
	switch {
	case strings.IndexByte(" \t\r\n", c) >= 0:
		l.at++
	case strings.HasPrefix(l.source[l.at:], "//"):
		l.skipPast("\n")
	case strings.HasPrefix(l.source[l.at:], "/*"):
		l.at += 2
		l.skipPast("*/")
	case c == '"' || c == '\'' || c == '`' || c == '/' && l.regexMayStart():
		l.quoted(c)
	case l.atNumber():
		l.run(Number, func(b byte) bool { return isWord(b) || b == '.' })
	case isWord(c):
		l.run(Ident, isWord)
	default:
		l.punct()
	}
}

func (l *lexer) atNumber() bool {
	rest := strings.TrimPrefix(l.source[l.at:], ".")
	return rest != "" && isDigit(rest[0])
}

func (l *lexer) punct() {
	width := 1
	if strings.HasPrefix(l.source[l.at:], "...") {
		width = 3
	}
	l.emit(Punct, l.source[l.at:l.at+width], width)
}

func (l *lexer) emit(kind Kind, text string, width int) {
	l.tokens = append(l.tokens, Token{kind, text})
	l.at += width
}

func (l *lexer) skipPast(end string) {
	found := strings.Index(l.source[l.at:], end)
	if found < 0 {
		l.at = len(l.source)
		return
	}
	l.at += found + len(end)
}

func (l *lexer) run(kind Kind, belongs func(byte) bool) {
	end := l.at + 1
	for end < len(l.source) && belongs(l.source[end]) {
		end++
	}
	l.emit(kind, l.source[l.at:end], end-l.at)
}

// quoted reads up to the closing delimiter. One that never closes is only punctuation, as the
// apostrophe of a text in markup is.
func (l *lexer) quoted(delimiter byte) {
	end, closed := l.closing(delimiter)
	if !closed {
		l.punct()
		return
	}
	body := l.source[l.at+1 : end]
	kind := String
	if delimiter == '/' || delimiter == '`' && strings.Contains(body, "${") {
		kind = Opaque
	}
	l.emit(kind, unescape(body), end+1-l.at)
}

// closing finds the delimiter that ends what starts here. Only a template takes several lines.
func (l *lexer) closing(delimiter byte) (int, bool) {
	if l.at < l.unclosed[delimiter] {
		return 0, false
	}
	i := l.at + 1
	for ; i < len(l.source); i++ {
		switch c := l.source[i]; {
		case c == '\\':
			i++
		case c == delimiter:
			return i, true
		case c == '\n' && delimiter != '`':
			l.unclosed[delimiter] = i
			return 0, false
		}
	}
	l.unclosed[delimiter] = len(l.source)
	return 0, false
}

// regexMayStart tells a regular expression from a division by what comes before.
func (l *lexer) regexMayStart() bool {
	if len(l.tokens) == 0 {
		return true
	}
	last := l.tokens[len(l.tokens)-1]
	if last.Kind == Ident {
		return last.Text == "return"
	}
	return last.Kind == Punct && strings.Contains("(,=:[!&|?{;", last.Text)
}

var escapes = strings.NewReplacer(`\\`, `\`, `\'`, `'`, `\"`, `"`, "\\`", "`", `\n`, " ", `\t`, " ", "\\\n", "")

func unescape(body string) string {
	if !strings.Contains(body, `\`) {
		return body
	}
	return escapes.Replace(body)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isWord(c byte) bool {
	return c == '_' || c == '$' || isDigit(c) || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

package expr

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeSyntax          = "expr.syntax"
	codeUnknownFunction = "expr.unknown_function"
	codeTooLong         = "expr.too_long"
	codeTooDeep         = "expr.too_deep"
)

// Far beyond any design: they bound the recursion of parsing and evaluating, which would
// otherwise end the process.
const (
	maxTokens  = 10_000
	maxNesting = 200
)

type kind int

const (
	eof kind = iota
	number
	text
	name
	punct
)

type token struct {
	kind       kind
	value      string // the text of a string literal is unescaped
	start, end int    // byte offsets in the source
}

var lexemes = []struct {
	kind    kind
	pattern *regexp.Regexp
}{
	{number, regexp.MustCompile(`^\d+(\.\d+)?([eE][+-]?\d+)?`)},
	{name, regexp.MustCompile(`^[\p{L}_$][\p{L}\p{N}_$]*`)},
	{text, regexp.MustCompile(`^('(\\.|[^'\\])*'|"(\\.|[^"\\])*")`)},
	{punct, regexp.MustCompile(`^(==|!=|<=|>=|&&|\|\||[-+*/%<>!?:.,;=()\[\]])`)},
}

var escapes = strings.NewReplacer(`\\`, `\`, `\'`, `'`, `\"`, `"`, `\n`, "\n", `\t`, "\t")

func syntaxAt(source string, offset int, expected string) error {
	column := utf8.RuneCountInString(source[:offset]) + 1
	message := fmt.Sprintf("expression %q: at column %d: expected %s", source, column, expected)
	return fault.New(fault.Invalid, codeSyntax, message, "")
}

func lex(source string) ([]token, error) {
	var tokens []token
	for at := 0; ; {
		at = len(source) - len(strings.TrimLeft(source[at:], " \t\r\n"))
		if at == len(source) {
			return append(tokens, token{kind: eof, start: at, end: at}), nil
		}
		if len(tokens) == maxTokens {
			message := fmt.Sprintf("an expression of %d bytes has more than %d parts", len(source), maxTokens)
			return nil, fault.New(fault.Invalid, codeTooLong, message, "Move the data to the state and keep expressions short")
		}
		t, ok := scan(source, at)
		if !ok {
			return nil, syntaxAt(source, at, "a value or an operator (is a quote left open?)")
		}
		tokens = append(tokens, t)
		at = t.end
	}
}

func scan(source string, at int) (token, bool) {
	for _, l := range lexemes {
		match := l.pattern.FindString(source[at:])
		if match == "" {
			continue
		}
		t := token{kind: l.kind, value: match, start: at, end: at + len(match)}
		if l.kind == text {
			t.value = escapes.Replace(match[1 : len(match)-1])
		}
		return t, true
	}
	return token{}, false
}

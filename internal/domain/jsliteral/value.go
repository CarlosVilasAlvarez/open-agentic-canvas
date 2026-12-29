package jsliteral

import "strings"

type Type uint8

const (
	// Anything that would have to be run: a call, a variable, a function, a spread.
	Unread Type = iota
	Text
	Num
	// true, false, null or undefined.
	Word
	Object
	List
)

type Value struct {
	Type    Type
	Text    string
	Entries []Entry
	Items   []Value
}

// The key of a spread starts with "...".
type Entry struct {
	Key   string
	Value Value
}

// The last duplicate key wins, as in JavaScript.
func (v Value) Get(key string) (Value, bool) {
	for i := len(v.Entries) - 1; i >= 0; i-- {
		if v.Entries[i].Key == key {
			return v.Entries[i].Value, true
		}
	}
	return Value{}, false
}

// maxDepth is far beyond any configuration: it only keeps a hostile file off the stack.
const maxDepth = 64

type parser struct {
	tokens []Token
	at     int
}

// Parse also returns the index of the token after the value.
func Parse(tokens []Token, at int) (Value, int) {
	p := &parser{tokens: tokens, at: at}
	v := p.value(0)
	return v, p.at
}

func (p *parser) peek() Token {
	if p.at >= len(p.tokens) {
		return Token{}
	}
	return p.tokens[p.at]
}

func (p *parser) done() bool { return p.at >= len(p.tokens) }

func (p *parser) value(depth int) Value {
	t := p.peek()
	switch {
	case depth > maxDepth:
		p.skip()
	case t.Is("{"):
		p.at++
		return p.object(depth + 1)
	case t.Is("["):
		p.at++
		return p.list(depth + 1)
	default:
		return p.scalar()
	}
	return Value{}
}

func (p *parser) scalar() Value {
	t := p.peek()
	p.at++
	switch {
	case t.Kind == String:
		return Value{Type: Text, Text: t.Text}
	case t.Kind == Number:
		return Value{Type: Num, Text: t.Text}
	case t.Is("-") && p.peek().Kind == Number:
		p.at++
		return Value{Type: Num, Text: "-" + p.tokens[p.at-1].Text}
	case t.Is("true") || t.Is("false") || t.Is("null") || t.Is("undefined"):
		return Value{Type: Word, Text: t.Text}
	}
	p.at--
	p.skip()
	return Value{}
}

// A type assertion keeps the value; anything else after it makes it Unread.
func (p *parser) member(depth int) Value {
	v := p.value(depth)
	switch t := p.peek(); {
	case p.done() || isEnd(t):
		return v
	case t.Is("as") || t.Is("satisfies"):
		p.skipType()
		return v
	}
	p.skip()
	return Value{}
}

func isEnd(t Token) bool {
	return t.Kind == Punct && (t.Text == "," || t.Text == "}" || t.Text == "]" || t.Text == ")" || t.Text == ";")
}

func (p *parser) skip() { p.skipUntil("([{", ")]}") }

// Angle brackets count too: their commas do not end a type.
func (p *parser) skipType() { p.skipUntil("([{<", ")]}>") }

func (p *parser) skipUntil(opening, closing string) {
	depth := 0
	for ; !p.done(); p.at++ {
		t := p.tokens[p.at]
		switch {
		case depth == 0 && isEnd(t):
			return
		case t.Kind != Punct:
		case strings.Contains(opening, t.Text):
			depth++
		case strings.Contains(closing, t.Text) && depth > 0:
			depth--
		}
	}
}

// Always consumes a token, or a stray closer would stall the reading.
func (p *parser) separator(closer string) (closed bool) {
	t := p.peek()
	p.at++
	return t.Is(closer)
}

func (p *parser) list(depth int) Value {
	v := Value{Type: List}
	for !p.done() {
		if p.peek().Is("]") {
			p.at++
			break
		}
		if p.peek().Is(",") {
			p.at++
			continue
		}
		v.Items = append(v.Items, p.member(depth))
		if p.separator("]") {
			break
		}
	}
	return v
}

func (p *parser) object(depth int) Value {
	v := Value{Type: Object}
	for !p.done() {
		if p.peek().Is("}") {
			p.at++
			break
		}
		if p.peek().Is(",") {
			p.at++
			continue
		}
		v.Entries = append(v.Entries, p.entry(depth))
		if p.separator("}") {
			break
		}
	}
	return v
}

func (p *parser) entry(depth int) Entry {
	t := p.peek()
	p.at++
	if t.Is("...") {
		name := "..." + p.peek().Text
		p.skip()
		return Entry{Key: name}
	}
	key := t.Text
	if t.Is("[") {
		p.at--
		p.skipUntil("[({", "])}")
		return Entry{Key: "[computed]"}
	}
	switch {
	case p.peek().Is(":"):
		p.at++
		return Entry{Key: key, Value: p.member(depth)}
	case p.done() || isEnd(p.peek()):
		// A shorthand names a variable.
		return Entry{Key: key}
	}
	p.skip()
	return Entry{Key: key}
}

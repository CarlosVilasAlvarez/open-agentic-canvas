package markup

import (
	"html"
	"strings"
)

// maxDepth is where browsers start flattening the tree.
const maxDepth = 512

// Parse reads a fragment. Anything a browser would read differently from how it is written is a
// fault that names the place and the fix.
func Parse(path, source string) (*Document, error) {
	p := &parser{doc: &Document{Path: path, Source: source, lines: lineStarts(source)}, src: source}
	if err := p.run(); err != nil {
		return nil, err
	}
	return p.doc, nil
}

type parser struct {
	doc  *Document
	src  string
	pos  int
	open []*Node
	// foreign says, for each open element, whether its content is SVG or MathML.
	foreign []bool
}

func (p *parser) run() error {
	for p.pos < len(p.src) {
		if err := p.step(); err != nil {
			return err
		}
	}
	if len(p.open) > 0 {
		n := p.open[len(p.open)-1]
		return p.unclosed(n, "the end of the file")
	}
	return nil
}

func (p *parser) unclosed(n *Node, found string) error {
	return p.doc.invalid(n.Start, codeUnclosed, "Add </"+n.Tag+"> where the element ends",
		"<%s> is never closed: found %s instead", n.Tag, found)
}

func (p *parser) step() error {
	rest := p.src[p.pos:]
	switch {
	case strings.HasPrefix(rest, "<!--"):
		return p.comment()
	case strings.HasPrefix(rest, cdataStart) && p.inForeign():
		return p.cdata()
	case strings.HasPrefix(rest, "<!"):
		return p.declaration()
	case strings.HasPrefix(rest, "</"):
		return p.closeTag()
	case len(rest) > 1 && rest[0] == '<' && isLetter(rest[1]):
		return p.openTag()
	case rest[0] == '<' && !isPlainLessThan(rest):
		return p.doc.invalid(p.pos, codeSyntax, "Write &lt; for a literal <", "stray <")
	}
	return p.text()
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' }

func isPlainLessThan(rest string) bool {
	return len(rest) > 1 && (isSpace(rest[1]) || rest[1] >= '0' && rest[1] <= '9')
}

func (p *parser) text() error {
	start := p.pos
	for {
		next := strings.IndexByte(p.src[p.pos+1:], '<')
		if next < 0 {
			p.pos = len(p.src)
			break
		}
		p.pos += 1 + next
		if !isPlainLessThan(p.src[p.pos:]) {
			break
		}
	}
	n := &Node{Kind: Text, Text: html.UnescapeString(p.src[start:p.pos]), Start: start, End: p.pos}
	if r := textRewrite(p.open, n.Text); r != nil {
		return p.invalid(start, codeNesting, r.fix, "%s", r.problem)
	}
	p.add(n)
	return nil
}

const cdataStart, cdataEnd = "<![CDATA[", "]]>"

// cdata is text written verbatim, which only SVG and MathML have.
func (p *parser) cdata() error {
	start := p.pos
	content, _, closed := strings.Cut(p.src[start+len(cdataStart):], cdataEnd)
	if !closed {
		return p.invalid(start, codeSyntax, "End it with ]]>", "unterminated CDATA section")
	}
	p.pos = start + len(cdataStart) + len(content) + len(cdataEnd)
	p.add(&Node{Kind: Text, Text: content, Start: start, End: p.pos})
	return nil
}

func (p *parser) add(n *Node) {
	if len(p.open) == 0 {
		p.doc.Children = append(p.doc.Children, n)
		return
	}
	n.Parent = p.open[len(p.open)-1]
	n.Parent.Children = append(n.Parent.Children, n)
}

func (p *parser) comment() error {
	start := p.pos
	body := p.src[start+4:]
	end := strings.Index(body, "-->")
	if end < 0 {
		return p.doc.invalid(start, codeSyntax, "End the comment with -->", "unterminated comment")
	}
	content := body[:end]
	if strings.HasPrefix(content, ">") || strings.HasPrefix(content, "->") || strings.Contains(content, "--!>") {
		return p.doc.invalid(start, codeSyntax, "Remove the > that follows the dashes",
			"browsers end this comment before the -->")
	}
	p.pos = start + 4 + end + 3
	p.add(&Node{Kind: Comment, Text: content, Start: start, End: p.pos})
	return nil
}

const fragmentFix = "A board is a fragment: send only the content, without <!doctype>, <html>, <head> or <body>"

func (p *parser) declaration() error {
	const doctype = "<!doctype"
	if rest := p.src[p.pos:]; len(rest) >= len(doctype) && strings.EqualFold(rest[:len(doctype)], doctype) {
		return p.doc.invalid(p.pos, codeDocument, fragmentFix, "<!doctype> belongs to a full document")
	}
	return p.doc.invalid(p.pos, codeSyntax, "Write a comment as <!-- -->", "unexpected <!")
}

// name reads a tag or attribute name up to the first delimiter.
func (p *parser) name(delimiters string) string {
	start := p.pos
	for p.pos < len(p.src) && !isSpace(p.src[p.pos]) && strings.IndexByte(delimiters, p.src[p.pos]) < 0 {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *parser) skipSpace() {
	for p.pos < len(p.src) && isSpace(p.src[p.pos]) {
		p.pos++
	}
}

func (p *parser) peek() byte {
	if p.pos < len(p.src) {
		return p.src[p.pos]
	}
	return 0
}

func (p *parser) inForeign() bool {
	return len(p.foreign) > 0 && p.foreign[len(p.foreign)-1]
}

// checkTagName rejects names that no element of a fragment can have where the parser stands.
func (p *parser) checkTagName(start int, tag string) error {
	lower := strings.ToLower(tag)
	switch {
	case strings.ContainsAny(tag, "<\"'=&`"):
		return p.doc.invalid(start, codeSyntax, "Write &lt; for a literal <", "malformed tag name %q", tag)
	case documentElements[lower]:
		return p.doc.invalid(start, codeDocument, fragmentFix, "<%s> belongs to a full document", tag)
	case tag != lower && !p.inForeign():
		return p.doc.invalid(start, codeUppercaseTag, "Write <"+lower+">", "<%s> must be lowercase", tag)
	}
	return nil
}

func (p *parser) openTag() error {
	n := &Node{Kind: Element, Start: p.pos}
	p.pos++
	n.Tag = p.name("/>")
	if err := p.checkTagName(n.Start, n.Tag); err != nil {
		return err
	}
	selfClosed, err := p.attributes(n)
	if err != nil {
		return err
	}
	return p.enter(n, selfClosed)
}

// enter places a parsed open tag in the tree and, unless it is empty, opens it.
func (p *parser) enter(n *Node, selfClosed bool) error {
	if err := p.checkPlace(n, selfClosed); err != nil {
		return err
	}
	n.OpenEnd = p.pos
	p.add(n)
	switch {
	case selfClosed || voidElements[n.Tag]:
		n.CloseStart, n.End = n.OpenEnd, n.OpenEnd
		return nil
	case isRawText(n.Tag) || isEscapableRawText(n.Tag):
		return p.rawText(n)
	}
	return p.push(n)
}

// checkPlace rejects an element that a browser would not leave where it is written.
func (p *parser) checkPlace(n *Node, selfClosed bool) error {
	foreign := p.inForeign()
	var r *rewrite
	if foreign {
		r = foreignRewrite(p.open[len(p.open)-1].Tag, n.Tag)
	} else {
		r = nestingRewrite(p.open, n.Tag)
	}
	if r != nil {
		return p.invalid(n.Start, codeNesting, r.fix, "%s", r.problem)
	}
	if selfClosed && !foreign && n.Tag != "svg" && n.Tag != "math" && !voidElements[n.Tag] {
		return p.invalid(n.Start, codeSelfClosed, "Write <"+n.Tag+"></"+n.Tag+">",
			"<%s/> does not close the element in HTML", n.Tag)
	}
	return nil
}

func (p *parser) invalid(offset int, code, fix, format string, args ...any) error {
	return p.doc.invalid(offset, code, fix, format, args...)
}

// push opens an element: what follows is its content.
func (p *parser) push(n *Node) error {
	if len(p.open) >= maxDepth {
		return p.invalid(n.Start, codeSyntax, "Flatten the structure", "elements are nested more than %d deep", maxDepth)
	}
	p.foreign = append(p.foreign, contentIsForeign(n.Tag, p.inForeign()))
	p.open = append(p.open, n)
	return nil
}

// eat moves past token when it comes next.
func (p *parser) eat(token string) bool {
	if !strings.HasPrefix(p.src[p.pos:], token) {
		return false
	}
	p.pos += len(token)
	return true
}

func (p *parser) done() bool { return p.pos >= len(p.src) }

// attributes reads up to the end of an open tag and reports whether it ended in />.
func (p *parser) attributes(n *Node) (selfClosed bool, err error) {
	seen := map[string]bool{}
	for {
		p.skipSpace()
		switch {
		case p.eat(">"):
			return false, nil
		case p.eat("/>"):
			return true, nil
		case p.done():
			return false, p.invalid(n.Start, codeSyntax, "End the tag with >", "unterminated <%s tag", n.Tag)
		}
		attr, err := p.attribute()
		if err != nil {
			return false, err
		}
		key := attr.Name
		if !p.inForeign() {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return false, p.invalid(attr.Start, codeDuplicateAttribute, "Keep one of them",
				"<%s> has the attribute %s twice", n.Tag, attr.Name)
		}
		seen[key] = true
		n.Attrs = append(n.Attrs, attr)
	}
}

func (p *parser) attribute() (Attr, error) {
	attr := Attr{Start: p.pos}
	attr.Name = p.name("=/>\"'<")
	if attr.Name == "" || strings.IndexByte("\"'<", p.peek()) >= 0 {
		return attr, p.doc.invalid(p.pos, codeSyntax, "Write attributes as name=\"value\", and close the tag with >",
			"unexpected %q inside a tag", p.peek())
	}
	attr.End = p.pos
	p.skipSpace()
	if p.peek() != '=' {
		attr.Bare = true
		p.pos = attr.End
		return attr, nil
	}
	p.pos++
	p.skipSpace()
	return p.value(attr)
}

func (p *parser) value(attr Attr) (Attr, error) {
	quote := p.peek()
	if quote != '"' && quote != '\'' {
		return attr, p.doc.invalid(attr.Start, codeUnquotedAttribute, "Write "+attr.Name+"=\"...\"",
			"the value of %s is not quoted", attr.Name)
	}
	p.pos++
	length := strings.IndexByte(p.src[p.pos:], quote)
	if length < 0 {
		return attr, p.doc.invalid(attr.Start, codeSyntax, "Add the closing quote",
			"the value of %s is never closed", attr.Name)
	}
	attr.Value = DecodeAttribute(p.src[p.pos : p.pos+length])
	p.pos += length + 1
	attr.End = p.pos
	if next := p.peek(); next != 0 && !isSpace(next) && next != '/' && next != '>' {
		return attr, p.doc.invalid(p.pos, codeSyntax, "Put a space between attributes",
			"unexpected %q after the value of %s", next, attr.Name)
	}
	return attr, nil
}

// rawText reads the content of an element that holds no markup, up to its close tag.
func (p *parser) rawText(n *Node) error {
	end := closeTagIndex(p.src, p.pos, n.Tag)
	if end < 0 {
		return p.invalid(n.Start, codeSyntax, "Add </"+n.Tag+">", "<%s> is never closed", n.Tag)
	}
	if end > p.pos {
		content := p.src[p.pos:end]
		if isEscapableRawText(n.Tag) {
			content = html.UnescapeString(content)
		}
		n.Children = []*Node{{Kind: Text, Text: content, Parent: n, Start: p.pos, End: end}}
	}
	p.pos = end
	if err := p.push(n); err != nil {
		return err
	}
	return p.closeTag()
}

// closeTagIndex finds where the close tag of a raw text element starts, ignoring case as browsers
// do.
func closeTagIndex(src string, from int, tag string) int {
	for {
		i := strings.Index(src[from:], "</")
		if i < 0 {
			return -1
		}
		from += i
		name := from + 2
		after := name + len(tag)
		if after < len(src) && strings.EqualFold(src[name:after], tag) &&
			(isSpace(src[after]) || src[after] == '>' || src[after] == '/') {
			return from
		}
		from = name
	}
}

func (p *parser) closeTag() error {
	start := p.pos
	p.pos += 2
	tag := p.name("/><")
	p.skipSpace()
	if tag == "" || p.peek() != '>' {
		return p.doc.invalid(start, codeSyntax, "Write a close tag as </name>", "malformed close tag")
	}
	p.pos++
	if len(p.open) == 0 || p.open[len(p.open)-1].Tag != tag {
		return p.mismatch(start, tag)
	}
	last := len(p.open) - 1
	p.open[last].CloseStart, p.open[last].End = start, p.pos
	p.open, p.foreign = p.open[:last], p.foreign[:last]
	return nil
}

// mismatch explains a close tag that does not close the innermost open element.
func (p *parser) mismatch(start int, tag string) error {
	lower := strings.ToLower(tag)
	if tag != lower && !p.inForeign() {
		return p.doc.invalid(start, codeUppercaseTag, "Write </"+lower+">", "</%s> must be lowercase", tag)
	}
	if isOpen(p.open, tag) {
		line, column := p.doc.Position(start)
		inner := p.open[len(p.open)-1]
		return p.doc.invalid(inner.Start, codeUnclosed, "Add </"+inner.Tag+"> where the element ends",
			"<%s> is never closed: found </%s> at %d:%d instead", inner.Tag, tag, line, column)
	}
	fix := "Remove it, or add the matching <" + tag + ">"
	if voidElements[tag] {
		fix = "Remove it: <" + tag + "> has no close tag"
	}
	return p.doc.invalid(start, codeUnexpectedClose, fix, "</%s> closes nothing", tag)
}

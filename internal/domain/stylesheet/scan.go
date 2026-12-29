// Package stylesheet is a light scanner of CSS. It finds declarations, variables and raw values
// without being a parser: it never fails, and skips what it cannot make sense of.
package stylesheet

import "strings"

// Declaration is one property of a rule.
type Declaration struct {
	// Selector joins nested selectors with " ", or puts the outer one where "&" stands.
	Selector string
	// AtRule is the at-rules around the declaration, such as "@media (min-width: 700px)", nested
	// ones joined with " ".
	AtRule   string
	Property string
	Value    string
	// Offset is where the property starts in the css.
	Offset int
}

// Scan lists the declarations of a stylesheet in order.
func Scan(css string) []Declaration {
	s := newScanner(css)
	s.run()
	return s.declarations
}

// ScanInline lists the declarations of the content of a style attribute.
func ScanInline(style string) []Declaration {
	s := newScanner(style)
	s.blocks = []block{{}}
	s.run()
	return s.declarations
}

// MediaQueries lists the distinct preludes of @media and @container in order.
func MediaQueries(css string) []string {
	var found distinct
	for _, prelude := range preludes(css) {
		if name, _ := atRule(prelude); name == "@media" || name == "@container" {
			found.add(prelude)
		}
	}
	return found.values
}

func preludes(css string) []string {
	s := newScanner(css)
	s.run()
	return s.preludes
}

// atRule splits "@media screen" into its name in lowercase and what follows.
func atRule(prelude string) (name, rest string) {
	if !strings.HasPrefix(prelude, "@") {
		return "", ""
	}
	end := 1
	for end < len(prelude) && isNameByte(prelude[end]) {
		end++
	}
	return strings.ToLower(prelude[:end]), strings.TrimSpace(prelude[end:])
}

func isKeyframes(name string) bool { return strings.HasSuffix(name, "keyframes") }

type distinct struct {
	values []string
	seen   map[string]bool
}

func (d *distinct) add(value string) {
	if d.seen == nil {
		d.seen = map[string]bool{}
	}
	if !d.seen[value] {
		d.seen[value] = true
		d.values = append(d.values, value)
	}
}

// block is what surrounds the declarations between two braces.
type block struct {
	selector, atRule string
	inKeyframes      bool
}

// maxPrelude is far beyond any design: nested "&" doubles a selector at every level.
const maxPrelude = 4096

// bounded returns longer, or kept when longer would pass the limit.
func bounded(kept string, length int, longer func() string) string {
	if length > maxPrelude {
		return kept
	}
	return longer()
}

type scanner struct {
	// css has its comments blanked, so offsets are those of the original.
	css          string
	blocks       []block
	declarations []Declaration
	preludes     []string
}

func newScanner(css string) *scanner {
	return &scanner{css: blankComments(css)}
}

// piece is the text that ends in one of "{", ";" or "}".
type piece struct {
	start, end int
	terminator byte
}

// pieces cuts a stylesheet at the braces and semicolons that are not inside strings or brackets.
func pieces(css string) []piece {
	var found []piece
	start, depth := 0, 0
	for i := 0; i < len(css); i++ {
		switch c := css[i]; c {
		case '"', '\'':
			i = stringEnd(css, i) - 1
		case '\\':
			i++
		case '(', '[':
			depth++
		case ')', ']':
			depth = max(0, depth-1)
		case '{', ';', '}':
			if c == ';' && depth > 0 {
				continue
			}
			found = append(found, piece{start, i, c})
			start, depth = i+1, 0
		}
	}
	if start < len(css) {
		found = append(found, piece{start, len(css), ';'})
	}
	return found
}

func (s *scanner) run() {
	for _, p := range pieces(s.css) {
		s.read(p)
	}
}

func (s *scanner) read(p piece) {
	if p.terminator == '{' {
		s.openBlock(strings.Join(strings.Fields(s.css[p.start:p.end]), " "))
		return
	}
	s.declaration(p.start, p.end)
	if p.terminator == '}' && len(s.blocks) > 0 {
		s.blocks = s.blocks[:len(s.blocks)-1]
	}
}

func (s *scanner) current() block {
	if len(s.blocks) == 0 {
		return block{}
	}
	return s.blocks[len(s.blocks)-1]
}

func (s *scanner) openBlock(prelude string) {
	s.preludes = append(s.preludes, prelude)
	b := s.current()
	switch name, _ := atRule(prelude); {
	case name != "":
		b.atRule = bounded(b.atRule, len(b.atRule)+1+len(prelude), func() string {
			return strings.TrimPrefix(b.atRule+" "+prelude, " ")
		})
		if isKeyframes(name) {
			b.selector, b.inKeyframes = "", true
		}
	case b.inKeyframes || b.selector == "":
		b.selector = prelude
	case strings.Contains(prelude, "&"):
		length := len(prelude) + strings.Count(prelude, "&")*len(b.selector)
		b.selector = bounded(b.selector, length, func() string { return strings.ReplaceAll(prelude, "&", b.selector) })
	default:
		b.selector = bounded(b.selector, len(b.selector)+1+len(prelude), func() string { return b.selector + " " + prelude })
	}
	s.blocks = append(s.blocks, b)
}

func (s *scanner) declaration(start, end int) {
	if len(s.blocks) == 0 {
		return
	}
	text := s.css[start:end]
	property, value, found := strings.Cut(text, ":")
	offset := start + len(text) - len(strings.TrimLeft(text, " \t\r\n\f"))
	property = strings.TrimSpace(property)
	if !found || property == "" || strings.HasPrefix(property, "@") {
		return
	}
	b := s.current()
	s.declarations = append(s.declarations, Declaration{
		Selector: b.selector, AtRule: b.atRule, Property: property,
		Value: strings.TrimSpace(value), Offset: offset,
	})
}

// stringEnd returns the offset after the string that opens at i. An unterminated string ends at
// the end of its line, as in browsers.
func stringEnd(css string, i int) int {
	for j := i + 1; j < len(css); j++ {
		switch css[j] {
		case '\\':
			j++
		case css[i]:
			return j + 1
		case '\n':
			return j
		}
	}
	return len(css)
}

// blankComments replaces every comment with spaces.
func blankComments(css string) string {
	if !strings.Contains(css, "/*") {
		return css
	}
	out := []byte(css)
	for i := 0; i < len(css); i++ {
		switch {
		case css[i] == '"' || css[i] == '\'':
			i = stringEnd(css, i) - 1
		case css[i] == '\\':
			i++
		case startsURL(css, i):
			i = urlEnd(css, i) - 1
		case strings.HasPrefix(css[i:], "/*"):
			end := len(css)
			if n := strings.Index(css[i+2:], "*/"); n >= 0 {
				end = i + 2 + n + 2
			}
			for ; i < end; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
		}
	}
	return string(out)
}

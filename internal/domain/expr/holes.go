package expr

import "strings"

// Text or Expr is set, never both.
type Segment struct {
	Text string
	Expr *Expr
}

func Holes(source string) ([]Segment, error) {
	var segments []Segment
	for source != "" {
		before, after, found := strings.Cut(source, "{{")
		if before != "" {
			segments = append(segments, Segment{Text: before})
		}
		if !found {
			break
		}
		end := closing(after)
		if end < 0 {
			return nil, syntaxAt(source, len(source), `"}}" to close "{{"`)
		}
		e, err := Parse(after[:end])
		if err != nil {
			return nil, err
		}
		segments = append(segments, Segment{Expr: e})
		source = after[end+2:]
	}
	return segments, nil
}

func closing(source string) int {
	var quote byte
	for i := 0; i < len(source); i++ {
		switch c := source[i]; {
		case quote != 0 && c == '\\':
			i++
		case c == quote:
			quote = 0
		case quote != 0:
		case c == '\'' || c == '"':
			quote = c
		case strings.HasPrefix(source[i:], "}}"):
			return i
		}
	}
	return -1
}

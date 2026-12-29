package tokens

import (
	"cmp"
	"fmt"
	"strings"
)

// CSS writes the variables of the set, its themes and one class per text style.
func (s *Set) CSS() string {
	var b strings.Builder
	b.WriteString(":root{")
	declare(&b, s.tokens)
	for _, t := range s.texts {
		textVariables(&b, t.written)
	}
	b.WriteString("}\n")
	for _, t := range s.themes {
		fmt.Fprintf(&b, ":root[data-theme=%q]{", t.name)
		declare(&b, t.tokens)
		b.WriteString("}\n")
	}
	for _, t := range s.texts {
		fmt.Fprintf(&b, ".text-%s{font:var(--text-%[1]s)", t.written.Name)
		if t.written.Spacing != "" {
			fmt.Fprintf(&b, ";letter-spacing:var(--text-%s-spacing)", t.written.Name)
		}
		b.WriteString("}\n")
	}
	return b.String()
}

// asCSS writes references as variables.
func asCSS(value string) string {
	return reference.ReplaceAllStringFunc(value, func(match string) string {
		return "var(--" + cssName(match[1:len(match)-1]) + ")"
	})
}

func declare(b *strings.Builder, tokens []Token) {
	for _, t := range tokens {
		fmt.Fprintf(b, "--%s:%s;", t.Name, asCSS(t.Value))
	}
}

func textVariables(b *strings.Builder, t TextStyle) {
	prefix := "--text-" + t.Name
	fmt.Fprintf(b, "%s:%s %s/%s %s;", prefix,
		asCSS(cmp.Or(t.Weight, "400")), asCSS(t.Size),
		asCSS(cmp.Or(t.Line, "normal")), asCSS(cmp.Or(t.Font, "sans-serif")))
	for _, v := range [][2]string{{"size", t.Size}, {"weight", t.Weight}, {"line", t.Line}, {"spacing", t.Spacing}} {
		if v[1] != "" {
			fmt.Fprintf(b, "%s-%s:%s;", prefix, v[0], asCSS(v[1]))
		}
	}
}

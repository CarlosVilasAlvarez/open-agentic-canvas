package markup

import "strings"

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
)

func EscapeText(s string) string { return textEscaper.Replace(s) }

// Safe only inside a double-quoted attribute.
func EscapeAttr(s string) string { return attrEscaper.Replace(s) }

func Render(nodes []*Node) string {
	var b strings.Builder
	for _, n := range nodes {
		render(&b, n, n.Parent != nil && isRawText(n.Parent.Tag))
	}
	return b.String()
}

func render(b *strings.Builder, n *Node, raw bool) {
	switch n.Kind {
	case Text:
		if raw {
			b.WriteString(n.Text)
		} else {
			b.WriteString(EscapeText(n.Text))
		}
	case Comment:
		b.WriteString("<!--" + n.Text + "-->")
	case Element:
		renderElement(b, n)
	}
}

func renderElement(b *strings.Builder, n *Node) {
	b.WriteString("<" + n.Tag)
	for _, a := range n.Attrs {
		b.WriteString(" " + a.Name)
		if !a.Bare {
			b.WriteString(`="` + EscapeAttr(a.Value) + `"`)
		}
	}
	b.WriteByte('>')
	if voidElements[n.Tag] && len(n.Children) == 0 {
		return
	}
	for _, child := range n.Children {
		render(b, child, isRawText(n.Tag))
	}
	b.WriteString("</" + n.Tag + ">")
}

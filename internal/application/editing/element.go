package editing

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// written turns a JSON value into what an attribute or a property holds. It says false for null
// and false, which remove it.
func written(value any) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case bool:
		return "", v
	case string:
		return v, true
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), true
	}
	text, err := json.Marshal(value)
	return string(text), err == nil
}

func (d *draft) attrSteps(attrs map[string]any) []step {
	var steps []step
	for _, name := range slices.Sorted(maps.Keys(attrs)) {
		steps = append(steps, d.attrStep(name, attrs[name]))
	}
	return steps
}

func (d *draft) attrStep(name string, value any) step {
	return func(doc *markup.Document, node *markup.Node) error {
		if name == "" || strings.ContainsAny(name, " \t\n\"'<>/=") {
			return fault.Newf(fault.Invalid, codeAttrName, "%q is not an attribute name", name).
				WithFix("Use a name such as class, href or data-on-click")
		}
		text, keep := written(value)
		if !keep {
			return d.removeAttr(doc, node, name)
		}
		edit := markup.AttrEdit(doc, node, name, text)
		if value == true {
			edit.Text = strings.TrimSuffix(edit.Text, `=""`)
		}
		return d.change(edit)
	}
}

func (d *draft) removeAttr(doc *markup.Document, node *markup.Node, name string) error {
	if edit, ok := markup.RemoveAttrEdit(doc, node, name); ok {
		return d.change(edit)
	}
	return nil
}

func (d *draft) setOrRemove(doc *markup.Document, node *markup.Node, name, value string) error {
	if value == "" {
		return d.removeAttr(doc, node, name)
	}
	return d.change(markup.AttrEdit(doc, node, name, value))
}

// declarations splits an inline style at the semicolons that are not inside quotes, brackets or
// holes.
func declarations(style string) []string {
	var found []string
	start, depth, quote := 0, 0, rune(0)
	for i, c := range style {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '(' || c == '{':
			depth++
		case c == ')' || c == '}':
			depth--
		case c == ';' && depth <= 0:
			found = append(found, style[start:i])
			start = i + 1
		}
	}
	found = append(found, style[start:])
	for i := range found {
		found[i] = strings.TrimSpace(found[i])
	}
	return slices.DeleteFunc(found, func(s string) bool { return s == "" })
}

// merged changes the properties of an inline style, keeping the order of those it has.
func merged(style string, changes map[string]any) string {
	list := declarations(style)
	for _, property := range slices.Sorted(maps.Keys(changes)) {
		at := slices.IndexFunc(list, func(d string) bool {
			name, _, _ := strings.Cut(d, ":")
			return strings.TrimSpace(name) == property
		})
		value, keep := written(changes[property])
		switch {
		case !keep && at >= 0:
			list = slices.Delete(list, at, at+1)
		case keep && at >= 0:
			list[at] = property + ": " + value
		case keep:
			list = append(list, property+": "+value)
		}
	}
	return strings.Join(list, "; ")
}

func (d *draft) styleStep(changes map[string]any) step {
	return func(doc *markup.Document, node *markup.Node) error {
		style, _ := node.Attr("style")
		return d.setOrRemove(doc, node, "style", merged(style, changes))
	}
}

func (d *draft) classStep(change string) step {
	return func(doc *markup.Document, node *markup.Node) error {
		value, _ := node.Attr("class")
		classes := strings.Fields(value)
		for _, word := range strings.Fields(change) {
			name := word[1:]
			switch {
			case word[0] == '+' && !slices.Contains(classes, name):
				classes = append(classes, name)
			case word[0] == '-':
				classes = slices.DeleteFunc(classes, func(c string) bool { return c == name })
			case word[0] != '+':
				return fault.Newf(fault.Invalid, codeClass, "class %q does not say whether to add or remove", word).
					WithFix("Write +%s or -%s, or set attrs.class to replace them all", word, word)
			}
		}
		return d.setOrRemove(doc, node, "class", strings.Join(classes, " "))
	}
}

// hasContent refuses elements that cannot hold anything, such as <img>.
func hasContent(node *markup.Node) error {
	if node.OpenEnd != node.End {
		return nil
	}
	return fault.Newf(fault.Invalid, codeEmptyTag, "<%s> has no content", node.Tag).
		WithFix("Change its attrs, or insert before or after it")
}

func (d *draft) textStep(text string) step {
	return func(_ *markup.Document, node *markup.Node) error {
		if err := hasContent(node); err != nil {
			return err
		}
		if slices.ContainsFunc(node.Children, func(c *markup.Node) bool { return c.Kind == markup.Element }) {
			return fault.Newf(fault.Invalid, codeChildren, "<%s> has child elements, so text would drop them", node.Tag).
				WithFix("Name the child that holds the text, or send html")
		}
		if node.Tag != "script" && node.Tag != "style" {
			text = markup.EscapeText(text)
		}
		// Only what is between the surrounding space changes.
		content := d.src[node.OpenEnd:node.CloseStart]
		start, end := node.OpenEnd, node.CloseStart
		if trimmed := strings.TrimSpace(content); trimmed != "" {
			start += strings.Index(content, trimmed)
			end = start + len(trimmed)
		}
		return d.change(markup.Edit{Start: start, End: end, Text: text})
	}
}

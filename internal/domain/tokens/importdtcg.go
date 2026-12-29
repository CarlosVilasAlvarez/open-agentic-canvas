package tokens

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

const importName = "import"

// ImportDTCG reads a W3C design tokens file, or a plain nested object of values, as changes for
// Update.
func ImportDTCG(data []byte) (map[string]any, error) {
	decoded, err := jsonfile.Decode(data)
	if err != nil {
		return nil, syntaxFault(importName, err.Error())
	}
	root, ok := decoded.(*jsonfile.Object)
	if !ok {
		return nil, badValue(importName, []string{"the document"}, "must be an object of groups")
	}
	if !isDTCG(root) {
		return importPlain(root)
	}
	changes := imported{}
	return changes, changes.node(root, nil, "")
}

func importPlain(root *jsonfile.Object) (map[string]any, error) {
	if _, err := flatten(importName, root, nil); err != nil {
		return nil, err
	}
	plain, _ := jsonfile.Plain(root).(map[string]any)
	return plain, nil
}

func isDTCG(o *jsonfile.Object) bool {
	return slices.ContainsFunc(o.Keys(), func(key string) bool {
		v, _ := o.Get(key)
		child, ok := v.(*jsonfile.Object)
		return key == "$value" || ok && isDTCG(child)
	})
}

// imported is the changes being collected from a DTCG file.
type imported map[string]any

func (changes imported) node(o *jsonfile.Object, path []string, inherited string) error {
	if t, ok := o.Get("$type"); ok {
		inherited = fmt.Sprint(t)
	}
	if value, ok := o.Get("$value"); ok {
		return changes.token(value, path, inherited)
	}
	for _, key := range o.Keys() {
		if strings.HasPrefix(key, "$") {
			continue
		}
		v, _ := o.Get(key)
		child, ok := v.(*jsonfile.Object)
		below := append(slices.Clip(path), cleanSegment(key))
		if !ok {
			return badValue(importName, below, "has no $value")
		}
		if err := changes.node(child, below, inherited); err != nil {
			return err
		}
	}
	return nil
}

func (changes imported) token(value any, path []string, kind string) error {
	if len(path) == 0 {
		return badValue(importName, []string{"the document"}, "cannot be a single token")
	}
	if kind == "typography" {
		return changes.typography(value, path)
	}
	written, ok := dtcgValue(value, kind)
	if !ok {
		return badValue(importName, path, "has a $value this tool cannot read")
	}
	target := slices.Clone(path)
	if len(target) == 1 {
		target = []string{"other", target[0]}
	}
	target[0] = importGroup(target[0])
	nest(changes, target, written)
	return nil
}

var typographyFields = [][2]string{
	{"fontFamily", "font"}, {"fontSize", "size"}, {"fontWeight", "weight"},
	{"lineHeight", "line"}, {"letterSpacing", "spacing"},
}

func (changes imported) typography(value any, path []string) error {
	composite, ok := value.(*jsonfile.Object)
	if !ok {
		return badValue(importName, path, "must have an object as typography $value")
	}
	style := map[string]any{}
	for _, field := range typographyFields {
		v, present := composite.Get(field[0])
		if !present {
			continue
		}
		written, ok := dtcgValue(v, field[0])
		if !ok {
			return badValue(importName, append(slices.Clip(path), field[0]), "cannot be read")
		}
		style[field[1]] = written
	}
	if len(path) > 1 && (path[0] == textKey || path[0] == "typography") {
		path = path[1:]
	}
	nest(changes, []string{textKey, strings.Join(path, "-")}, style)
	return nil
}

// alias rewrites a {a.b} reference the way its target was renamed.
func alias(value string) string {
	return reference.ReplaceAllStringFunc(value, func(match string) string {
		parts := strings.Split(match[1:len(match)-1], ".")
		for i := range parts {
			parts[i] = cleanSegment(parts[i])
		}
		if len(parts) == 1 {
			parts = []string{"other", parts[0]}
		}
		parts[0] = importGroup(parts[0])
		return "{" + strings.Join(parts, ".") + "}"
	})
}

// dtcgValue writes a $value as CSS text, or keeps a number.
func dtcgValue(value any, kind string) (any, bool) {
	switch v := value.(type) {
	case string:
		return alias(v), true
	case json.Number:
		return jsonfile.Plain(v), true
	case []any:
		return dtcgList(v, kind)
	case *jsonfile.Object:
		return dtcgObject(v)
	}
	return nil, false
}

func dtcgList(list []any, kind string) (any, bool) {
	parts := make([]string, len(list))
	for i, item := range list {
		written, ok := dtcgValue(item, kind)
		if !ok {
			return nil, false
		}
		parts[i] = fmt.Sprint(written)
		if kind == "fontFamily" && strings.Contains(parts[i], " ") {
			parts[i] = "'" + parts[i] + "'"
		}
	}
	if kind == "cubicBezier" {
		return "cubic-bezier(" + strings.Join(parts, ", ") + ")", true
	}
	return strings.Join(parts, ", "), true
}

// dtcgObject reads dimensions and durations, colours and shadows.
func dtcgObject(o *jsonfile.Object) (any, bool) {
	text := func(key string) (string, bool) {
		v, present := o.Get(key)
		if !present {
			return "", false
		}
		written, ok := dtcgValue(v, "")
		return fmt.Sprint(written), ok
	}
	if unit, ok := text("unit"); ok {
		amount, ok := text("value")
		return amount + unit, ok
	}
	if hex, ok := text("hex"); ok {
		return hex, true
	}
	var shadow []string
	for _, key := range []string{"offsetX", "offsetY", "blur", "spread", "color"} {
		if part, ok := text(key); ok {
			shadow = append(shadow, part)
		}
	}
	_, hasOffset := o.Get("offsetX")
	return strings.Join(shadow, " "), hasOffset
}

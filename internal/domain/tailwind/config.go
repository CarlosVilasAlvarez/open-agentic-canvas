// Package tailwind reads the theme of a Tailwind configuration file without running it, and
// writes it as CSS custom properties with the names of Tailwind 4.
package tailwind

import (
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsliteral"
)

// Theme is what a configuration file says about the look.
type Theme struct {
	// CSS declares every value that could be read, under :root.
	CSS string
	// Skipped names what could not be read without running the file.
	Skipped []string
}

// Read finds the exported configuration and its theme. It reports false when the file exports
// no object that can be read.
func Read(source string) (Theme, bool) {
	tokens := jsliteral.Lex(source)
	config, ok := exported(tokens)
	if !ok {
		return Theme{}, false
	}
	w := &writer{}
	if _, ok := config.Get("presets"); ok {
		w.skipped = append(w.skipped, "presets")
	}
	if theme, ok := config.Get("theme"); ok {
		w.theme(theme, "theme")
		if extend, ok := theme.Get("extend"); ok {
			w.theme(extend, "theme.extend")
		}
	}
	css := ""
	if w.css.Len() > 0 {
		css = ":root{" + w.css.String() + "}\n"
	}
	return Theme{CSS: css, Skipped: w.skipped}, true
}

// exported returns the object after "export default" or "module.exports =".
func exported(tokens []jsliteral.Token) (jsliteral.Value, bool) {
	for i := range tokens {
		switch {
		case matches(tokens, i, "export", "default"):
			return expression(tokens, i+2)
		case matches(tokens, i, "module", ".", "exports", "="):
			return expression(tokens, i+4)
		}
	}
	return jsliteral.Value{}, false
}

func matches(tokens []jsliteral.Token, at int, words ...string) bool {
	if at+len(words) > len(tokens) {
		return false
	}
	for i, word := range words {
		if !tokens[at+i].Is(word) {
			return false
		}
	}
	return true
}

// expression follows wrappers such as defineConfig({...}) and one variable to the object.
func expression(tokens []jsliteral.Token, at int) (jsliteral.Value, bool) {
	followed := false
	for at < len(tokens) {
		t := tokens[at]
		switch {
		case t.Is("{"):
			v, _ := jsliteral.Parse(tokens, at)
			return v, true
		case t.Is("(") || matches(tokens, at+1, "("):
			at++
		case t.Kind == jsliteral.Ident && !followed:
			at, followed = declaration(tokens, t.Text), true
		default:
			return jsliteral.Value{}, false
		}
	}
	return jsliteral.Value{}, false
}

// declaration returns where the value of a constant starts, past its type, or the end.
func declaration(tokens []jsliteral.Token, name string) int {
	for i := range tokens {
		if !tokens[i].Is("const") && !tokens[i].Is("let") && !tokens[i].Is("var") || !matches(tokens, i+1, name) {
			continue
		}
		for j := i + 2; j < len(tokens); j++ {
			if tokens[j].Is("=") {
				return j + 1
			}
		}
		break
	}
	return len(tokens)
}

// section is one key of the theme and the variables it makes.
type section struct {
	key, prefix string
	// nests says that an object inside adds to the name, as color shades do.
	nests bool
	// write returns the CSS of a value, empty when it is not one.
	write func(jsliteral.Value) string
}

var sections = []section{
	{"colors", "color", true, scalar},
	{"spacing", "spacing", true, scalar},
	{"borderRadius", "radius", true, scalar},
	{"fontFamily", "font", true, family},
	{"fontSize", "text", true, first},
	{"boxShadow", "shadow", true, joined},
	{"screens", "breakpoint", false, screen},
}

type writer struct {
	css     strings.Builder
	skipped []string
}

// maxSkipped is more than anybody reads, and keeps the search for a repeated name short.
const maxSkipped = 100

func (w *writer) skip(name string) {
	if len(w.skipped) < maxSkipped && !slices.Contains(w.skipped, name) {
		w.skipped = append(w.skipped, name)
	}
}

func (w *writer) theme(theme jsliteral.Value, at string) {
	if theme.Type != jsliteral.Object {
		w.skip(at)
		return
	}
	for _, entry := range theme.Entries {
		w.section(entry, at+"."+entry.Key)
	}
}

// section writes one key of the theme, when it is one that makes variables.
func (w *writer) section(entry jsliteral.Entry, at string) {
	i := slices.IndexFunc(sections, func(s section) bool { return s.key == entry.Key })
	if i >= 0 && entry.Value.Type == jsliteral.Object {
		w.object(sections[i], entry.Value, at, sections[i].prefix)
		return
	}
	// A spread or a computed key may hold anything.
	if i >= 0 || strings.HasPrefix(entry.Key, "...") || entry.Key == "[computed]" {
		w.skip(at)
	}
}

func (w *writer) object(s section, v jsliteral.Value, at, variable string) {
	for _, entry := range v.Entries {
		path := at + "." + entry.Key
		name := joinName(variable, entry.Key)
		if name != "" && s.nests && entry.Value.Type == jsliteral.Object {
			w.object(s, entry.Value, path, name)
			continue
		}
		value := clean(s.write(entry.Value))
		if name == "" || value == "" {
			w.skip(path)
			continue
		}
		w.css.WriteString("--" + name + ":" + value + ";")
		w.partial(entry.Value, path)
	}
}

var nameCleaner = strings.NewReplacer(".", "-", "/", "-", "_", "-", " ", "-")

// joinName adds a key to a variable name, empty when the key cannot be part of one. DEFAULT
// stands for the color itself.
func joinName(variable, key string) string {
	switch {
	case key != "DEFAULT":
	case variable == "color":
		return ""
	case strings.HasPrefix(variable, "color-"):
		return variable
	default:
		key = "default"
	}
	key = nameCleaner.Replace(key)
	invalid := func(r rune) bool {
		return r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}
	if key == "" || strings.IndexFunc(key, invalid) >= 0 {
		return ""
	}
	return variable + "-" + key
}

// Tailwind 3 leaves a mark where an opacity goes.
var alpha = regexp.MustCompile(`\s*/\s*<alpha-value>`)

// clean writes a value on one line, empty when it would break the style sheet.
func clean(value string) string {
	value = strings.Join(strings.Fields(alpha.ReplaceAllString(value, "")), " ")
	if strings.ContainsAny(value, ";{}<") || strings.Contains(value, "/*") {
		return ""
	}
	return value
}

// partial notes a list that lost items that could not be read.
func (w *writer) partial(v jsliteral.Value, path string) {
	if slices.ContainsFunc(v.Items, func(item jsliteral.Value) bool { return item.Type == jsliteral.Unread }) {
		w.skip(path + " (part of the list)")
	}
}

func scalar(v jsliteral.Value) string {
	if v.Type != jsliteral.Text && v.Type != jsliteral.Num {
		return ""
	}
	return v.Text
}

// texts returns the items of a list that are texts.
func texts(v jsliteral.Value) []string {
	var found []string
	for _, item := range v.Items {
		if item.Type == jsliteral.Text {
			found = append(found, item.Text)
		}
	}
	return found
}

func family(v jsliteral.Value) string {
	if v.Type != jsliteral.List {
		return scalar(v)
	}
	names := texts(v)
	for i, name := range names {
		if strings.Contains(name, " ") && !strings.ContainsAny(name, `"'(`) {
			names[i] = "'" + name + "'"
		}
	}
	return strings.Join(names, ", ")
}

// first takes the size of [size, lineHeight].
func first(v jsliteral.Value) string {
	if v.Type == jsliteral.List && len(v.Items) > 0 {
		v = v.Items[0]
	}
	return scalar(v)
}

func joined(v jsliteral.Value) string {
	if v.Type != jsliteral.List {
		return scalar(v)
	}
	return strings.Join(texts(v), ", ")
}

// screen takes the width a breakpoint starts at.
func screen(v jsliteral.Value) string {
	if v.Type == jsliteral.Object {
		v, _ = v.Get("min")
	}
	return scalar(v)
}

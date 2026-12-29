package tokens

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

// IsDTCG tells whether a JSON file is a W3C design tokens file rather than any other JSON.
func IsDTCG(data []byte) bool {
	decoded, err := jsonfile.Decode(data)
	root, ok := decoded.(*jsonfile.Object)
	return err == nil && ok && isDTCG(root)
}

// Flat is imported changes by dotted path, per theme; the theme "" holds the base values.
type Flat map[string]map[string]any

// Flatten lists the changes of an import by theme and dotted path.
func Flatten(changes map[string]any) Flat {
	flat := Flat{"": {}}
	for key, value := range changes {
		themes, ok := value.(map[string]any)
		if key != themesKey || !ok {
			leaves(flat[""], key, value)
			continue
		}
		for name, tree := range themes {
			flat[name] = map[string]any{}
			if below, ok := tree.(map[string]any); ok {
				for group, v := range below {
					leaves(flat[name], group, v)
				}
			}
		}
	}
	return flat
}

// leaves stops at a text style, which is set as a whole.
func leaves(into map[string]any, path string, value any) {
	tree, ok := value.(map[string]any)
	if !ok || strings.HasPrefix(path, textKey+".") {
		into[path] = value
		return
	}
	for key, v := range tree {
		leaves(into, path+"."+key, v)
	}
}

// Changes puts the values back in the shape that Update takes.
func (f Flat) Changes() map[string]any {
	changes := map[string]any{}
	for theme, values := range f {
		// In order: of a name that is a value and a group, it is always the group that stays.
		for _, path := range slices.Sorted(maps.Keys(values)) {
			value := values[path]
			parts := strings.Split(path, ".")
			if theme != "" {
				parts = append([]string{themesKey, theme}, parts...)
			}
			nest(changes, parts, value)
		}
	}
	return changes
}

// namespaces are the groups that the utilities of Tailwind are named after. A variable of any
// other group only feeds them.
var namespaces = []string{
	"color", "spacing", "radius", "font", "text", "text-size", "shadow", "breakpoint", "leading",
	"tracking", "container", "ease", "animate", "blur", "inset", "drop", "aspect", "perspective",
}

func feeds(path string) bool {
	group, _, _ := strings.Cut(path, ".")
	return !slices.Contains(namespaces, group)
}

// maxInlined stops a chain of variables that would grow without end.
const maxInlined = 4 << 10

// inliner writes into each value of one theme the values it takes from feeding variables.
type inliner struct {
	base, theme map[string]any
	done        map[string]string
}

func (in *inliner) value(path string) (string, bool) {
	v, ok := in.theme[path]
	if !ok {
		v, ok = in.base[path]
	}
	text, isText := v.(string)
	return text, ok && isText
}

// tokens are the values of the Tailwind tokens as the theme sees them.
func (in *inliner) tokens() map[string]string {
	all := maps.Clone(in.base)
	maps.Copy(all, in.theme)
	found := map[string]string{}
	for path := range all {
		if value, ok := in.value(path); ok && !feeds(path) {
			found[path] = value
		}
	}
	return found
}

// expand writes out the variables of a value. Past the limit the references stay, or a few names
// used many times would fill the memory.
func (in *inliner) expand(value string) string {
	size := len(value)
	return reference.ReplaceAllStringFunc(value, func(match string) string {
		out := in.replacement(match)
		if size+len(out)-len(match) > maxInlined {
			return match
		}
		size += len(out) - len(match)
		return out
	})
}

// replacement is what a reference to a feeding variable stands for, else the reference itself.
func (in *inliner) replacement(match string) string {
	path := match[1 : len(match)-1]
	if !feeds(path) {
		return match
	}
	if known, ok := in.done[path]; ok {
		return known
	}
	target, ok := in.value(path)
	if !ok {
		return match
	}
	// Until it is known, a variable that leads back to itself stays a reference.
	in.done[path] = match
	out := in.expand(target)
	if len(out) > maxInlined {
		out = match
	}
	in.done[path] = out
	return out
}

// Inline gives every Tailwind token the value it stands for in each theme, and drops the
// variables that only fed them: color.primary is then a color in both themes, not a reference to
// a variable that holds bare channels.
func (f Flat) Inline() {
	original := Flat{}
	for theme, values := range f {
		original[theme] = maps.Clone(values)
	}
	// The base goes first: a theme only keeps what differs from it.
	for _, theme := range slices.Sorted(maps.Keys(f)) {
		f.expandTheme(theme, original)
	}
	f.drop(used(original))
}

func (f Flat) expandTheme(theme string, original Flat) {
	in := &inliner{base: original[""], theme: original[theme], done: map[string]string{}}
	for path, value := range in.tokens() {
		f.put(theme, path, in.expand(value))
	}
}

func (f Flat) put(theme, path, value string) {
	if theme != "" && value == f[""][path] {
		delete(f[theme], path)
		return
	}
	f[theme][path] = value
}

// refs lists the paths a value refers to.
func refs(value any) []string {
	text, _ := value.(string)
	var paths []string
	for _, m := range reference.FindAllStringSubmatch(text, -1) {
		paths = append(paths, m[1])
	}
	return paths
}

// referred lists what the values of the paths that are asked about refer to.
func (f Flat) referred(by func(path string) bool) map[string]bool {
	found := map[string]bool{}
	for _, values := range f {
		for path, value := range values {
			if !by(path) {
				continue
			}
			for _, target := range refs(value) {
				found[target] = true
			}
		}
	}
	return found
}

func isToken(path string) bool { return !feeds(path) }

// used lists the variables that fed a Tailwind token, however far.
func used(original Flat) map[string]bool {
	found := map[string]bool{}
	pending := slices.Collect(maps.Keys(original.referred(isToken)))
	for len(pending) > 0 {
		path := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if !feeds(path) || found[path] {
			continue
		}
		found[path] = true
		for _, values := range original {
			pending = append(pending, refs(values[path])...)
		}
	}
	return found
}

// drop removes the variables, except those a token still refers to.
func (f Flat) drop(variables map[string]bool) {
	kept := f.referred(isToken)
	for theme, values := range f {
		maps.DeleteFunc(values, func(path string, _ any) bool { return variables[path] && !kept[path] })
		if theme != "" && len(values) == 0 {
			delete(f, theme)
		}
	}
}

// channels is a colour written without its function, as shadcn/ui does: "222 47% 11%".
var channels = regexp.MustCompile(`^-?[\d.]+(deg)?\s+[\d.]+%\s+[\d.]+%(\s*/\s*[\d.]+%?)?$`)

// NameColors makes a color of every variable that holds one, so that it is found and compared as
// such: bare HSL channels are written inside hsl(). A variable that others refer to is left as
// written, since they wrap it themselves. It returns the new paths.
func (f Flat) NameColors() []string {
	referred := f.referred(func(string) bool { return true })
	added := map[string]bool{}
	for _, values := range f {
		for _, path := range slices.Sorted(maps.Keys(values)) {
			if !referred[path] {
				added[nameColor(values, path)] = true
			}
		}
	}
	delete(added, "")
	return slices.Sorted(maps.Keys(added))
}

// nameColor moves one color and returns the path it moved to, empty when it stayed.
func nameColor(values map[string]any, path string) string {
	text, _ := values[path].(string)
	if channels.MatchString(text) {
		text = "hsl(" + text + ")"
	}
	// A value that only refers to another token is that token's kind.
	if _, ok := parseColor(text); !ok || !feeds(path) && !strings.HasPrefix(path, "color.") {
		return ""
	}
	target := colorPath(path)
	if _, taken := values[target]; taken && target != path {
		return ""
	}
	delete(values, path)
	values[target] = text
	if target == path {
		return ""
	}
	return target
}

// colorPath names a variable as a color: other.background and card.foreground become
// color.background and color.card-foreground.
func colorPath(path string) string {
	group, name, _ := strings.Cut(path, ".")
	switch group {
	case "color":
		return path
	case "other":
		return "color." + name
	}
	return "color." + group + "-" + name
}

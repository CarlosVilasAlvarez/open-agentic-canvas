package tokens

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/jsonfile"
)

func IsDTCG(data []byte) bool {
	decoded, err := jsonfile.Decode(data)
	root, ok := decoded.(*jsonfile.Object)
	return err == nil && ok && isDTCG(root)
}

// Flat is imported changes by dotted path, per theme; the theme "" holds the base values.
type Flat map[string]map[string]any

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

// A text style is set as a whole.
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

// The groups that Tailwind utilities are named after; any other variable only feeds them.
var namespaces = []string{
	"color", "spacing", "radius", "font", "text", "text-size", "shadow", "breakpoint", "leading",
	"tracking", "container", "ease", "animate", "blur", "inset", "drop", "aspect", "perspective",
}

func feeds(path string) bool {
	group, _, _ := strings.Cut(path, ".")
	return !slices.Contains(namespaces, group)
}

// Stops a chain of variables that would grow without end.
const maxInlined = 4 << 10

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

// Past the limit the references stay, or a few names used many times would fill the memory.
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

// Inline replaces references to non-Tailwind variables, such as bare HSL channels, by their values.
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

func refs(value any) []string {
	text, _ := value.(string)
	var paths []string
	for _, m := range reference.FindAllStringSubmatch(text, -1) {
		paths = append(paths, m[1])
	}
	return paths
}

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

func (f Flat) drop(variables map[string]bool) {
	kept := f.referred(isToken)
	for theme, values := range f {
		maps.DeleteFunc(values, func(path string, _ any) bool { return variables[path] && !kept[path] })
		if theme != "" && len(values) == 0 {
			delete(f, theme)
		}
	}
}

// A colour without its function, as shadcn/ui writes it: "222 47% 11%".
var channels = regexp.MustCompile(`^-?[\d.]+(deg)?\s+[\d.]+%\s+[\d.]+%(\s*/\s*[\d.]+%?)?$`)

// A variable that others refer to is left as written, since they wrap it in hsl() themselves.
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

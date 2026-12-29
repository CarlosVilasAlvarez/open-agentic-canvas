package tokens

import (
	"cmp"
	"regexp"
	"strings"
)

// declared is a custom property found in a style sheet. theme is empty for the base values.
type declared struct{ theme, name, value string }

var (
	darkMedia  = regexp.MustCompile(`^@media\b.*prefers-color-scheme\s*:\s*dark`)
	dataTheme  = regexp.MustCompile(`^(?::root|html|body)?\[data-theme\s*=\s*["']?([a-zA-Z0-9-]+)["']?\]$`)
	classTheme = regexp.MustCompile(`^(?::root|html|body)?\.(?:theme-([a-zA-Z0-9-]+)|(dark))$`)
	variable   = regexp.MustCompile(`var\(\s*--([A-Za-z0-9_-]+)\s*(?:,(?:[^()]|\([^()]*\))*)?\)`)
)

// selectorTheme says whether a selector declares tokens, and of which theme: empty for the one
// it is found in.
func selectorTheme(selector string) (string, bool) {
	selector = strings.TrimSpace(selector)
	switch selector {
	case ":root", "html", "body", ":host":
		return "", true
	}
	if m := dataTheme.FindStringSubmatch(selector); m != nil {
		return strings.ToLower(m[1]), true
	}
	if m := classTheme.FindStringSubmatch(selector); m != nil {
		return strings.ToLower(m[1] + m[2]), true
	}
	return "", false
}

func ruleTheme(prelude string) (string, bool) {
	if strings.HasPrefix(prelude, "@theme") {
		return "", true
	}
	for selector := range strings.SplitSeq(prelude, ",") {
		if theme, ok := selectorTheme(selector); ok {
			return theme, true
		}
	}
	return "", false
}

// collector gathers the custom properties of a style sheet.
type collector struct{ found []declared }

func (c *collector) walk(r *cssRule, inherited string) {
	for _, child := range r.rules {
		switch {
		case darkMedia.MatchString(child.prelude):
			c.walk(child, "dark")
		case strings.HasPrefix(child.prelude, "@layer"):
			c.walk(child, inherited)
		default:
			if theme, ok := ruleTheme(child.prelude); ok {
				c.take(child, cmp.Or(theme, inherited))
			}
		}
	}
}

func (c *collector) take(r *cssRule, theme string) {
	for _, d := range r.declarations {
		if name, custom := strings.CutPrefix(d[0], "--"); custom {
			c.found = append(c.found, declared{theme, name, d[1]})
		}
	}
}

var segmentCleaner = strings.NewReplacer("_", "-", " ", "-")

// cleanSegment adapts a foreign name to a token name.
func cleanSegment(s string) string {
	s = segmentCleaner.Replace(strings.TrimSpace(s))
	if s != "" {
		s = strings.ToLower(s[:1]) + s[1:]
	}
	return s
}

// importGroup keeps imported values out of the reserved groups.
func importGroup(group string) string {
	switch group {
	case textKey:
		return "text-size"
	case themesKey:
		return "other"
	}
	return group
}

// tokenPath maps --color-ink-2 to color.ink-2, empty when the name cannot be a token.
func tokenPath(property string) string {
	group, name, dashed := strings.Cut(property, "-")
	if !dashed {
		group, name = "other", property
	}
	group, name = cleanSegment(group), cleanSegment(name)
	if !segment.MatchString(group) || !segment.MatchString(name) {
		return ""
	}
	return importGroup(group) + "." + name
}

// usable drops what cannot be a token value: resets and references to itself.
func usable(d declared) bool {
	if d.value == "" || d.value == "initial" || strings.ContainsAny(d.value, "{};<") || !closes(d.value) {
		return false
	}
	m := variable.FindStringSubmatch(d.value)
	return m == nil || m[0] != d.value || m[1] != d.name
}

// ImportCSS reads the custom properties of the root and theme selectors as changes for Update.
func ImportCSS(css string) map[string]any {
	all := &collector{}
	all.walk(scanCSS(css), "")
	known := map[[2]string]bool{}
	var kept []declared
	for _, d := range all.found {
		if usable(d) && tokenPath(d.name) != "" {
			kept = append(kept, d)
			known[[2]string{d.theme, d.name}] = true
		}
	}
	changes := map[string]any{}
	for _, d := range kept {
		value := variable.ReplaceAllStringFunc(d.value, func(match string) string {
			target := variable.FindStringSubmatch(match)[1]
			if target == d.name || !known[[2]string{"", target}] && !known[[2]string{d.theme, target}] {
				return match
			}
			return "{" + tokenPath(target) + "}"
		})
		path := tokenPath(d.name)
		if d.theme != "" {
			path = themesKey + "." + d.theme + "." + path
		}
		nest(changes, strings.Split(path, "."), value)
	}
	return changes
}

// nest sets a value deep in nested maps, replacing a value that stands where a group goes.
func nest(tree map[string]any, path []string, value any) {
	for _, part := range path[:len(path)-1] {
		child, ok := tree[part].(map[string]any)
		if !ok {
			child = map[string]any{}
			tree[part] = child
		}
		tree = child
	}
	tree[path[len(path)-1]] = value
}

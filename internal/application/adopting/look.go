package adopting

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/tailwind"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/tokens"
)

type look struct {
	changes map[string]any
	// Base token paths only.
	paths       map[string]bool
	read, notes []string
}

func (l *look) note(text string) { l.notes = append(l.notes, text) }

const listedNames = 8

func abridged(names []string, limit int) string {
	if len(names) <= limit {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:limit], ", "), len(names)-limit)
}

func translate(s sources) look {
	l := look{notes: s.notes, paths: map[string]bool{}}
	flat := tokens.Flat{"": {}}
	for _, f := range s.designs {
		l.design(flat, f)
	}
	css, isTailwind := l.styles(s)
	styled := tokens.Flatten(tokens.ImportCSS(css))
	l.limit(styled)
	if isTailwind {
		styled.Inline()
	}
	merge(flat, styled)
	l.finish(flat, css)
	return l
}

// Each theme is resolved whole, so the time grows with the number of themes times values.
const maxThemes = 50

func (l *look) limit(flat tokens.Flat) {
	names := slices.Sorted(maps.Keys(flat))[1:] // The first is the base, "".
	if len(names) <= maxThemes {
		return
	}
	for _, name := range names[maxThemes:] {
		delete(flat, name)
	}
	l.note(fmt.Sprintf("only %d of the %d themes were adopted", maxThemes, len(names)))
}

func (l *look) styles(s sources) (string, bool) {
	var css strings.Builder
	isTailwind := false
	for _, f := range s.sheets {
		css.WriteString(f.text + "\n")
		l.read = append(l.read, f.path)
		isTailwind = isTailwind || tailwindMarker.MatchString(f.text)
	}
	for _, f := range s.configs {
		theme := l.config(f)
		css.WriteString(theme)
		isTailwind = isTailwind || theme != ""
	}
	return css.String(), isTailwind
}

func (l *look) finish(flat tokens.Flat, css string) {
	if added := flat.NameColors(); len(added) > 0 {
		l.note("variables that hold a color are named color.*, so use var(--color-<name>): " + abridged(added, listedNames))
	}
	l.outside(flat, css)
	for path := range flat[""] {
		l.paths[path] = true
	}
	l.changes = flat.Changes()
}

func merge(into, from tokens.Flat) {
	for theme, values := range from {
		if into[theme] == nil {
			into[theme] = map[string]any{}
		}
		maps.Copy(into[theme], values)
	}
}

func (l *look) design(flat tokens.Flat, f file) {
	changes, err := tokens.ImportDTCG([]byte(f.text))
	if err != nil {
		l.note(f.path + " was not read: " + err.Error())
		return
	}
	merge(flat, tokens.Flatten(changes))
	l.read = append(l.read, f.path)
}

func (l *look) config(f file) string {
	theme, ok := tailwind.Read(f.text)
	if !ok {
		l.note(f.path + " was not read: it exports no object written out literally")
		return ""
	}
	l.read = append(l.read, f.path)
	if len(theme.Skipped) > 0 {
		l.note(fmt.Sprintf("%s: not read, since it would have to run: %s", f.path, abridged(theme.Skipped, listedNames)))
	}
	return theme.CSS
}

var (
	variableUse = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*[),]`)
	bareUse     = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*\)`)
	ownFont     = regexp.MustCompile(`--font-([A-Za-z0-9_-]+)\s*:\s*var\(\s*--font-([A-Za-z0-9_-]+)\s*\)`)
)

func fallback(path string) string {
	switch {
	case strings.Contains(path, "mono"):
		return "monospace"
	case strings.HasSuffix(path, ".serif"):
		return "serif"
	}
	return "sans-serif"
}

// unset collects the variables that values use and the style sheets never define.
type unset struct{ Fonts, Others map[string]bool }

// A font keeps its variable, with a generic family as fallback.
func (u unset) take(values map[string]any, path string) {
	text, ok := values[path].(string)
	if !ok {
		return
	}
	into := u.Others
	if strings.HasPrefix(path, "font.") {
		into = u.Fonts
		values[path] = bareUse.ReplaceAllString(text, "var($1, "+fallback(path)+")")
	}
	for _, m := range variableUse.FindAllStringSubmatch(text, -1) {
		into[path+" ("+m[1]+")"] = true
	}
}

// --font-x: var(--font-x) gives no token, so it is reported here.
func (u unset) ownFonts(flat tokens.Flat, css string) {
	for _, m := range ownFont.FindAllStringSubmatch(css, -1) {
		if _, adopted := flat[""]["font."+m[1]]; m[1] == m[2] && !adopted {
			u.Fonts["font."+m[1]+" (--font-"+m[1]+")"] = true
		}
	}
}

func (l *look) outside(flat tokens.Flat, css string) {
	u := unset{Fonts: map[string]bool{}, Others: map[string]bool{}}
	for _, values := range flat {
		for path := range values {
			u.take(values, path)
		}
	}
	u.ownFonts(flat, css)
	if len(u.Fonts) > 0 {
		l.note("name these fonts, which the framework sets outside the CSS: " + abridged(slices.Sorted(maps.Keys(u.Fonts)), listedNames) +
			`. Find the family in the code, then tokens {"set":{"font.sans":"'Name', sans-serif"}} and load it in styles.css`)
	}
	if len(u.Others) > 0 {
		l.note("these use variables that the CSS does not define, set them: " + abridged(slices.Sorted(maps.Keys(u.Others)), listedNames))
	}
}

func (l look) counts() map[string]int {
	counts := map[string]int{}
	for path := range l.paths {
		group, _, _ := strings.Cut(path, ".")
		counts[group]++
	}
	return counts
}

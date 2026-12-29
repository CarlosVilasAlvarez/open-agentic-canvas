package adopting

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tailwind"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

// look is the sources written as changes of tokens.json.
type look struct {
	changes map[string]any
	// paths are the base tokens that the changes write.
	paths       map[string]bool
	read, notes []string
}

func (l *look) note(text string) { l.notes = append(l.notes, text) }

// listedNames is how many names a note lists.
const listedNames = 8

func some(names []string) string {
	if len(names) <= listedNames {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:listedNames], ", "), len(names)-listedNames)
}

// translate takes every source through the same way in: CSS custom properties.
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

// maxThemes is far beyond what a project has. Every theme is worked out whole, so the time grows
// with their number times the number of values.
const maxThemes = 50

// limit leaves out the themes past the first ones by name.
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

// styles joins the style sheets and what the configurations say, and tells whether they are
// Tailwind's.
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

// finish makes the values usable on a board and says which are not.
func (l *look) finish(flat tokens.Flat, css string) {
	if added := flat.NameColors(); len(added) > 0 {
		l.note("variables that hold a color are named color.*, so use var(--color-<name>): " + some(added))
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

// config returns the theme of a configuration as CSS.
func (l *look) config(f file) string {
	theme, ok := tailwind.Read(f.text)
	if !ok {
		l.note(f.path + " was not read: it exports no object written out literally")
		return ""
	}
	l.read = append(l.read, f.path)
	if len(theme.Skipped) > 0 {
		l.note(fmt.Sprintf("%s: not read, since it would have to run: %s", f.path, some(theme.Skipped)))
	}
	return theme.CSS
}

var (
	variableUse = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*[),]`)
	bareUse     = regexp.MustCompile(`var\(\s*(--[A-Za-z0-9_-]+)\s*\)`)
	ownFont     = regexp.MustCompile(`--font-([A-Za-z0-9_-]+)\s*:\s*var\(\s*--font-([A-Za-z0-9_-]+)\s*\)`)
)

// fallback is the generic family that stands for a font until it is named.
func fallback(path string) string {
	switch {
	case strings.Contains(path, "mono"):
		return "monospace"
	case strings.HasSuffix(path, ".serif"):
		return "serif"
	}
	return "sans-serif"
}

// unset collects the variables that values use and the style sheets never define, which
// something else sets when the project runs.
type unset struct{ Fonts, Others map[string]bool }

// take notes the variables of one value. A font keeps its variable and gets a family to show
// meanwhile.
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

// ownFonts adds the fonts that are declared as themselves, which gives no token.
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
		l.note("name these fonts, which the framework sets outside the CSS: " + some(slices.Sorted(maps.Keys(u.Fonts))) +
			`. Find the family in the code, then tokens {"set":{"font.sans":"'Name', sans-serif"}} and load it in styles.css`)
	}
	if len(u.Others) > 0 {
		l.note("these use variables that the CSS does not define, set them: " + some(slices.Sorted(maps.Keys(u.Others))))
	}
}

// counts is how many base tokens of each group were read.
func (l look) counts() map[string]int {
	counts := map[string]int{}
	for path := range l.paths {
		group, _, _ := strings.Cut(path, ".")
		counts[group]++
	}
	return counts
}

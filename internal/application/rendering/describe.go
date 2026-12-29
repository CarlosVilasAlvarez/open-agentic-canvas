package rendering

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	linesKept = 200
	nameShown = 40
)

// word is how a property is written in the compact tree.
type word struct {
	property, label string
	// prefix is left out of token names, as the label already says it.
	prefix string
}

var words = []word{
	{"position", "", ""}, {"inset", "", ""}, {"flex-direction", "", ""}, {"flex-wrap", "", ""},
	{"justify-content", "justify", ""}, {"align-items", "align", ""}, {"grid-template-columns", "columns", ""},
	{"gap", "gap", ""}, {"flex-grow", "grow", ""}, {"min-width", "min-w", ""}, {"max-width", "max-w", ""},
	{"min-height", "min-h", ""}, {"max-height", "max-h", ""}, {"background-color", "bg", "color-"},
	{"background-image", "bg-image", ""}, {"border", "border", "color-"}, {"border-top", "border-top", "color-"},
	{"border-right", "border-right", "color-"}, {"border-bottom", "border-bottom", "color-"},
	{"border-left", "border-left", "color-"}, {"border-radius", "radius", "radius-"}, {"box-shadow", "shadow", "shadow-"},
	{"padding", "pad", ""}, {"margin", "margin", ""}, {"color", "color", "color-"}, {"font-family", "font", "font-"},
	{"font-size", "size", ""}, {"font-weight", "weight", ""}, {"line-height", "line", ""},
	{"letter-spacing", "spacing", ""}, {"text-align", "align-text", ""}, {"opacity", "opacity", ""},
	{"overflow", "overflow", ""}, {"transform", "transform", ""}, {"z-index", "z", ""},
}

// fontProperties are said by the text style when there is one.
var fontProperties = []string{"font-family", "font-size", "font-weight", "line-height", "letter-spacing"}

var rgb = regexp.MustCompile(`rgba?\((\d+), (\d+), (\d+)(?:, ([\d.]+))?\)`)

// hexColors writes colors short.
func hexColors(value string) string {
	return rgb.ReplaceAllStringFunc(value, func(match string) string {
		parts := rgb.FindStringSubmatch(match)
		var b strings.Builder
		b.WriteByte('#')
		for _, part := range parts[1:4] {
			n, _ := strconv.Atoi(part)
			fmt.Fprintf(&b, "%02x", n)
		}
		if alpha, err := strconv.ParseFloat(parts[4], 64); err == nil {
			fmt.Fprintf(&b, "/%g", alpha)
		}
		return b.String()
	})
}

func (w word) write(style Style) string {
	value := strings.TrimPrefix(cmp.Or(style.Token, style.Value), w.prefix)
	if style.Token != "" && strings.HasPrefix(w.property, "border") && w.property != "border-radius" {
		at := max(strings.Index(style.Value, "rgb"), 0)
		value = style.Value[:at] + value
	}
	return strings.TrimSpace(w.label + " " + hexColors(value))
}

func (n Node) looks() []string {
	var looks []string
	if display := n.Styles["display"].Value; display != "" {
		looks = append(looks, display)
	}
	for _, w := range words {
		style, ok := n.Styles[w.property]
		if !ok || n.TextStyle != "" && slices.Contains(fontProperties, w.property) {
			continue
		}
		looks = append(looks, w.write(style))
	}
	if n.TextStyle != "" {
		looks = append(looks, "text "+n.TextStyle)
	}
	return looks
}

func shorten(text string) string {
	runes := []rune(text)
	if len(runes) <= nameShown {
		return text
	}
	return string(runes[:nameShown-1]) + "…"
}

func (n Node) line() string {
	_, name, ok := strings.Cut(n.ID, "/")
	if !ok {
		name = n.ID
	}
	parts := []string{strings.Repeat("  ", n.Depth) + name}
	kind := cmp.Or(n.Role, n.Tag)
	if n.Component != "" {
		kind += " c-" + n.Component
	}
	if said := cmp.Or(n.Name, n.Text); said != "" {
		kind += " " + strconv.Quote(shorten(said))
	}
	parts = append(parts, kind)
	if n.Hidden {
		return strings.Join(append(parts, "hidden"), "  ")
	}
	r := func(v float64) int { return int(math.Round(v)) }
	parts = append(parts, fmt.Sprintf("%d,%d %dx%d", r(n.Box.X), r(n.Box.Y), r(n.Box.Width), r(n.Box.Height)))
	if looks := n.looks(); len(looks) > 0 {
		parts = append(parts, strings.Join(looks, " · "))
	}
	return strings.Join(parts, "  ")
}

// Text is the tree, one line per element.
func (o InspectOutput) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %dx%d\n", o.Frame, o.Width, o.Height)
	for i, n := range o.Elements {
		if i == linesKept {
			fmt.Fprintf(&b, "… %d more: pass depth or target an element\n", len(o.Elements)-linesKept)
			break
		}
		b.WriteString(n.line() + "\n")
	}
	if len(o.Media) > 0 {
		b.WriteString("media: " + strings.Join(o.Media, "; ") + "\n")
	}
	for _, a := range o.Animations {
		times := "forever"
		if a.Iterations >= 0 {
			times = fmt.Sprintf("x%g", a.Iterations)
		}
		fmt.Fprintf(&b, "animation %s %s: %g ms %s %s (%s)\n",
			a.ID, a.Name, a.Duration, a.Easing, times, strings.Join(a.Properties, ", "))
	}
	return b.String()
}

package tokens

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// category is what a CSS property takes and what a group holds.
type category int

const (
	unknown category = iota
	color
	spacing
	radius
	fontSize
	shadow
	family
	duration
)

var propertyRules = []struct {
	pattern *regexp.Regexp
	is      category
}{
	{regexp.MustCompile(`color|^(background|fill|stroke|outline|border|border-(top|right|bottom|left))$`), color},
	{regexp.MustCompile(`radius`), radius},
	{regexp.MustCompile(`^font-size$`), fontSize},
	{regexp.MustCompile(`shadow`), shadow},
	{regexp.MustCompile(`^font(-family)?$`), family},
	{regexp.MustCompile(`^(transition|animation)(-duration|-delay)?$`), duration},
	{regexp.MustCompile(`^((padding|margin|inset|scroll-padding|scroll-margin)(-.+)?|((row|column)-)?gap|top|right|bottom|left|((min|max)-)?(width|height|inline-size|block-size))$`), spacing},
}

// groups lists what the familiar group names fit. A name containing "size" also fits font-size.
var groups = map[string][]category{
	"color": {color}, "colors": {color},
	"space": {spacing}, "spacing": {spacing},
	"size": {spacing, fontSize}, "sizes": {spacing, fontSize},
	"radius": {radius}, "radii": {radius},
	"shadow": {shadow}, "shadows": {shadow},
	"font": {family}, "fonts": {family},
	"duration": {duration}, "durations": {duration},
}

func propertyCategory(property string) category {
	for _, r := range propertyRules {
		if r.pattern.MatchString(property) {
			return r.is
		}
	}
	return unknown
}

// fits says whether a token of this group may stand for a value of the property.
func fits(group, value string, wanted category) bool {
	if known, ok := groups[group]; ok {
		return slices.Contains(known, wanted)
	}
	if strings.Contains(strings.ToLower(group), "size") {
		return wanted == fontSize
	}
	switch wanted {
	case color:
		_, ok := parseColor(value)
		return ok
	case spacing, radius, fontSize:
		_, ok := pixels(value)
		return ok
	}
	return false
}

// Match returns the names of the tokens whose value equals a value of a CSS property.
func (s *Set) Match(property, value string) []string {
	wanted := propertyCategory(strings.ToLower(property))
	if wanted == unknown {
		return nil
	}
	target := canonical(wanted, value)
	var names []string
	for _, t := range s.tokens {
		group, _, _ := strings.Cut(t.Path, ".")
		if fits(group, t.Resolved, wanted) && canonical(wanted, t.Resolved) == target {
			names = append(names, t.Name)
		}
	}
	if wanted == fontSize {
		names = append(names, s.textSizes(target)...)
	}
	return names
}

func (s *Set) textSizes(target string) []string {
	var names []string
	for _, t := range s.texts {
		if canonical(fontSize, t.resolved.Size) == target {
			names = append(names, "text-"+t.resolved.Name+"-size")
		}
	}
	return names
}

// canonical writes equal values of a category the same way.
func canonical(c category, value string) string {
	value = strings.ToLower(strings.Join(strings.Fields(value), " "))
	switch c {
	case color:
		if rgba, ok := parseColor(value); ok {
			return rgba
		}
	case spacing, radius, fontSize:
		if px, ok := pixels(value); ok {
			return fmt.Sprintf("%gpx", px)
		}
	case duration:
		if ms, ok := measure(value, map[string]float64{"ms": 1, "s": 1000}); ok {
			return fmt.Sprintf("%gms", ms)
		}
	case family:
		return strings.NewReplacer(`"`, "", `'`, "", ", ", ",").Replace(value)
	}
	return strings.ReplaceAll(value, ", ", ",")
}

func pixels(value string) (float64, bool) {
	if value == "0" {
		return 0, true
	}
	return measure(value, map[string]float64{"px": 1, "rem": 16})
}

var quantity = regexp.MustCompile(`^(-?(?:\d+\.?\d*|\.\d+))([a-z]+)$`)

func measure(value string, units map[string]float64) (float64, bool) {
	m := quantity.FindStringSubmatch(strings.ToLower(value))
	if m == nil {
		return 0, false
	}
	factor, ok := units[m[2]]
	n, err := strconv.ParseFloat(m[1], 64)
	return n * factor, ok && err == nil
}

package tokens

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	hexColor = regexp.MustCompile(`^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
	rgbColor = regexp.MustCompile(`^rgba?\(([^()]*)\)$`)
	hslColor = regexp.MustCompile(`^hsla?\(([^()]*)\)$`)
	// Other colour functions are recognised but compared as text.
	otherColor = regexp.MustCompile(`^(hsla?|hwb|lab|lch|oklab|oklch|color|color-mix)\(.*\)$`)
)

var namedColors = map[string]string{
	"black": "#000", "white": "#fff", "red": "#f00", "lime": "#0f0", "blue": "#00f",
	"yellow": "#ff0", "gray": "#808080", "grey": "#808080", "transparent": "#0000",
}

// parseColor writes a colour in a normal form, "r,g,b,a" with channels out of 255 when it can.
func parseColor(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if hex, ok := namedColors[value]; ok {
		value = hex
	}
	if m := hexColor.FindStringSubmatch(value); m != nil {
		return fromHex(m[1]), true
	}
	if m := rgbColor.FindStringSubmatch(value); m != nil {
		return fromRGB(m[1])
	}
	// A browser measures hsl() as rgb(), so it is compared as such.
	if m := hslColor.FindStringSubmatch(value); m != nil {
		if rgb, ok := fromHSL(m[1]); ok {
			return rgb, true
		}
	}
	return value, otherColor.MatchString(value)
}

// fromHSL follows the conversion of CSS Color 4. It reports false for what it does not compute,
// such as variables.
func fromHSL(body string) (string, bool) {
	parts, ok := channelList(body)
	if !ok {
		return "", false
	}
	var n [4]float64
	for i, part := range parts {
		number, percent := strings.CutSuffix(strings.TrimSuffix(part, "deg"), "%")
		f, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return "", false
		}
		if percent || i == 1 || i == 2 {
			f /= 100
		}
		n[i] = f
	}
	hue, saturation, light := math.Mod(math.Mod(n[0], 360)+360, 360), n[1], n[2]
	channel := func(offset float64) float64 {
		k := math.Mod(offset+hue/30, 12)
		return math.Round(255 * (light - saturation*min(light, 1-light)*max(-1, min(k-3, 9-k, 1))))
	}
	return rgba(channel(0), channel(8), channel(4), math.Round(n[3]*255)), true
}

func fromHex(digits string) string {
	if len(digits) <= 4 {
		var long strings.Builder
		for _, d := range digits {
			long.WriteRune(d)
			long.WriteRune(d)
		}
		digits = long.String()
	}
	if len(digits) == 6 {
		digits += "ff"
	}
	n, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return digits
	}
	return rgba(float64(n>>24), float64(n>>16&255), float64(n>>8&255), float64(n&255))
}

func rgba(r, g, b, a float64) string {
	return fmt.Sprintf("%.0f,%.0f,%.0f,%.0f", r, g, b, a)
}

// channelList splits what a colour function holds into three channels and an alpha.
func channelList(body string) ([]string, bool) {
	parts := strings.FieldsFunc(body, func(r rune) bool { return r == ',' || r == '/' || r == ' ' })
	if len(parts) == 3 {
		parts = append(parts, "1")
	}
	return parts, len(parts) == 4
}

func fromRGB(body string) (string, bool) {
	parts, ok := channelList(body)
	if !ok {
		return "", false
	}
	var channels [4]float64
	for i, part := range parts {
		number, percent := strings.CutSuffix(part, "%")
		f, err := strconv.ParseFloat(number, 64)
		if err != nil {
			return "", false
		}
		full := 255.0
		if i == 3 {
			full = 1
		}
		if percent {
			f = f * full / 100
		}
		channels[i] = math.Round(f * 255 / full)
	}
	return rgba(channels[0], channels[1], channels[2], channels[3]), true
}

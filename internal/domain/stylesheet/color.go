package stylesheet

import (
	"slices"
	"strings"
)

func set(names string) map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Fields(names) {
		m[name] = true
	}
	return m
}

var colorFunctions = set("rgb rgba hsl hsla oklch oklab lab lch color")

var namedColors = set(`aliceblue antiquewhite aqua aquamarine azure beige bisque black blanchedalmond blue
	blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan
	darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen
	darkorange darkorchid darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey
	darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey dodgerblue firebrick floralwhite
	forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green greenyellow grey honeydew hotpink
	indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue lightcoral
	lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen
	lightskyblue lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta
	maroon mediumaquamarine mediumblue mediumorchid mediumpurple mediumseagreen mediumslateblue
	mediumspringgreen mediumturquoise mediumvioletred midnightblue mintcream mistyrose moccasin
	navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen
	paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red
	rosybrown royalblue saddlebrown salmon sandybrown seagreen seashell sienna silver skyblue slateblue
	slategray slategrey snow springgreen steelblue tan teal thistle tomato turquoise violet wheat white
	whitesmoke yellow yellowgreen`)

// Colors lists the raw color literals of a value: hexadecimal, color functions and named colors. A
// color function built from a var() is not raw, but the literals inside it are.
func Colors(value string) []string {
	var found []string
	all := tokens(value)
	for i := 0; i < len(all); i++ {
		t := all[i]
		name := strings.ToLower(t.text)
		switch {
		case t.kind == tokenHash && isHexColor(t.text[1:]), t.kind == tokenWord && namedColors[name]:
			found = append(found, t.text)
		case t.kind == tokenFunction && colorFunctions[name]:
			end := closingParen(value, t.end)
			if call := value[t.start:end]; !slices.Contains(tokenNames(call), "var") {
				found = append(found, call)
				for i+1 < len(all) && all[i+1].start < end {
					i++
				}
			}
		}
	}
	return found
}

// tokenNames lists the functions called in a value, in lowercase.
func tokenNames(value string) []string {
	var names []string
	for _, t := range tokens(value) {
		if t.kind == tokenFunction {
			names = append(names, strings.ToLower(t.text))
		}
	}
	return names
}

// closingParen returns the offset after the ")" that closes a "(" already read before i.
func closingParen(value string, i int) int {
	for depth := 1; i < len(value); i++ {
		switch value[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
		if depth == 0 {
			return i + 1
		}
	}
	return len(value)
}

func isHexColor(digits string) bool {
	switch len(digits) {
	case 3, 4, 6, 8:
		return strings.Trim(digits, "0123456789abcdefABCDEF") == ""
	}
	return false
}

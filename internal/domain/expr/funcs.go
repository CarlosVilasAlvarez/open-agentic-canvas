package expr

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

type function struct {
	min, max int
	apply    func(args []any) any
}

var functions = map[string]function{
	"len":      {1, 1, length},
	"round":    {1, 2, round},
	"money":    {2, 2, money},
	"upper":    {1, 1, func(a []any) any { return strings.ToUpper(Format(a[0])) }},
	"lower":    {1, 1, func(a []any) any { return strings.ToLower(Format(a[0])) }},
	"includes": {2, 2, includes},
	"min":      {2, 2, extreme(math.Min)},
	"max":      {2, 2, extreme(math.Max)},
}

func length(args []any) any {
	switch v := args[0].(type) {
	case []any:
		return float64(len(v))
	case map[string]any:
		return float64(len(v))
	case string:
		return float64(utf8.RuneCountInString(v))
	}
	return float64(0)
}

// halfUp rounds halves towards +infinity, like JavaScript's Math.round. The scaled value is
// rounded first so that 2.345 with two digits counts as a half.
func halfUp(x float64, places int) float64 {
	scale := math.Pow10(places)
	return math.Floor(significant(x*scale)+0.5) / scale
}

const maxPlaces = 15

func round(args []any) any {
	x, ok := toNumber(args[0])
	places := 0.0
	if len(args) == 2 {
		var okPlaces bool
		places, okPlaces = toNumber(args[1])
		ok = ok && okPlaces
	}
	if !ok {
		return nil
	}
	return finite(halfUp(x, int(min(max(places, -maxPlaces), maxPlaces))))
}

var currencies = map[string]string{"EUR": "€", "USD": "$", "GBP": "£"}

func money(args []any) any {
	x, ok := toNumber(args[0])
	if !ok {
		return nil
	}
	code := strings.ToUpper(Format(args[1]))
	symbol, known := currencies[code]
	if !known {
		symbol = code + " "
	}
	cents := halfUp(math.Abs(x), 2)
	sign := ""
	if x < 0 && cents != 0 {
		sign = "-"
	}
	whole, decimals, _ := strings.Cut(strconv.FormatFloat(cents, 'f', 2, 64), ".")
	return sign + symbol + thousands(whole) + "." + decimals
}

func thousands(whole string) string {
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return whole
}

func includes(args []any) any {
	switch v := args[0].(type) {
	case []any:
		return slices.ContainsFunc(v, func(item any) bool { return equal(item, args[1]) })
	case string:
		return strings.Contains(v, Format(args[1]))
	}
	return false
}

func extreme(pick func(a, b float64) float64) func([]any) any {
	return func(args []any) any {
		return arithmetic(pick)(args[0], args[1])
	}
}

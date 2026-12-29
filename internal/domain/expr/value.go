package expr

import (
	"encoding/json"
	"math"
	"reflect"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

const digits = 12

// Truthy says whether a value counts as true: nil, false, 0 and "" do not.
func Truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	}
	f, ok := asNumber(v)
	return !ok || f != 0
}

// Format writes a value the way {{}} shows it.
func Format(v any) string {
	switch v := v.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return formatNumber(v)
	case json.Number:
		return v.String()
	}
	b, err := jsonfile.Compact(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// formatNumber follows JavaScript: an exponent only for very large and very small numbers.
func formatNumber(f float64) string {
	f = significant(f)
	magnitude := math.Abs(f)
	if f == 0 {
		return "0"
	}
	if magnitude >= 1e21 || magnitude < 1e-6 {
		s := strconv.FormatFloat(f, 'e', -1, 64)
		return strings.NewReplacer("e+0", "e+", "e-0", "e-").Replace(s)
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func significant(f float64) float64 {
	rounded, err := strconv.ParseFloat(strconv.FormatFloat(f, 'g', digits, 64), 64)
	if err != nil {
		return f
	}
	return rounded
}

// finite is a numeric result: rounded, or nil when there is no number.
func finite(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	return significant(f)
}

func asNumber(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	}
	return 0, false
}

// toNumber converts an operand: nil is 0, booleans are 0 or 1 and numeric text is its number.
func toNumber(v any) (float64, bool) {
	switch v := v.(type) {
	case nil:
		return 0, true
	case bool:
		if v {
			return 1, true
		}
		return 0, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return asNumber(v)
}

// equal is strict, except that a number equals its text.
func equal(a, b any) bool {
	x, numberA := asNumber(a)
	y, numberB := asNumber(b)
	switch {
	case numberA && numberB:
		return x == y
	case numberA:
		return b == formatNumber(x)
	case numberB:
		return a == formatNumber(y)
	}
	return reflect.DeepEqual(a, b)
}

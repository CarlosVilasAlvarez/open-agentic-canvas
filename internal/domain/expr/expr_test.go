package expr_test

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/expr"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

type shared struct {
	Env            map[string]any
	Values         [][2]any
	Invalid        []string
	Holes          [][2]any
	Actions        [][2]any
	InvalidActions []string
}

func load(t *testing.T) (shared, expr.Env) {
	t.Helper()
	data, err := os.ReadFile("../../../testdata/expressions.json")
	if err != nil {
		t.Fatal(err)
	}
	var s shared
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	return s, func(n string) any { return s.Env[n] }
}

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func TestParse_evaluatesTheSharedValues(t *testing.T) {
	s, env := load(t)
	for _, c := range s.Values {
		source := c[0].(string)
		e, err := expr.Parse(source)
		if err != nil {
			t.Errorf("%q: %v", source, err)
			continue
		}
		if got := e.Eval(env); !reflect.DeepEqual(got, c[1]) {
			t.Errorf("%q = %#v, want %#v", source, got, c[1])
		}
	}
}

func TestParse_refusesTheSharedInvalidSources(t *testing.T) {
	s, _ := load(t)
	for _, source := range s.Invalid {
		if _, err := expr.Parse(source); code(err) != "expr.syntax" && code(err) != "expr.unknown_function" {
			t.Errorf("%q: got %v", source, err)
		}
	}
}

func TestHoles_splitsTheSharedTexts(t *testing.T) {
	s, _ := load(t)
	for _, c := range s.Holes {
		segments, err := expr.Holes(c[0].(string))
		if err != nil {
			t.Errorf("%q: %v", c[0], err)
			continue
		}
		got := []any{}
		for _, segment := range segments {
			if segment.Expr != nil {
				got = append(got, []any{"expr", segment.Expr.Source()})
			} else {
				got = append(got, []any{"text", segment.Text})
			}
		}
		if !reflect.DeepEqual(got, c[1]) {
			t.Errorf("%q = %v, want %v", c[0], got, c[1])
		}
	}
}

func TestParseActions_readsTheSharedStatements(t *testing.T) {
	s, _ := load(t)
	for _, c := range s.Actions {
		actions, err := expr.ParseActions(c[0].(string))
		want := c[1].([]any)
		if err != nil || len(actions) != len(want) {
			t.Errorf("%q: %d actions, %v", c[0], len(actions), err)
			continue
		}
		for i, item := range want {
			w := item.(map[string]any)
			a := actions[i]
			path, hasPath := w["path"]
			args, hasArgs := w["args"]
			if a.Do != w["do"] || (hasPath && a.Path != path) || (hasArgs && float64(len(a.Args)) != args) {
				t.Errorf("%q action %d = %+v, want %v", c[0], i, a, w)
			}
		}
	}
}

func TestParseActions_refusesTheSharedInvalidStatements(t *testing.T) {
	s, _ := load(t)
	for _, source := range append(s.InvalidActions, "", "true = 1", "push(1, 2)", "go('a',)") {
		if _, err := expr.ParseActions(source); code(err) == "" {
			t.Errorf("%q: got %v", source, err)
		}
	}
}

func TestNames_listsRootNamesOnceInOrder(t *testing.T) {
	e, err := expr.Parse("items[i].name + len(items) + user.city")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Names(); !slices.Equal(got, []string{"items", "i", "user"}) {
		t.Fatalf("got %v", got)
	}
}

func TestLiteral_returnsOnlyStringLiterals(t *testing.T) {
	actions, err := expr.ParseActions("go('receipt', kind)")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		index int
		want  string
		ok    bool
	}{{0, "receipt", true}, {1, "", false}, {2, "", false}}
	for _, c := range cases {
		if got, ok := actions[0].Literal(c.index); got != c.want || ok != c.ok {
			t.Errorf("Literal(%d) = %q, %v", c.index, got, ok)
		}
	}
}

func TestFormat_showsValues(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{nil, ""}, {3.0, "3"}, {0.1 + 0.2, "0.3"}, {true, "true"}, {1e21, "1e+21"}, {1e-7, "1e-7"},
		{[]any{1.0, "<a>"}, `[1,"<a>"]`}, {map[string]any{"a": 1.0}, `{"a":1}`}, {json.Number("9007199254740993"), "9007199254740993"},
	}
	for _, c := range cases {
		if got := expr.Format(c.in); got != c.want {
			t.Errorf("Format(%#v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTruthy_treatsEmptyValuesAsFalse(t *testing.T) {
	cases := []struct {
		in   any
		want bool
	}{{nil, false}, {false, false}, {0.0, false}, {"", false}, {"0", true}, {1.0, true}, {[]any{}, true}, {map[string]any{}, true}}
	for _, c := range cases {
		if got := expr.Truthy(c.in); got != c.want {
			t.Errorf("Truthy(%#v) = %v", c.in, got)
		}
	}
}

func TestEval_givesNilOrFalseForWhatCannotBeComputed(t *testing.T) {
	cases := []struct {
		source string
		want   any
	}{
		{"'a' * 2", nil}, {"'a' < 2", false}, {"-'a'", nil}, {"5 % 0", nil}, {"round('a')", nil},
		{"money('a', 'EUR')", nil}, {"min('a', 1)", nil}, {"includes(1, 1)", false}, {"'6' / '2'", 3.0},
		{"money(-0.001, 'EUR')", "€0.00"}, {"money(1234567, 'USD')", "$1,234,567.00"},
	}
	for _, c := range cases {
		e, err := expr.Parse(c.source)
		if err != nil {
			t.Fatal(err)
		}
		if got := e.Eval(func(string) any { return nil }); got != c.want {
			t.Errorf("%q = %#v, want %#v", c.source, got, c.want)
		}
	}
}

func TestHoles_refusesAnOpenHole(t *testing.T) {
	if _, err := expr.Holes("a {{b"); code(err) != "expr.syntax" {
		t.Fatalf("got %v", err)
	}
}

func TestParse_refusesWhatIsTooDeepOrTooLongToEvaluate(t *testing.T) {
	tests := []struct{ name, source, code string }{
		{"parentheses", strings.Repeat("(", 3_000_000) + "1" + strings.Repeat(")", 3_000_000), "expr.too_long"},
		{"nested", strings.Repeat("(", 300) + "1" + strings.Repeat(")", 300), "expr.too_deep"},
		{"negations", strings.Repeat("!", 300) + "a", "expr.too_deep"},
		{"indexes", strings.Repeat("a[", 300) + "0" + strings.Repeat("]", 300), "expr.too_deep"},
		{"chain", "1" + strings.Repeat("+1", 20_000), "expr.too_long"},
	}
	for _, tt := range tests {
		_, err := expr.Parse(tt.source)
		var f *fault.Error
		if !errors.As(err, &f) || f.Code != tt.code || f.Fix == "" || len(f.Message) > 300 {
			t.Errorf("%s: got %.200v", tt.name, err)
		}
	}
}

func TestEval_givesNothingForAnEndlessText(t *testing.T) {
	long := strings.Repeat("A", 100_000)
	e, err := expr.Parse("a" + strings.Repeat("+a", 100))
	if err != nil {
		t.Fatal(err)
	}
	if got := expr.Format(e.Eval(func(string) any { return long })); len(got) > 1<<20 {
		t.Errorf("%d bytes", len(got))
	}
}

package expr_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/expr"
)

func replaceProps(name string) (string, bool) {
	text, ok := map[string]string{"size": "'big'", "open": "(user.open)"}[name]
	return text, ok
}

func TestSubstitute_replacesOnlyRootNames(t *testing.T) {
	cases := map[string]string{
		"size == 'size'":              "'big' == 'size'",
		"item.size + len(size)":       "item.size + len('big')",
		"open && !open ? size : null": "(user.open) && !(user.open) ? 'big' : null",
	}
	for source, want := range cases {
		if got := expr.Substitute(source, replaceProps); got != want {
			t.Errorf("Substitute(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestSubstituteActions_leavesWhatTheyChange(t *testing.T) {
	got := expr.SubstituteActions("size = size; toggle(open); push(open, size); go(size)", replaceProps)
	want := "size = 'big'; toggle(open); push(open, 'big'); go('big')"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLiteral(t *testing.T) {
	for _, value := range []any{"it's\n\\", 2.5, true, nil} {
		source, ok := expr.Literal(value)
		if !ok {
			t.Fatalf("no literal for %v", value)
		}
		e, err := expr.Parse(source)
		if err != nil {
			t.Fatal(err)
		}
		if got := e.Eval(func(string) any { return nil }); got != value {
			t.Errorf("Literal(%#v) reads back as %#v", value, got)
		}
	}
	if _, ok := expr.Literal([]any{}); ok {
		t.Error("a list has no literal")
	}
}

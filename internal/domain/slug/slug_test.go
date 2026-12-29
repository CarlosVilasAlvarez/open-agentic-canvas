package slug_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/slug"
)

func TestMake(t *testing.T) {
	for _, c := range []struct {
		text          string
		words, length int
		want          string
	}{
		{"Añadir MÁS, ça va?", 0, 0, "anadir-mas-ca-va"},
		{"one two three", 2, 0, "one-two"},
		{"abcd efgh", 0, 5, "abcd"},
		{"room ٣", 0, 0, "room"},
		{"¿?", 4, 32, ""},
	} {
		if got := slug.Make(c.text, c.words, c.length); got != c.want {
			t.Errorf("Make(%q, %d, %d) = %q, want %q", c.text, c.words, c.length, got, c.want)
		}
	}
}

func TestFree_takesTheFirstNumberThatNobodyHas(t *testing.T) {
	taken := map[string]bool{"a": true, "a-2": true, "a-4": true}
	has := func(name string) bool { return taken[name] }
	numbering := slug.Numbering{}
	for _, want := range []string{"a-3", "a-5"} {
		got := numbering.Free("a", has)
		if got != want {
			t.Errorf("got %s, want %s", got, want)
		}
		taken[got] = true
	}
	if got := slug.Free("b", has); got != "b" {
		t.Errorf("got %s", got)
	}
}

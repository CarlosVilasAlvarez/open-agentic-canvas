package words_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/words"
)

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{{"", "", 0}, {"", "ab", 2}, {"cart", "cart", 0}, {"crt", "cart", 1}, {"kitten", "sitting", 3}} {
		if got := words.Distance(c.a, c.b); got != c.want {
			t.Errorf("Distance(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

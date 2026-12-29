package board_test

import (
	"slices"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
)

func TestDestinations_readsLinksAndSaysWhenOneIsOnlyKnownAtRunTime(t *testing.T) {
	for source, want := range map[string]struct {
		boards   []string
		computed bool
	}{
		`<a href="board:cart">x</a>`:                                      {[]string{"cart"}, false},
		`<a href="board:{{next}}">x</a>`:                                  {[]string{"{{next}}"}, true},
		`<button data-on-click="wait(1); go('cart', 'modal')">x</button>`: {[]string{"cart"}, false},
		`<button data-on-click="go(next)">x</button>`:                     {nil, true},
		`<a href="https://example.com">x</a>`:                             {nil, false},
	} {
		parsed, err := board.Parse("a", "boards/a.html", source)
		if err != nil {
			t.Fatal(err)
		}
		boards, computed := board.Destinations(parsed.Content[0])
		if !slices.Equal(boards, want.boards) || computed != want.computed {
			t.Error(source, boards, computed)
		}
	}
}

func TestScriptsNavigate(t *testing.T) {
	for script, want := range map[string]bool{
		"oac.go('cart')": true, "window.oac?.go(x)": true, "oac['go'](x)": true,
		"const {go} = oac; go('a')": true, "const move = window.oac.go": true,
		"oac.state.qty = 1; algo()": false, "let go = 1": false,
	} {
		parsed, err := board.Parse("a", "boards/a.html", "<main></main><script>"+script+"</script>")
		if err != nil {
			t.Fatal(err)
		}
		if parsed.ScriptsNavigate() != want {
			t.Error(script, !want)
		}
	}
}

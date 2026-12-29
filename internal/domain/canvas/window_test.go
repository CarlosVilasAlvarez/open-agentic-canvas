package canvas_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

func TestWindowHeight_isThatOfTheSizeOrUsualForItsWidth(t *testing.T) {
	cases := map[string]struct {
		size canvas.Size
		want int
	}{
		"a size with a height":   {canvas.Size{Width: 390, Height: 640}, 640},
		"a growing phone":        {canvas.Size{Width: 390, Auto: true}, 844},
		"the widest narrow one":  {canvas.Size{Width: 480, Auto: true}, 844},
		"just past a narrow one": {canvas.Size{Width: 481, Auto: true}, 900},
		"a growing desktop":      {canvas.Size{Width: 1440, Auto: true}, 900},
	}
	for name, c := range cases {
		if got := c.size.WindowHeight(); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
}

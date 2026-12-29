package trial

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

const (
	TouchWidth   = 1024
	LargeMonitor = 2560

	narrowest       = 320
	widestPhone     = 480
	mostBreakpoints = 12
)

var usual = []int{narrowest, 360, 390, 430, 600, 768, 820, TouchWidth, 1152, 1280, 1440, 1920, LargeMonitor}

type Reach struct {
	From, To int
	// drawn is where the devices that its frames show begin.
	drawn int
}

func (r Reach) IsFixed() bool { return r.From == r.To }

// What is not for a screen keeps its width.
func reachOf(frames []canvas.Frame) Reach {
	var r Reach
	for _, frame := range frames {
		size, err := canvas.ParseSize(frame.Size)
		if err != nil || size.Medium() != canvas.Screen {
			continue
		}
		begins, ends := devices(size.Width)
		r = Reach{From: narrowest, To: max(r.To, ends), drawn: min(cmp.Or(r.drawn, begins), begins)}
	}
	if size, err := canvas.ParseSize(frames[0].Size); err == nil && r.To == 0 {
		return Reach{From: size.Width, To: size.Width}
	}
	return r
}

func devices(width int) (from, to int) {
	switch {
	case width <= widestPhone:
		return narrowest, widestPhone
	case width < TouchWidth:
		return widestPhone + 1, TouchWidth - 1
	}
	return TouchWidth, LargeMonitor
}

func (r Reach) Widths(breakpoints []int) []int {
	widths := append(slices.Clone(usual), r.To)
	for _, at := range breakpoints[:min(len(breakpoints), mostBreakpoints)] {
		widths = append(widths, at-1, at, at+1)
	}
	slices.Sort(widths)
	return slices.DeleteFunc(slices.Compact(widths), func(w int) bool { return w < r.From || w > r.To })
}

func (r Reach) Where(widths []int) string {
	first, last := widths[0], widths[len(widths)-1]
	switch {
	case first <= r.From && last == r.To:
		return ""
	case first == last:
		return fmt.Sprintf("at %d px wide: ", last)
	}
	return fmt.Sprintf("between %d and %d px wide: ", first, last)
}

// Devices narrower than those of the canvas may be left out on purpose.
func (r Reach) IsShown(widths []int) bool { return slices.Max(widths) >= r.drawn }

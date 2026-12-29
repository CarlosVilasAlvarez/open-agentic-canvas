package trial

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

const (
	// TouchWidth is the width below which a design is held in the hand.
	TouchWidth = 1024
	// LargeMonitor is the width at which a page without a widest measure falls apart.
	LargeMonitor = 2560

	narrowest   = 320
	widestPhone = 480
	// mostBreakpoints bounds the widths that the styles of a board can add.
	mostBreakpoints = 12
)

// usual are the widths of common phones, tablets, laptops and monitors.
var usual = []int{narrowest, 360, 390, 430, 600, 768, 820, TouchWidth, 1152, 1280, 1440, 1920, LargeMonitor}

// Reach is the range of widths in which a board has to work.
type Reach struct {
	From, To int
	// drawn is where the devices that its frames show begin.
	drawn int
}

// IsFixed says that the design has a single width, as paper and pictures do.
func (r Reach) IsFixed() bool { return r.From == r.To }

// reachOf goes from the narrowest phone up to the largest of the devices that the frames show. What
// is not seen on a screen keeps its width.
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

// devices are the widths of the kind of device that a width belongs to.
func devices(width int) (from, to int) {
	switch {
	case width <= widestPhone:
		return narrowest, widestPhone
	case width < TouchWidth:
		return widestPhone + 1, TouchWidth - 1
	}
	return TouchWidth, LargeMonitor
}

// Widths are where to look: the usual ones, and both sides of each change of the styles.
func (r Reach) Widths(breakpoints []int) []int {
	widths := append(slices.Clone(usual), r.To)
	for _, at := range breakpoints[:min(len(breakpoints), mostBreakpoints)] {
		widths = append(widths, at-1, at, at+1)
	}
	slices.Sort(widths)
	return slices.DeleteFunc(slices.Compact(widths), func(w int) bool { return w < r.From || w > r.To })
}

// Where says at which widths something shows, and nothing when it shows at all of them.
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

// IsShown says whether the canvas shows a device as wide as any of these widths. The narrower ones
// may be left out on purpose.
func (r Reach) IsShown(widths []int) bool { return slices.Max(widths) >= r.drawn }

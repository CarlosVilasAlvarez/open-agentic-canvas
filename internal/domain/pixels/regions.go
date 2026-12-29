package pixels

import (
	"cmp"
	"image"
	"slices"
)

const (
	// Differences closer than a cell become one region.
	cell       = 8
	maxRegions = 12
)

type Grid struct {
	columns, rows int
	set           []bool
}

func (r Result) regions() []Rect {
	width := r.Width
	g := Grid{columns: (width + cell - 1) / cell, rows: (r.Height + cell - 1) / cell}
	g.set = make([]bool, g.columns*g.rows)
	for i, mark := range r.marks {
		if mark == 1 {
			g.set[(i/width/cell)*g.columns+(i%width)/cell] = true
		}
	}
	var found []Rect
	for i := range g.set {
		if g.set[i] {
			found = append(found, r.tight(g.take(i)))
		}
	}
	slices.SortStableFunc(found, func(a, b Rect) int { return cmp.Compare(b.Width*b.Height, a.Width*a.Height) })
	return found[:min(len(found), maxRegions)]
}

// Cells one apart are connected.
func (g *Grid) take(start int) Rect {
	left, top, right, bottom := g.columns, g.rows, 0, 0
	stack := []int{start}
	g.set[start] = false
	for len(stack) > 0 {
		at := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		x, y := at%g.columns, at/g.columns
		left, top, right, bottom = min(left, x), min(top, y), max(right, x), max(bottom, y)
		stack = g.spread(stack, image.Pt(x, y))
	}
	return Rect{left * cell, top * cell, (right - left + 1) * cell, (bottom - top + 1) * cell}
}

func (g *Grid) spread(stack []int, from image.Point) []int {
	x, y := from.X, from.Y
	for ny := max(y-2, 0); ny <= min(y+2, g.rows-1); ny++ {
		for nx := max(x-2, 0); nx <= min(x+2, g.columns-1); nx++ {
			if at := ny*g.columns + nx; g.set[at] {
				g.set[at] = false
				stack = append(stack, at)
			}
		}
	}
	return stack
}

func (r Result) tight(box Rect) Rect {
	left, top, right, bottom := r.Width, r.Height, 0, 0
	for y := box.Y; y < min(box.Y+box.Height, r.Height); y++ {
		for x := box.X; x < min(box.X+box.Width, r.Width); x++ {
			if r.Differs(x, y) {
				left, top, right, bottom = min(left, x), min(top, y), max(right, x), max(bottom, y)
			}
		}
	}
	return Rect{left, top, right - left + 1, bottom - top + 1}
}

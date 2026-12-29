package pixels

import (
	"image"
	"iter"
	"math"
)

type Rect struct{ X, Y, Width, Height int }

type Options struct {
	// Threshold is how different two colours must be, from 0 to 1; 0 means 0.1.
	Threshold float64
	Mask      []Rect
}

// Result covers the union of both sizes.
type Result struct {
	Width, Height       int
	Compared, Different int
	// Largest first.
	Regions []Rect
	marks   []byte
}

// Percent goes from 0 to 100.
func (r Result) Percent() float64 {
	if r.Compared == 0 {
		return 0
	}
	return 100 * float64(r.Different) / float64(r.Compared)
}

func (r Result) Differs(x, y int) bool { return r.marks[y*r.Width+x] == 1 }

const (
	defaultThreshold = 0.1
	// maxDelta is the largest YIQ distance between two colours.
	maxDelta = 35215.0
	masked   = 2
)

// Compare looks at two pictures pixel by pixel. What only one of them covers differs.
func Compare(a, b Image, options Options) Result {
	threshold := options.Threshold
	if threshold <= 0 {
		threshold = defaultThreshold
	}
	r := Result{Width: max(a.Width, b.Width), Height: max(a.Height, b.Height)}
	r.marks = make([]byte, r.Width*r.Height)
	for _, m := range options.Mask {
		r.fill(m, masked)
	}
	pair := [2]Image{a, b}
	limit := maxDelta * threshold * threshold
	for y := range r.Height {
		for x := range r.Width {
			r.look(pair, image.Pt(x, y), limit)
		}
	}
	r.Regions = r.regions()
	return r
}

func (r *Result) fill(area Rect, value byte) {
	for y := max(area.Y, 0); y < min(area.Y+area.Height, r.Height); y++ {
		for x := max(area.X, 0); x < min(area.X+area.Width, r.Width); x++ {
			r.marks[y*r.Width+x] = value
		}
	}
}

func (r *Result) look(pair [2]Image, at image.Point, limit float64) {
	i := at.Y*r.Width + at.X
	if r.marks[i] == masked {
		r.marks[i] = 0
		return
	}
	r.Compared++
	// A soft edge only counts as the same when both pictures have both pixels.
	distance := distanceAt(pair, at)
	if distance > limit && (math.IsInf(distance, 1) || !softEdge(pair, at)) {
		r.marks[i] = 1
		r.Different++
	}
}

// Infinite where one picture has no pixel.
func distanceAt(pair [2]Image, at image.Point) float64 {
	a, b := pair[0], pair[1]
	if !a.has(at.X, at.Y) || !b.has(at.X, at.Y) {
		return math.Inf(1)
	}
	p, q := a.Pix[a.offset(at.X, at.Y):][:4], b.Pix[b.offset(at.X, at.Y):][:4]
	if [4]byte(p) == [4]byte(q) {
		return 0
	}
	return delta(p, q)
}

// Composites over white.
func blend(c, alpha byte) float64 { return 255 + (float64(c)-255)*float64(alpha)/255 }

func yiq(p []byte) [3]float64 {
	r, g, b := blend(p[0], p[3]), blend(p[1], p[3]), blend(p[2], p[3])
	return [3]float64{
		r*0.29889531 + g*0.58662247 + b*0.11448223,
		r*0.59597799 - g*0.27417610 - b*0.32180189,
		r*0.21147017 - g*0.52261711 + b*0.31114694,
	}
}

// Kotsarenko and Ramos.
func delta(p, q []byte) float64 {
	one, two := yiq(p), yiq(q)
	y, i, c := one[0]-two[0], one[1]-two[1], one[2]-two[2]
	return 0.5053*y*y + 0.299*i*i + 0.1957*c*c
}

func brightness(img Image, at image.Point) float64 { return yiq(img.Pix[img.offset(at.X, at.Y):])[0] }

func around(img Image, at image.Point) iter.Seq[image.Point] {
	return func(yield func(image.Point) bool) {
		for y := max(at.Y-1, 0); y <= min(at.Y+1, img.Height-1); y++ {
			for x := max(at.X-1, 0); x <= min(at.X+1, img.Width-1); x++ {
				if next := image.Pt(x, y); next != at && !yield(next) {
					return
				}
			}
		}
	}
}

// As in pixelmatch, the edge of the picture counts as one equal neighbour.
func border(img Image, at image.Point) int {
	if at.X == 0 || at.Y == 0 || at.X == img.Width-1 || at.Y == img.Height-1 {
		return 1
	}
	return 0
}

type Extremes struct {
	Same         int
	Low, High    float64
	Dark, Bright image.Point
}

func neighbours(img Image, at image.Point) Extremes {
	found := Extremes{Same: border(img, at)}
	centre := brightness(img, at)
	for next := range around(img, at) {
		switch d := brightness(img, next) - centre; {
		case d == 0:
			found.Same++
		case d < found.Low:
			found.Low, found.Dark = d, next
		case d > found.High:
			found.High, found.Bright = d, next
		}
	}
	return found
}

func softEdge(pair [2]Image, at image.Point) bool {
	return antialiased(pair, at) || antialiased([2]Image{pair[1], pair[0]}, at)
}

// The antialiasing test of pixelmatch.
func antialiased(pair [2]Image, at image.Point) bool {
	found := neighbours(pair[0], at)
	if found.Same > 2 || found.Low == 0 || found.High == 0 {
		return false
	}
	return flat(pair, found.Dark) || flat(pair, found.Bright)
}

func flat(pair [2]Image, at image.Point) bool {
	return siblings(pair[0], at) && pair[1].has(at.X, at.Y) && siblings(pair[1], at)
}

func siblings(img Image, at image.Point) bool {
	count := border(img, at)
	centre := [4]byte(img.Pix[img.offset(at.X, at.Y):][:4])
	for next := range around(img, at) {
		if [4]byte(img.Pix[img.offset(next.X, next.Y):][:4]) == centre {
			count++
		}
	}
	return count > 2
}

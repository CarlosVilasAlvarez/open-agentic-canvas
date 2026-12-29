package pixels

const gap = 16

// SideBySide puts the first picture, the second and the second faded with the differences in red
// next to each other, with a box around every region.
func SideBySide(a, b Image, r Result) Image {
	out := New(3*r.Width+2*gap, r.Height)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = 128, 128, 128, 255
	}
	paste(out, a, 0)
	paste(out, b, r.Width+gap)
	third := 2 * (r.Width + gap)
	paste(out, faded(b), third)
	r.mark(out, third)
	return out
}

// mark paints the differences over the third picture and boxes every region on the three.
func (r Result) mark(out Image, third int) {
	for y := range r.Height {
		for x := range r.Width {
			if r.Differs(x, y) {
				out.set(third+x, y, 230, 0, 60)
			}
		}
	}
	for _, region := range r.Regions {
		for column := range 3 {
			outline(out, region, column*(r.Width+gap))
		}
	}
}

func paste(out, source Image, left int) {
	for y := range source.Height {
		for x := range source.Width {
			p := source.Pix[source.offset(x, y):][:4]
			out.set(left+x, y, byte(blend(p[0], p[3])), byte(blend(p[1], p[3])), byte(blend(p[2], p[3])))
		}
	}
}

// faded is a picture washed out, so that what is painted over it stands out.
func faded(source Image) Image {
	out := New(source.Width, source.Height)
	for i := 0; i < len(out.Pix); i += 4 {
		p := source.Pix[i:][:4]
		out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = fade(p[0], p[3]), fade(p[1], p[3]), fade(p[2], p[3]), 255
	}
	return out
}

func fade(c, alpha byte) byte { return byte(255 - (255-blend(c, alpha))*0.3) }

func outline(out Image, r Rect, left int) {
	for x := r.X - 1; x <= r.X+r.Width; x++ {
		out.set(left+x, r.Y-1, 230, 0, 60)
		out.set(left+x, r.Y+r.Height, 230, 0, 60)
	}
	for y := r.Y - 1; y <= r.Y+r.Height; y++ {
		out.set(left+r.X-1, y, 230, 0, 60)
		out.set(left+r.X+r.Width, y, 230, 0, 60)
	}
}

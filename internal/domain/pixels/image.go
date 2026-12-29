// Package pixels compares two pictures the way a person would: by perceived colour, ignoring the
// soft edges that differ between two renderings of the same shape.
package pixels

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	"image/png"
)

// Image is an opaque or translucent picture, four bytes per pixel, not premultiplied.
type Image struct {
	Width, Height int
	Pix           []byte
}

// New returns a picture of one size, transparent.
func New(width, height int) Image {
	return Image{Width: width, Height: height, Pix: make([]byte, 4*width*height)}
}

// Decode reads a PNG.
func Decode(data []byte) (Image, error) {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return Image{}, fmt.Errorf("decode the picture: %w", err)
	}
	bounds := decoded.Bounds()
	out := New(bounds.Dx(), bounds.Dy())
	target := &image.NRGBA{Pix: out.Pix, Stride: 4 * out.Width, Rect: image.Rect(0, 0, out.Width, out.Height)}
	draw.Draw(target, target.Rect, decoded, bounds.Min, draw.Src)
	return out, nil
}

// Encode writes a PNG.
func (i Image) Encode() ([]byte, error) {
	source := &image.NRGBA{Pix: i.Pix, Stride: 4 * i.Width, Rect: image.Rect(0, 0, i.Width, i.Height)}
	var out bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, source); err != nil {
		return nil, fmt.Errorf("encode the picture: %w", err)
	}
	return out.Bytes(), nil
}

func (i Image) offset(x, y int) int { return 4 * (y*i.Width + x) }

func (i Image) has(x, y int) bool { return x >= 0 && y >= 0 && x < i.Width && y < i.Height }

func (i Image) set(x, y int, r, g, b byte) {
	if !i.has(x, y) {
		return
	}
	at := i.offset(x, y)
	i.Pix[at], i.Pix[at+1], i.Pix[at+2], i.Pix[at+3] = r, g, b, 255
}

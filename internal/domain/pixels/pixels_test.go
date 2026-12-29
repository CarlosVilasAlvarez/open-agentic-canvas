package pixels_test

import (
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/pixels"
)

// picture is white with black rectangles.
func picture(width, height int, black ...pixels.Rect) pixels.Image {
	img := pixels.New(width, height)
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for _, r := range black {
		for y := r.Y; y < r.Y+r.Height; y++ {
			for x := r.X; x < r.X+r.Width; x++ {
				at := 4 * (y*width + x)
				img.Pix[at], img.Pix[at+1], img.Pix[at+2] = 0, 0, 0
			}
		}
	}
	return img
}

func TestCompare_findsTheAreasThatDiffer(t *testing.T) {
	tests := []struct {
		name    string
		a, b    pixels.Image
		options pixels.Options
		percent float64
		regions []pixels.Rect
	}{
		{name: "same", a: picture(100, 100), b: picture(100, 100)},
		{
			name: "two far blocks", a: picture(100, 100),
			b:       picture(100, 100, pixels.Rect{X: 2, Y: 3, Width: 10, Height: 10}, pixels.Rect{X: 70, Y: 70, Width: 20, Height: 10}),
			percent: 3,
			regions: []pixels.Rect{{X: 70, Y: 70, Width: 20, Height: 10}, {X: 2, Y: 3, Width: 10, Height: 10}},
		},
		{
			name: "masked", a: picture(100, 100), b: picture(100, 100, pixels.Rect{X: 2, Y: 3, Width: 10, Height: 10}),
			options: pixels.Options{Mask: []pixels.Rect{{X: 0, Y: 0, Width: 20, Height: 20}}},
		},
		{
			name: "one is taller", a: picture(10, 10), b: picture(10, 20), percent: 50,
			regions: []pixels.Rect{{X: 0, Y: 10, Width: 10, Height: 10}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := pixels.Compare(test.a, test.b, test.options)
			if got.Percent() != test.percent {
				t.Errorf("percent %v, want %v", got.Percent(), test.percent)
			}
			if len(got.Regions) != len(test.regions) {
				t.Fatalf("regions %v, want %v", got.Regions, test.regions)
			}
			for i, want := range test.regions {
				if got.Regions[i] != want {
					t.Errorf("region %d is %v, want %v", i, got.Regions[i], want)
				}
			}
		})
	}
}

func TestCompare_ignoresFaintColourDifferences(t *testing.T) {
	a, b := picture(4, 4), picture(4, 4)
	b.Pix[0] = 250
	if got := pixels.Compare(a, b, pixels.Options{}); got.Different != 0 {
		t.Fatal(got.Different)
	}
}

func TestCompare_ignoresASoftEdge(t *testing.T) {
	a, b := picture(12, 12, pixels.Rect{Width: 6, Height: 12}), picture(12, 12, pixels.Rect{Width: 6, Height: 12})
	for _, img := range []struct {
		pix  []byte
		grey byte
	}{{a.Pix, 90}, {b.Pix, 170}} {
		for y := range 12 {
			at := 4 * (y*12 + 6)
			img.pix[at], img.pix[at+1], img.pix[at+2] = img.grey, img.grey, img.grey
		}
	}
	if got := pixels.Compare(a, b, pixels.Options{}); got.Different > 4 {
		t.Fatalf("%d pixels of an edge count as different", got.Different)
	}
}

func TestSideBySide_putsThreeColumnsAndSurvivesEncoding(t *testing.T) {
	a, b := picture(20, 20), picture(20, 20, pixels.Rect{X: 5, Y: 5, Width: 4, Height: 4})
	sheet := pixels.SideBySide(a, b, pixels.Compare(a, b, pixels.Options{}))
	data, err := sheet.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := pixels.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Width != 92 || decoded.Height != 20 {
		t.Fatalf("size %dx%d", decoded.Width, decoded.Height)
	}
}

func TestDecode_refusesWhatIsNotAPNG(t *testing.T) {
	if _, err := pixels.Decode([]byte("no")); err == nil {
		t.Fatal("no error")
	}
}

package reading

import (
	"context"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// region is a part of a frame as fractions of its width and height.
type region struct{ left, top, right, bottom float64 }

const third = 1.0 / 3

// parseArea reads words such as "top right". The thirds of the frame are its edges and middle.
func parseArea(area string) (region, error) {
	r := region{0, 0, 1, 1}
	words := strings.Fields(strings.ToLower(area))
	middle := slices.ContainsFunc(words, func(w string) bool { return w == "center" || w == "middle" })
	for _, word := range words {
		switch word {
		case "top":
			r.bottom = third
		case "bottom":
			r.top = 2 * third
		case "left":
			r.right = third
		case "right":
			r.left = 2 * third
		case "center", "middle":
		default:
			return r, fault.Newf(fault.Invalid, codeFind, "%q is not a place", area).
				WithFix("Use top, bottom, left, right, center, or two of them")
		}
	}
	if middle {
		r = r.centred()
	}
	return r, nil
}

// centred takes the middle third of each direction that no edge was named for.
func (r region) centred() region {
	if r.left == 0 && r.right == 1 {
		r.left, r.right = third, 2*third
	}
	if r.top == 0 && r.bottom == 1 {
		r.top, r.bottom = third, 2*third
	}
	return r
}

// holds says whether at least half of a box lies in the region: the containers of a whole screen
// touch every corner and are in none.
func holds(area ports.Rect, box ports.Rect) bool {
	w := min(area.X+area.Width, box.X+box.Width) - max(area.X, box.X)
	h := min(area.Y+area.Height, box.Y+box.Height) - max(area.Y, box.Y)
	return w > 0 && h > 0 && w*h >= box.Width*box.Height/2
}

// placement is where the elements of a frame are, and the part of it asked about.
type placement struct {
	frame string
	boxes map[string]ports.Rect
	area  ports.Rect
}

// locate measures a frame and works out which part of it an area such as "top right" is.
func (s *Service) locate(ctx context.Context, frame canvas.Frame, area string) (placement, error) {
	boxes, err := s.deps.Boxes.Boxes(ctx, frame.ID)
	if err != nil {
		return placement{}, err
	}
	size, err := canvas.ParseSize(frame.Size)
	if err != nil {
		return placement{}, err
	}
	r, err := parseArea(area)
	if err != nil {
		return placement{}, err
	}
	width, height := float64(size.Width), float64(size.Height)
	measured := map[string]ports.Rect{}
	for address, box := range boxes {
		key := board.Bare(address)
		if old, ok := measured[key]; !ok || box.Y < old.Y {
			measured[key] = box
		}
		if size.Auto {
			height = max(height, box.Y+box.Height)
		}
	}
	part := ports.Rect{X: r.left * width, Y: r.top * height, Width: (r.right - r.left) * width, Height: (r.bottom - r.top) * height}
	return placement{frame.ID, measured, part}, nil
}

// keep drops the matches that are not shown in the area, and says where the others are.
func (p placement) keep(matches []Match) []Match {
	var kept []Match
	for _, m := range matches {
		if box, ok := p.boxes[board.Bare(m.Address)]; ok && holds(p.area, box) {
			m.Frame, m.Box = p.frame, &box
			kept = append(kept, m)
		}
	}
	return kept
}

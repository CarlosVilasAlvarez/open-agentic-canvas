package delivering

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/pixels"
)

const codeCompare = "compare.with"

// CompareInput says what to compare with what.
type CompareInput struct {
	Target    string   `json:"target" required:"true" doc:"The frame or board that is right, such as cart"`
	With      string   `json:"with" required:"true" doc:"What was built: an http(s) URL, a PNG in the project, or another frame or board"`
	Size      string   `json:"size" doc:"Compare at this size instead of the frame's"`
	Threshold float64  `json:"threshold" doc:"Colour difference that counts, 0 to 1 (default 0.1)"`
	Mask      []string `json:"mask" doc:"Elements of the target to ignore, such as clock"`
}

// Region is an area that differs.
type Region struct {
	X, Y, W, H int
	// Elements are the ones of the target that the area covers.
	Elements []string `json:"elements"`
}

// CompareOutput says how alike they are.
type CompareOutput struct {
	Same    float64  `json:"same"`
	Width   int      `json:"width"`
	Height  int      `json:"height"`
	Regions []Region `json:"regions,omitempty"`
	// Changes are differences element by element, when the other side is a page or a frame.
	Changes []string `json:"changes,omitempty"`
	// Picture is where the side by side was saved.
	Picture  string `json:"picture,omitempty"`
	pictures []ports.Picture
}

// Pictures is the target, what was built and the differences, side by side.
func (o CompareOutput) Pictures() []ports.Picture { return o.pictures }

// Text is the short form.
func (o CompareOutput) Text() string {
	var b strings.Builder
	// Rounded down, so that 100 means that nothing differs.
	fmt.Fprintf(&b, "%g%% the same (%dx%d)", math.Floor(o.Same*100)/100, o.Width, o.Height)
	if len(o.Regions) == 0 {
		b.WriteString("; no area differs")
	} else {
		fmt.Fprintf(&b, "; %d area(s) differ:", len(o.Regions))
	}
	b.WriteByte('\n')
	for _, r := range o.Regions {
		fmt.Fprintf(&b, "- at %d,%d %dx%d: %s\n", r.X, r.Y, r.W, r.H, cmp.Or(strings.Join(r.Elements, ", "), "no element of the target"))
	}
	for _, change := range o.Changes {
		fmt.Fprintf(&b, "%s\n", change)
	}
	if o.Picture != "" {
		fmt.Fprintf(&b, "side by side: %s\n", o.Picture)
	}
	return b.String()
}

// Seen is one element of a page as the capture bundle reads it.
type Seen struct {
	OID        string `json:"oid"`
	TestID     string `json:"testid"`
	ID         string `json:"id"`
	Text       string `json:"text"`
	Tag        string `json:"tag"`
	Box        Box    `json:"box"`
	Color      string `json:"color"`
	Background string `json:"background"`
	Font       string `json:"font"`
}

// Box is where an element is, in CSS pixels.
type Box struct{ X, Y, W, H int }

// Side is one of the two things compared.
type Side struct {
	picture pixels.Image
	// elements are empty for a picture.
	elements []Seen
	// frame is what a side of the design shows; scale its picture pixels per CSS pixel.
	frame canvas.Frame
	scale float64
}

// Sides are the design and what was built from it.
type Sides struct{ Target, Built *Side }

// Compare looks at a frame and at what was built from it.
func (s *Service) Compare(ctx context.Context, in CompareInput) (CompareOutput, error) {
	frame, err := s.targetFrame(in)
	if err != nil {
		return CompareOutput{}, err
	}
	built, err := s.savedPicture(ctx, in.With, frame.Size)
	if err != nil {
		return CompareOutput{}, err
	}
	scale := 1.0
	if built != nil {
		scale = built.scale
	}
	target, err := s.frameSide(ctx, frame, scale)
	if err != nil {
		return CompareOutput{}, err
	}
	if built == nil {
		if built, err = s.liveSide(ctx, in.With, target); err != nil {
			return CompareOutput{}, err
		}
	}
	return s.report(ctx, in, Sides{target, built})
}

// targetFrame is the frame that is right, at the size asked for.
func (s *Service) targetFrame(in CompareInput) (canvas.Frame, error) {
	frames, err := framesFor(s.deps.Workspace.Snapshot(), []string{in.Target})
	if err != nil {
		return canvas.Frame{}, err
	}
	frame := frames[0]
	if in.Size == "" {
		return frame, nil
	}
	frame.Size = in.Size
	_, err = canvas.ParseSize(in.Size)
	return frame, err
}

// savedPicture reads a picture of the project to compare with, and the scale it was taken at; nil
// when with is not one.
func (s *Service) savedPicture(ctx context.Context, with, frameSize string) (*Side, error) {
	if !strings.EqualFold(path.Ext(with), ".png") || strings.Contains(with, "://") {
		return nil, nil
	}
	data, err := s.deps.Project.ReadProject(ctx, with)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", with, err)
	}
	picture, err := pixels.Decode(data)
	if err != nil {
		return nil, fault.Newf(fault.Invalid, codeCompare, "%s is not a PNG picture", with).WithFix("Send a PNG screenshot")
	}
	size, err := canvas.ParseSize(frameSize)
	if err != nil {
		return nil, err
	}
	built := &Side{picture: picture, scale: 1}
	for _, factor := range []int{2, 3} {
		if picture.Width == factor*size.Width {
			built.scale = float64(factor)
		}
	}
	return built, nil
}

func (s *Service) frameSide(ctx context.Context, frame canvas.Frame, scale float64) (*Side, error) {
	view, err := s.openFrame(ctx, frame, scale)
	if err != nil {
		return nil, err
	}
	defer view.page.Close()
	side, err := look(ctx, view)
	if err != nil {
		return nil, err
	}
	side.frame, side.scale = frame, scale
	return side, nil
}

// look photographs a page and reads its elements.
func look(ctx context.Context, view Shown) (*Side, error) {
	data, err := view.screenshot(ctx, "png", 1)
	if err != nil {
		return nil, fmt.Errorf("take the picture: %w", err)
	}
	picture, err := pixels.Decode(data)
	if err != nil {
		return nil, err
	}
	out := &Side{picture: picture}
	if err := view.page.Evaluate(ctx, "window.oacCapture.elements()", &out.elements); err != nil {
		return nil, fmt.Errorf("read the elements: %w", err)
	}
	return out, nil
}

func isWeb(address string) bool {
	return strings.HasPrefix(address, "http://") || strings.HasPrefix(address, "https://")
}

// liveSide shows a page or another frame in the viewport of the target.
func (s *Service) liveSide(ctx context.Context, with string, target *Side) (*Side, error) {
	if isWeb(with) {
		return s.pageSide(ctx, with, target.picture)
	}
	frames, err := framesFor(s.deps.Workspace.Snapshot(), []string{with})
	if err != nil {
		return nil, fault.Newf(fault.Invalid, codeCompare, "%q is not a URL, a PNG of the project or a frame", with).
			WithFix("Send with: an http(s) URL, a path ending in .png, or a frame or board")
	}
	other := frames[0]
	other.Size, other.Theme = target.frame.Size, cmp.Or(other.Theme, target.frame.Theme)
	return s.frameSide(ctx, other, 1)
}

func (s *Service) pageSide(ctx context.Context, address string, viewport pixels.Image) (*Side, error) {
	page, err := s.openPage(ctx, Origin{url: address}, viewport.Width)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	view := Shown{page: page, width: viewport.Width, height: viewport.Height}
	if err := page.Resize(ctx, view.width, view.height); err != nil {
		return nil, err
	}
	if err := page.Evaluate(ctx, "window.oacCapture.settle()", nil); err != nil {
		return nil, fmt.Errorf("settle %s: %w", address, err)
	}
	return look(ctx, view)
}

// elementName is how an element of the target is called in the answer.
func elementName(e Seen) string {
	if e.OID != "" {
		return e.OID
	}
	return cmp.Or(e.TestID, e.ID, e.Tag)
}

// maskOf finds the areas of the named elements of the target.
func maskOf(target *Side, names []string) ([]pixels.Rect, error) {
	var rects []pixels.Rect
	for _, name := range names {
		before := len(rects)
		for _, e := range target.elements {
			if e.OID == name || strings.HasSuffix(e.OID, "/"+name) || e.ID == name {
				rects = append(rects, scaled(e.Box, target.scale))
			}
		}
		if len(rects) == before {
			return nil, fault.Newf(fault.NotFound, codeCompare, "mask: there is no element %q in the target", name).
				WithFix("Name elements of the target, as outline lists them")
		}
	}
	return rects, nil
}

func scaled(b Box, scale float64) pixels.Rect {
	return pixels.Rect{X: int(float64(b.X) * scale), Y: int(float64(b.Y) * scale), Width: int(float64(b.W) * scale), Height: int(float64(b.H) * scale)}
}

// covered lists the smallest elements of the target that an area touches.
func covered(target *Side, region pixels.Rect) []string {
	var touching []Seen
	for _, e := range target.elements {
		r := scaled(e.Box, target.scale)
		if r.X < region.X+region.Width && region.X < r.X+r.Width && r.Y < region.Y+region.Height && region.Y < r.Y+r.Height {
			touching = append(touching, e)
		}
	}
	slices.SortStableFunc(touching, func(a, b Seen) int { return cmp.Compare(a.Box.W*a.Box.H, b.Box.W*b.Box.H) })
	var names []string
	for _, e := range touching[:min(len(touching), 3)] {
		names = append(names, elementName(e))
	}
	return names
}

func (s *Service) report(ctx context.Context, in CompareInput, sides Sides) (CompareOutput, error) {
	target, built := sides.Target, sides.Built
	mask, err := maskOf(target, in.Mask)
	if err != nil {
		return CompareOutput{}, err
	}
	result := pixels.Compare(target.picture, built.picture, pixels.Options{Threshold: in.Threshold, Mask: mask})
	out := CompareOutput{Same: 100 - result.Percent(), Width: result.Width, Height: result.Height}
	for _, r := range result.Regions {
		out.Regions = append(out.Regions, Region{r.X, r.Y, r.Width, r.Height, covered(target, r)})
	}
	if target.picture.Width != built.picture.Width || target.picture.Height != built.picture.Height {
		out.Changes = append(out.Changes, fmt.Sprintf("sizes differ: the frame is %dx%d, the other %dx%d",
			target.picture.Width, target.picture.Height, built.picture.Width, built.picture.Height))
	}
	out.Changes = append(out.Changes, elementChanges(target.elements, built.elements)...)
	data, err := pixels.SideBySide(target.picture, built.picture, result).Encode()
	if err != nil {
		return CompareOutput{}, err
	}
	name := "compare-" + target.frame.ID
	if out.Picture, err = s.deps.Shots.SaveShot(ctx, name+".png", data); err != nil {
		return CompareOutput{}, fmt.Errorf("save the picture: %w", err)
	}
	out.pictures = []ports.Picture{{Name: name, MIME: "image/png", Data: data, Path: out.Picture}}
	return out, nil
}

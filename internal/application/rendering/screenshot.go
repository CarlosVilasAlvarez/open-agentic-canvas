package rendering

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeShot       = "screenshot.input"
	codeShotExists = "screenshot.exists"
	maxScale       = 4
	minScale       = 0.1
	maxMoments     = 20
	// lastMoment bounds how long a page is run for one picture.
	lastMoment  = 600_000
	pictureMIME = "image/png"
)

// ScreenshotInput says what to take a picture of.
type ScreenshotInput struct {
	Target    string         `json:"target" required:"true" doc:"Frame, board or element (cart, cart-error/pay)"`
	Scale     float64        `json:"scale,omitempty" doc:"Picture pixels per CSS pixel, 0.1 to 4 (default 1)"`
	Size      string         `json:"size,omitempty" doc:"Show at this size instead: phone, desktop, 390xauto..."`
	Theme     string         `json:"theme,omitempty" doc:"A theme of tokens.json"`
	State     map[string]any `json:"state,omitempty" doc:"Values of the board's state to show, such as {\"status\":\"error\"}"`
	Rev       int            `json:"rev,omitempty" doc:"Show it as it was after this revision, which history lists: the picture of before a change"`
	At        []float64      `json:"at,omitempty" doc:"Moments in ms after loading, at most 600000, one picture each, to see animations. Without it the page is shown settled"`
	Out       string         `json:"out,omitempty" doc:"Also write the PNG to this path inside the project"`
	Overwrite bool           `json:"overwrite,omitempty" doc:"replace the file of out that is already there; without it the picture is refused"`
}

// Shot is one saved picture.
type Shot struct {
	Path   string   `json:"path"`
	At     *float64 `json:"at,omitempty"`
	Width  int      `json:"width"`
	Height int      `json:"height"`
	// Reduced is the scale of a picture that would be too large at the one asked for.
	Reduced float64 `json:"reduced,omitempty"`
}

// ScreenshotOutput is the pictures taken.
type ScreenshotOutput struct {
	Target   string `json:"target"`
	Shots    []Shot `json:"shots"`
	pictures []ports.Picture
}

// Text lists where the pictures are.
func (o ScreenshotOutput) Text() string {
	var b strings.Builder
	for _, shot := range o.Shots {
		fmt.Fprintf(&b, "%s %dx%d", shot.Path, shot.Width, shot.Height)
		if shot.At != nil {
			fmt.Fprintf(&b, " at %g ms", *shot.At)
		}
		if shot.Reduced != 0 {
			fmt.Fprintf(&b, " (whole, at scale %.2f to fit %d px: take its elements to see detail)", shot.Reduced, longestShot)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// Pictures returns the images themselves.
func (o ScreenshotOutput) Pictures() []ports.Picture { return o.pictures }

func checkShot(in ScreenshotInput) error {
	invalid := func(message, fix string) error { return fault.New(fault.Invalid, codeShot, message, fix) }
	switch {
	case in.Scale != 0 && (in.Scale < minScale || in.Scale > maxScale):
		return invalid(fmt.Sprintf("scale %g is out of range", in.Scale), "Send scale from 0.1 to 4")
	case len(in.At) > maxMoments:
		return invalid("too many moments in at", fmt.Sprintf("Send at most %d", maxMoments))
	case slices.ContainsFunc(in.At, func(ms float64) bool { return ms < 0 }):
		return invalid("at has a negative moment", "Send milliseconds after loading, such as [0, 200, 600]")
	case slices.ContainsFunc(in.At, func(ms float64) bool { return ms > lastMoment }):
		return invalid("at has a moment too far away", fmt.Sprintf("Send at most %d ms", lastMoment))
	}
	return checkOut(in.Out)
}

func checkOut(out string) error {
	inside := !path.IsAbs(out) && path.Clean(out) != ".." && !strings.HasPrefix(path.Clean(out), "../")
	if out == "" || inside && path.Ext(out) == ".png" && !strings.Contains(out, `\`) {
		return nil
	}
	return fault.New(fault.Invalid, codeShot, fmt.Sprintf("out %q is not a .png path inside the project", out),
		"Send a relative path such as docs/cart.png")
}

// Screenshot takes pictures of a frame or element and saves them.
func (s *Service) Screenshot(ctx context.Context, in ScreenshotInput) (ScreenshotOutput, error) {
	defer s.demand.begin()()
	if err := checkShot(in); err != nil {
		return ScreenshotOutput{}, err
	}
	if err := s.free(ctx, in); err != nil {
		return ScreenshotOutput{}, err
	}
	v, err := s.viewAt(ctx, in.Rev, in.Target, overrides{in.Size, in.Theme, in.State})
	if err != nil {
		return ScreenshotOutput{}, err
	}
	pictures, err := camera{s, v, cmp.Or(in.Scale, 1)}.take(ctx, in.At)
	if err != nil {
		return ScreenshotOutput{}, err
	}
	return s.keep(ctx, in, pictures)
}

// free refuses to write over a file unless told to: what is outside the design has no history.
func (s *Service) free(ctx context.Context, in ScreenshotInput) error {
	if in.Out == "" || in.Overwrite {
		return nil
	}
	names := []string{in.outAt(nil)}
	if len(in.At) > 0 {
		names = nil
		for _, at := range in.At {
			names = append(names, in.outAt(&at))
		}
	}
	for _, name := range names {
		if _, err := s.deps.Files.ReadProject(ctx, name); err == nil {
			return fault.Newf(fault.Conflict, codeShotExists, "%s already exists", name).
				WithFix(`Send another out, or "overwrite": true (--overwrite) to replace what is there`)
		}
	}
	return nil
}

// moment is what the name of a picture says of when it was taken.
func moment(at *float64) string {
	if at == nil {
		return ""
	}
	return fmt.Sprintf("-%gms", *at)
}

// outAt is the file asked for, with the moment of a picture.
func (in ScreenshotInput) outAt(at *float64) string {
	return strings.TrimSuffix(in.Out, ".png") + moment(at) + ".png"
}

// taken is one picture before it is saved.
type taken struct {
	at            *float64
	data          []byte
	width, height int
	reduced       float64
}

// camera takes pictures of one view.
type camera struct {
	service *Service
	view    view
	scale   float64
}

func (c camera) open(ctx context.Context) (ports.Page, error) {
	return c.service.openStarted(ctx, c.view, c.scale)
}

// take opens the page once: for a picture of it settled, or one at each moment.
func (c camera) take(ctx context.Context, at []float64) ([]taken, error) {
	page, err := c.open(ctx)
	if err != nil {
		return nil, err
	}
	defer page.Close()
	if len(at) > 0 {
		return c.moments(ctx, page, at)
	}
	if err := page.Evaluate(ctx, settle, nil); err != nil {
		return nil, fmt.Errorf("settle the page: %w", err)
	}
	one, err := c.shoot(ctx, page)
	return []taken{one}, err
}

// moments advances the page in time order and returns the pictures in the order asked.
func (c camera) moments(ctx context.Context, page ports.Page, at []float64) ([]taken, error) {
	order := make([]int, len(at))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(at[a], at[b]) })
	pictures := make([]taken, len(at))
	now := 0.0
	for _, i := range order {
		moment := at[i]
		if err := page.Evaluate(ctx, fmt.Sprintf("window.__oac.advance(%g)", moment-now), nil); err != nil {
			return nil, fmt.Errorf("advance the page: %w", err)
		}
		now = moment
		picture, err := c.shoot(ctx, page)
		if err != nil {
			return nil, err
		}
		picture.at = &moment
		pictures[i] = picture
	}
	return pictures, nil
}

func (c camera) shoot(ctx context.Context, page ports.Page) (taken, error) {
	v := c.view
	height, err := c.service.documentHeight(ctx, page, v)
	if err != nil {
		return taken{}, err
	}
	area := ports.Rect{Width: float64(v.doc.Size.Width), Height: float64(height)}
	shot := ports.Shot{Format: "png"}
	switch {
	case v.element != "":
		if area, err = elementBox(ctx, page, v.element); err != nil {
			return taken{}, err
		}
		shot.Clip = &area
	case v.doc.Size.Auto:
		shot.Clip = &area
	}
	fitted := fitting(longestShot, area, c.scale)
	one := taken{width: int(area.Width*fitted + 0.5), height: int(area.Height*fitted + 0.5)}
	if fitted < c.scale {
		// The page is open at the scale asked for: the picture shrinks from there.
		shot.Clip, shot.Scale, one.reduced = &area, fitted/c.scale, fitted
	}
	one.data, err = page.Screenshot(ctx, shot)
	if err != nil {
		return taken{}, fmt.Errorf("take a picture of %s: %w", v.frame.ID, err)
	}
	return one, nil
}

// keep saves the pictures, and copies them to out when asked.
func (s *Service) keep(ctx context.Context, in ScreenshotInput, pictures []taken) (ScreenshotOutput, error) {
	out := ScreenshotOutput{Target: in.Target}
	base := strings.NewReplacer("/", "-", ":", "-").Replace(in.Target)
	if in.Rev != 0 {
		base += fmt.Sprintf("-rev%d", in.Rev)
	}
	for _, picture := range pictures {
		name := base + moment(picture.at) + ".png"
		saved, err := s.deps.Shots.SaveShot(ctx, name, picture.data)
		if err != nil {
			return ScreenshotOutput{}, fmt.Errorf("save the picture %s: %w", name, err)
		}
		if in.Out != "" {
			saved = in.outAt(picture.at)
			if err := s.deps.Files.SaveProject(ctx, saved, picture.data); err != nil {
				return ScreenshotOutput{}, fmt.Errorf("write %s: %w", saved, err)
			}
		}
		out.Shots = append(out.Shots, Shot{Path: saved, At: picture.at, Width: picture.width, Height: picture.height, Reduced: picture.reduced})
		out.pictures = append(out.pictures, ports.Picture{Name: name, MIME: pictureMIME, Data: picture.data, Path: saved})
	}
	return out, nil
}

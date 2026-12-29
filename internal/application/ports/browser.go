// Package ports holds the interfaces that several features share.
package ports

import "context"

type Browser interface {
	// Open returns once document, fonts and images are ready. Without a browser it fails with kind Unavailable.
	Open(ctx context.Context, spec PageSpec) (Page, error)
}

type PageSpec struct {
	URL           string
	Width, Height int
	// Picture pixels per CSS pixel; 0 means 1.
	Scale         float64
	ReducedMotion bool
}

// A Page is used by one goroutine at a time and must be closed.
type Page interface {
	// Evaluate awaits a promise and decodes the JSON value into result, which may be nil. A JavaScript exception is an error.
	Evaluate(ctx context.Context, expression string, result any) error
	Resize(ctx context.Context, width, height int) error
	Screenshot(ctx context.Context, shot Shot) ([]byte, error)
	// PDF uses the CSS page size and prints backgrounds.
	PDF(ctx context.Context) ([]byte, error)
	// Problems lists uncaught exceptions, console errors and failed requests since Open.
	Problems() []string
	// ServedBy is the IP address of the computer that sent the page, empty when none did.
	ServedBy() string
	Close()
}

type Shot struct {
	// In CSS pixels of the document; nil takes the viewport.
	Clip *Rect
	// png, jpeg or webp.
	Format string
	// 1 to 100, for jpeg and webp; 0 means the default.
	Quality int
	// Multiplies the page's own scale; 0 means 1.
	Scale       float64
	Transparent bool
}

// In CSS pixels.
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"w"`
	Height float64 `json:"h"`
}

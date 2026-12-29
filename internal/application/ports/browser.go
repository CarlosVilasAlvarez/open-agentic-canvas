// Package ports holds the ports that several features share.
package ports

import "context"

// Browser opens pages in a real, warm browser.
type Browser interface {
	// Open loads a page and returns when its document, fonts and images are ready. It fails with
	// a fault of kind Unavailable when there is no browser.
	Open(ctx context.Context, spec PageSpec) (Page, error)
}

// PageSpec says what to load and in which viewport.
type PageSpec struct {
	URL           string
	Width, Height int
	// Scale is the number of picture pixels per CSS pixel; 0 means 1.
	Scale float64
	// ReducedMotion makes the page see prefers-reduced-motion: reduce.
	ReducedMotion bool
}

// Page is one open page. It is used by one goroutine at a time and must be closed.
type Page interface {
	// Evaluate runs a JavaScript expression, awaits it when it is a promise, and decodes its JSON
	// value into result (nil to ignore it). A JavaScript exception is an error with its message.
	Evaluate(ctx context.Context, expression string, result any) error
	// Resize changes the viewport.
	Resize(ctx context.Context, width, height int) error
	// Screenshot takes a picture.
	Screenshot(ctx context.Context, shot Shot) ([]byte, error)
	// PDF prints the page with its CSS page size and backgrounds.
	PDF(ctx context.Context) ([]byte, error)
	// Problems lists the uncaught exceptions, console errors and failed requests since Open.
	Problems() []string
	// Close gives the page back.
	Close()
}

// Shot is one picture of a page.
type Shot struct {
	// Clip is the area to take in CSS pixels of the document; nil takes the viewport.
	Clip *Rect
	// Format is png, jpeg or webp.
	Format string
	// Quality goes from 1 to 100 and applies to jpeg and webp; 0 means the default.
	Quality int
	// Scale multiplies the page's own scale, to take small thumbnails; 0 means 1.
	Scale float64
	// Transparent leaves out the default white background.
	Transparent bool
}

// Rect is an area in CSS pixels.
type Rect struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"w"`
	Height float64 `json:"h"`
}

// Package delivering takes designs out of the canvas and brings pages into it: export, handoff to
// developers, import of web pages, and comparison with what was built.
package delivering

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"

// Deps are what the service needs.
type Deps struct {
	Workspace Workspace
	Browser   ports.Browser
	// BaseURL is where the boards are served.
	BaseURL func() string
	Project Project
	Shots   Shots
	// Measure gives the measured tree of a frame, for the handoff.
	Measure Measure
	// Fetcher downloads what imported and exported pages point at.
	Fetcher Fetcher
	// CaptureScript is the bundle of web/src/capture, and RuntimeScript that of web/src/board.
	CaptureScript, RuntimeScript string
	// Prototypes and Player make the single file of a prototype.
	Prototypes Prototypes
	Player     PlayerFiles
}

// Service is the feature.
type Service struct{ deps Deps }

// New returns the service.
func New(deps Deps) *Service { return &Service{deps: deps} }

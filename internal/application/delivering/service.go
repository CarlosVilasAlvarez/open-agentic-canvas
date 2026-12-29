// Package delivering takes designs out of the canvas and brings pages into it: export, handoff to
// developers, import of web pages, and comparison with what was built.
package delivering

import "github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"

type Deps struct {
	Workspace Workspace
	Browser   ports.Browser
	BaseURL   func() string
	Project   Project
	Shots     Shots
	Measure   Measure
	Fetcher   Fetcher
	// CaptureScript is the bundle of web/src/capture, and RuntimeScript that of web/src/board.
	CaptureScript, RuntimeScript string
	Prototypes                   Prototypes
	Player                       PlayerFiles
}

type Service struct{ deps Deps }

func New(deps Deps) *Service { return &Service{deps: deps} }

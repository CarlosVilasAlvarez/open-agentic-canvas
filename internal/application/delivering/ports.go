package delivering

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// Workspace is the live design.
type Workspace interface {
	Snapshot() *workspace.Snapshot
	ReadFile(ctx context.Context, path string) (workspace.File, bool, error)
	Commit(ctx context.Context, commit workspace.Commit) (workspace.Result, error)
}

// Project reads and writes files of the project that uses the tool. A path is relative to the
// project, or absolute for a file the caller names to read.
type Project interface {
	ReadProject(ctx context.Context, path string) ([]byte, error)
	SaveProject(ctx context.Context, path string, data []byte) error
}

// Shots keeps pictures and says where.
type Shots interface {
	SaveShot(ctx context.Context, name string, data []byte) (string, error)
}

// Prototypes resolves a flow, a frame or a board into what the player plays.
type Prototypes interface {
	Playable(id string) (*flow.Playable, error)
}

// PlayerFiles are the player's page and the bundles it loads, of web/src/player.
type PlayerFiles struct{ Page, Style, Script, Icon string }

// Fetcher downloads an http or https address, within a size limit.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (data []byte, mime string, err error)
	// FetchFor downloads what a page links, also from this computer when the page is there too.
	FetchFor(ctx context.Context, page, url string) (data []byte, mime string, err error)
}

// Measure measures a frame as it is shown.
type Measure interface {
	Measure(ctx context.Context, frame string) (Layout, error)
}

// Layout is the measured tree of a frame.
type Layout struct {
	Width, Height int
	// Elements are in document order.
	Elements   []Measured
	Animations []Motion
	// Media are the media queries of the styles.
	Media []string
}

// Measured is one element of a Layout.
type Measured struct {
	// ID is the address, such as cart/pay.
	ID                               string
	Depth                            int
	Tag, Component, Role, Name, Text string
	X, Y, Width, Height              float64
	Hidden                           bool
	Styles                           map[string]Style
	// TextStyle is the text style of tokens.json that sets the font.
	TextStyle string
}

// Style is a computed value and the token it comes from.
type Style struct{ Value, Token string }

// Motion is something that moves.
type Motion struct {
	ID, Name, Type, Easing      string
	Duration, Delay, Iterations float64
	Properties                  []string
	Keyframes                   []map[string]any
}

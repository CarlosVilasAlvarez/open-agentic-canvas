package delivering

import (
	"context"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/flow"
)

type Workspace interface {
	Snapshot() *workspace.Snapshot
	ReadFile(ctx context.Context, path string) (workspace.File, bool, error)
	Commit(ctx context.Context, commit workspace.Commit) (workspace.Result, error)
}

// Paths are relative to the project; a file to read may also be absolute.
type Project interface {
	ReadProject(ctx context.Context, path string) ([]byte, error)
	SaveProject(ctx context.Context, path string, data []byte) error
}

type Shots interface {
	SaveShot(ctx context.Context, name string, data []byte) (string, error)
}

type Prototypes interface {
	Playable(id string) (*flow.Playable, error)
}

type PlayerFiles struct{ Page, Style, Script, Icon string }

// Fetcher downloads an http or https address, within a size limit.
type Fetcher interface {
	Fetch(ctx context.Context, url string) (data []byte, mime string, err error)
	// FetchFor downloads what a page links, also from this computer when the page is there too.
	FetchFor(ctx context.Context, page, url string) (data []byte, mime string, err error)
}

type Measure interface {
	Measure(ctx context.Context, frame string) (Layout, error)
}

type Layout struct {
	Width, Height int
	// Elements are in document order.
	Elements   []Measured
	Animations []Motion
	Media      []string
}

type Measured struct {
	ID                               string
	Depth                            int
	Tag, Component, Role, Name, Text string
	X, Y, Width, Height              float64
	Hidden                           bool
	Styles                           map[string]Style
	TextStyle                        string
}

type Style struct{ Value, Token string }

type Motion struct {
	ID, Name, Type, Easing      string
	Duration, Delay, Iterations float64
	Properties                  []string
	Keyframes                   []map[string]any
}

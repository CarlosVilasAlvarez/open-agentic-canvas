package httpapi

import (
	"context"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/noting"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/rendering"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

type Design interface {
	Snapshot() *workspace.Snapshot
	// CatchUp takes in the files that were just saved.
	CatchUp(ctx context.Context) error
	At(ctx context.Context, rev int) (*workspace.Snapshot, error)
	Content(ctx context.Context, hash string) ([]byte, error)
	Subscribe(listener func(workspace.Event)) (cancel func())
	ReadFile(ctx context.Context, path string) (workspace.File, bool, error)
}

type Notes interface {
	All() []noting.Note
	Leave(ctx context.Context, left noting.Left) (noting.Note, error)
	Remove(ctx context.Context, id int) error
	// unread counts the open notes that the agent has not read.
	Pending() (open, unread int)
}

type Past interface {
	Looks(ctx context.Context, frameID string) (canvas.Frame, []rendering.Look, error)
	ThumbAt(ctx context.Context, rev int, frameID string, width int) (data []byte, hash string, err error)
}

type Thumbnails interface {
	// Thumb returns a WebP picture and the hash of what it shows.
	Thumb(ctx context.Context, frameID string, width int) (data []byte, hash string, err error)
	Height(doc *workspace.Document) (int, bool)
	// Watch says that someone is looking, so that pictures can be made ahead of time.
	Watch()
	OnHeight(func(frameID string, height int))
}

type Fonts interface {
	// Localize points the links to web fonts of a page at this server.
	Localize(html string) string
	Get(ctx context.Context, name string) (data []byte, contentType string, err error)
}

// id names a flow, a frame or a board.
type Playable interface {
	Playable(id string) (any, error)
}

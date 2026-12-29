package httpapi

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// Design is the live design.
type Design interface {
	Snapshot() *workspace.Snapshot
	// CatchUp takes in the files that were just saved.
	CatchUp(ctx context.Context) error
	// At is the design as it was after a revision, and Content a version of a file by its hash.
	At(ctx context.Context, rev int) (*workspace.Snapshot, error)
	Content(ctx context.Context, hash string) ([]byte, error)
	Subscribe(listener func(workspace.Event)) (cancel func())
	ReadFile(ctx context.Context, path string) (workspace.File, bool, error)
}

// Notes is what the person says on the canvas.
type Notes interface {
	All() []noting.Note
	Leave(ctx context.Context, left noting.Left) (noting.Note, error)
	Remove(ctx context.Context, id int) error
	// Pending counts the open notes, and those of them that the agent has not read.
	Pending() (open, unread int)
}

// Past shows how frames were.
type Past interface {
	Looks(ctx context.Context, frameID string) (canvas.Frame, []rendering.Look, error)
	ThumbAt(ctx context.Context, rev int, frameID string, width int) (data []byte, hash string, err error)
}

// Thumbnails makes the small pictures of the canvas.
type Thumbnails interface {
	// Thumb returns a WebP picture of a frame and the hash of what it shows.
	Thumb(ctx context.Context, frameID string, width int) (data []byte, hash string, err error)
	// Height is the measured height of a document of automatic height, when known.
	Height(doc *workspace.Document) (int, bool)
	// Watch says that someone is looking, so that pictures can be made ahead of time.
	Watch()
	// OnHeight registers who wants to know when a height is measured.
	OnHeight(func(frameID string, height int))
}

// Fonts has the web fonts that boards link.
type Fonts interface {
	Get(ctx context.Context, name string) (data []byte, contentType string, err error)
}

// Playable resolves what the player plays: a flow, a frame or a board.
type Playable interface {
	Playable(id string) (any, error)
}

package rendering

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// Workspace is the design that is rendered.
type Workspace interface {
	Snapshot() *workspace.Snapshot
	// At is the design as it was after a revision.
	At(ctx context.Context, rev int) (*workspace.Snapshot, error)
	Revisions(limit int) []workspace.Revision
	Subscribe(listener func(workspace.Event)) (cancel func())
}

// Shots keeps the pictures that screenshot takes.
type Shots interface {
	// SaveShot saves a picture under a file name and says where, relative to the project.
	SaveShot(ctx context.Context, name string, data []byte) (path string, err error)
}

// Files reads and writes files that the caller names inside the project.
type Files interface {
	ReadProject(ctx context.Context, path string) ([]byte, error)
	SaveProject(ctx context.Context, path string, data []byte) error
}

// Thumbnails keeps thumbnails between runs, by the hash of their document and their width.
type Thumbnails interface {
	// LoadThumb says false when there is none.
	LoadThumb(ctx context.Context, hash string, width int) ([]byte, bool, error)
	SaveThumb(ctx context.Context, hash string, width int, data []byte) error
}

package rendering

import (
	"context"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
)

type Workspace interface {
	Snapshot() *workspace.Snapshot
	At(ctx context.Context, rev int) (*workspace.Snapshot, error)
	Revisions(limit int) []workspace.Revision
	Subscribe(listener func(workspace.Event)) (cancel func())
}

type Shots interface {
	// SaveShot returns the path relative to the project.
	SaveShot(ctx context.Context, name string, data []byte) (path string, err error)
}

type Files interface {
	ReadProject(ctx context.Context, path string) ([]byte, error)
	SaveProject(ctx context.Context, path string, data []byte) error
}

type Thumbnails interface {
	LoadThumb(ctx context.Context, hash string, width int) ([]byte, bool, error)
	SaveThumb(ctx context.Context, hash string, width int, data []byte) error
}

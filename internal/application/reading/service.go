// Package reading answers questions about a design without changing it.
package reading

import (
	"context"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
)

type Workspace interface {
	Snapshot() *workspace.Snapshot
	ReadFile(ctx context.Context, path string) (workspace.File, bool, error)
	Revisions(limit int) []workspace.Revision
	Revision(rev int) (workspace.Revision, error)
	Content(ctx context.Context, hash string) ([]byte, error)
}

// Boxes are keyed by element address.
type Boxes interface {
	Boxes(ctx context.Context, frameID string) (map[string]ports.Rect, error)
}

type Deps struct {
	Workspace Workspace
	Boxes     Boxes
	ViewerURL func() string
	// OpenNotes may be nil.
	OpenNotes func() int
	// Browser may be nil. It returns why nothing can be drawn or checked, or nil.
	Browser func() error
}

type Service struct{ deps Deps }

func New(deps Deps) *Service { return &Service{deps: deps} }

func short(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

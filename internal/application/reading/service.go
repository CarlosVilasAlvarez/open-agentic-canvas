// Package reading answers questions about a design: what there is, how a board is built, its
// source, where something is and what changed.
package reading

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// Workspace is the design that is read.
type Workspace interface {
	Snapshot() *workspace.Snapshot
	ReadFile(ctx context.Context, path string) (workspace.File, bool, error)
	Revisions(limit int) []workspace.Revision
	Revision(rev int) (workspace.Revision, error)
	Content(ctx context.Context, hash string) ([]byte, error)
}

// Boxes says where the shown elements of a frame are, by address.
type Boxes interface {
	Boxes(ctx context.Context, frameID string) (map[string]ports.Rect, error)
}

// Deps are what the service needs.
type Deps struct {
	Workspace Workspace
	Boxes     Boxes
	// ViewerURL is where a person watches the canvas.
	ViewerURL func() string
	// OpenNotes counts what the person has asked for on the canvas; nil when nobody can.
	OpenNotes func() int
	// Browser says why nothing can be drawn or checked, or nothing.
	Browser func() error
}

// Service is the feature.
type Service struct{ deps Deps }

// New returns the service.
func New(deps Deps) *Service { return &Service{deps: deps} }

// short cuts a text to a number of characters.
func short(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit-1]) + "…"
}

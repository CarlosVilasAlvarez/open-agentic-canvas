// Package editing changes the design; every use case makes exactly one commit.
package editing

import (
	"context"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
)

type ProjectFiles interface {
	// path is relative to the project folder.
	ReadProject(ctx context.Context, path string) ([]byte, error)
}

type Deps struct {
	Workspace *workspace.Workspace
	// Project may be nil; only token import from a file needs it.
	Project ProjectFiles
}

type Service struct {
	workspace *workspace.Workspace
	project   ProjectFiles
}

func New(d Deps) *Service {
	return &Service{workspace: d.Workspace, project: d.Project}
}

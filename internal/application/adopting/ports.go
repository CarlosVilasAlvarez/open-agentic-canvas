// Package adopting imports the theme and components of the project that uses the tool.
package adopting

import (
	"context"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
)

type Project interface {
	// Files lists source files relative to the project, without dependencies, build output or design/.
	Files(ctx context.Context) (files []string, truncated bool, err error)
	// path is relative to the project folder.
	ReadProject(ctx context.Context, path string) ([]byte, error)
}

type Deps struct {
	Workspace *workspace.Workspace
	Project   Project
}

type Service struct {
	workspace *workspace.Workspace
	project   Project
}

func New(d Deps) *Service {
	return &Service{workspace: d.Workspace, project: d.Project}
}

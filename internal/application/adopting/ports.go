// Package adopting starts a design from the look of the project that uses the tool: it brings the
// colors, fonts and sizes of its theme as tokens and lists its components.
package adopting

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// Project reads the project that uses the tool, outside design/.
type Project interface {
	// Files lists the source files of the project by their paths inside it, without
	// dependencies, build output or the design folder. It says whether it stopped before the end.
	Files(ctx context.Context) (files []string, truncated bool, err error)
	// ReadProject reads a file by its path inside the project folder.
	ReadProject(ctx context.Context, path string) ([]byte, error)
}

// Deps are what the service needs.
type Deps struct {
	Workspace *workspace.Workspace
	Project   Project
}

// Service holds the use case.
type Service struct {
	workspace *workspace.Workspace
	project   Project
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{workspace: d.Workspace, project: d.Project}
}

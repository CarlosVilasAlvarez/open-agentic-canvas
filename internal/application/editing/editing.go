// Package editing changes the design: it writes and edits files, arranges the canvas, manages
// tokens, renames, copies, deletes and restores. Every use case makes exactly one commit.
package editing

import (
	"context"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// ProjectFiles reads the files of the project that uses the tool, outside design/.
type ProjectFiles interface {
	// ReadProject reads a file by its path inside the project folder.
	ReadProject(ctx context.Context, path string) ([]byte, error)
}

// Deps are what the service needs.
type Deps struct {
	Workspace *workspace.Workspace
	// Project is only needed to import tokens from a file.
	Project ProjectFiles
}

// Service holds the use cases that change the design.
type Service struct {
	workspace *workspace.Workspace
	project   ProjectFiles
}

// New builds the service.
func New(d Deps) *Service {
	return &Service{workspace: d.Workspace, project: d.Project}
}

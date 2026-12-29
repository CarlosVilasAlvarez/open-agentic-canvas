package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

const codeProjectFile = "file.project"

// Every access goes through an os.Root and refuses links, so no path leads outside the project.
type projectFiles struct{ root *os.Root }

func (p projectFiles) ReadProject(_ context.Context, name string) ([]byte, error) {
	name = filepath.Clean(name)
	if p.linked(name) {
		return nil, behindLink(name)
	}
	data, err := p.root.ReadFile(name)
	if err != nil {
		return nil, projectFault("read", name)
	}
	return data, nil
}

func (p projectFiles) SaveProject(_ context.Context, name string, data []byte) error {
	name = filepath.Clean(name)
	if p.linked(name) {
		return behindLink(name)
	}
	err := p.root.MkdirAll(filepath.Dir(name), 0o755)
	if err == nil {
		err = p.root.WriteFile(name, data, 0o644)
	}
	if err != nil {
		return projectFault("write", name)
	}
	return nil
}

func projectFault(verb, name string) error {
	return fault.Newf(fault.Invalid, codeProjectFile, "cannot %s %s in the project", verb, name).
		WithFix("Give a path inside the project folder, relative to it")
}

// The design folder itself may be a link; nothing else on the way to a file may.
func (p projectFiles) linked(name string) bool {
	if inside, ok := strings.CutPrefix(name, config.DesignDir+"/"); ok {
		design, err := p.root.OpenRoot(config.DesignDir)
		if err != nil {
			return true
		}
		// Only looked through: there is nothing to lose when closing fails.
		defer func() { _ = design.Close() }()
		return disk.Linked(design, inside)
	}
	return disk.Linked(p.root, name)
}

func behindLink(name string) error {
	return fault.Newf(fault.Invalid, codeProjectFile, "%s is a link, or behind one", name).
		WithFix("Give the path of the real file")
}

package app

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
)

// maxProjectEntries bounds the listing of a project.
const maxProjectEntries = 20000

// unlisted are the folders of dependencies and build output, besides the hidden ones.
var unlisted = []string{"node_modules", "dist", "build", "out", "coverage", "vendor", "target", "public"}

// Files lists the files of the project. It goes into no link, and says when it stopped early.
func (p projectFiles) Files(ctx context.Context) ([]string, bool, error) {
	var files []string
	seen, truncated := 0, false
	err := fs.WalkDir(p.root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if name == "." {
			return err
		}
		hidden := strings.HasPrefix(entry.Name(), ".")
		switch {
		// A folder that cannot be read has nothing to give.
		case err != nil:
			return fs.SkipDir
		// Only the design folder of the tool: a folder of the project may have its name deeper down.
		case entry.IsDir() && (hidden || name == config.DesignDir || slices.Contains(unlisted, entry.Name())):
			return fs.SkipDir
		case seen >= maxProjectEntries:
			truncated = true
			return fs.SkipAll
		}
		seen++
		if entry.Type().IsRegular() && !hidden {
			files = append(files, name)
		}
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("list the project: %w", err)
	}
	return files, truncated, nil
}

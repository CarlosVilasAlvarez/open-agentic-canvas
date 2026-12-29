package disk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
)

// A project can come from anyone: nothing opened through the result leaves design/.oac,
// and a design that leads out of its project is refused.
func Private(design string) (*os.Root, error) {
	root, err := confined(design)
	if err != nil {
		return nil, err
	}
	opened, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open the design folder: %w", err)
	}
	owned, err := preparePrivate(opened)
	if closed := opened.Close(); closed != nil {
		err = errors.Join(err, closed)
	}
	return owned, err
}

func confined(design string) (string, error) {
	if err := os.MkdirAll(design, 0o777); err != nil {
		return "", fmt.Errorf("create the design folder: %w", err)
	}
	resolved, err := resolve(design)
	if err != nil {
		return "", err
	}
	project, err := resolve(filepath.Dir(design))
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(resolved, strings.TrimSuffix(project, string(filepath.Separator))+string(filepath.Separator)) {
		return "", fault.New(fault.Invalid, "file.design", "design is a link that leads out of the project",
			"Make design a folder of the project")
	}
	return resolved, nil
}

func resolve(path string) (string, error) {
	followed, err := filepath.EvalSymlinks(path)
	if err == nil {
		followed, err = filepath.Abs(followed)
	}
	if err != nil {
		return "", fmt.Errorf("find the design folder: %w", err)
	}
	return followed, nil
}

func preparePrivate(design *os.Root) (*os.Root, error) {
	if err := design.Mkdir(config.PrivateDir, 0o777); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("create %s: %w", config.PrivateDir, err)
	}
	info, err := design.Lstat(config.PrivateDir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", config.PrivateDir, err)
	}
	if !info.IsDir() {
		return nil, invalidPath(config.PrivateDir, "is not a folder", "remove it from the design folder")
	}
	owned, err := design.OpenRoot(config.PrivateDir)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", config.PrivateDir, err)
	}
	if _, err := owned.Lstat(".gitignore"); errors.Is(err, fs.ErrNotExist) {
		if err := owned.WriteFile(".gitignore", []byte("*\n"), 0o666); err != nil {
			return nil, errors.Join(fmt.Errorf("write %s/.gitignore: %w", config.PrivateDir, err), owned.Close())
		}
	}
	return owned, nil
}

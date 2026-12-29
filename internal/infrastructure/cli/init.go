package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
)

const starterTokens = `{
  "color": { "ink": "#17191e", "paper": "#ffffff", "muted": "#5c6170", "accent": "#2456e6" },
  "space": { "1": "4px", "2": "8px", "3": "12px", "4": "16px", "6": "24px", "8": "32px" },
  "radius": { "control": "8px", "card": "14px" },
  "font": { "ui": "system-ui, sans-serif" },
  "text": {
    "title": { "font": "{font.ui}", "size": "28px", "weight": 700, "line": 1.2 },
    "body": { "font": "{font.ui}", "size": "16px", "weight": 400, "line": 1.5 }
  }
}
`

// initialise creates design/ with a starter canvas and tokens, leaving what exists as it is.
func initialise(root string) (created []string, err error) {
	if err := prepare(root); err != nil {
		return nil, err
	}
	start := &canvas.Canvas{Title: filepath.Base(root), Pages: []canvas.Page{{ID: "main", Title: "Main"}}}
	files := []struct {
		name string
		data []byte
	}{{workspace.CanvasFile, start.Encode()}, {workspace.TokensFile, []byte(starterTokens)}}
	for _, file := range files {
		path := filepath.Join(root, config.DesignDir, file.name)
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			created = append(created, config.DesignDir+"/"+file.name)
		}
		if err := writeMissing(path, file.data); err != nil {
			return nil, err
		}
	}
	return created, nil
}

// prepare makes design/.oac, which keeps itself out of git.
func prepare(root string) error {
	dir, err := owned(root)
	if err != nil {
		return err
	}
	return dir.Close()
}

// writeMissing creates a file and never replaces one.
func writeMissing(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Base(path), err)
	}
	_, err = file.Write(data)
	if err = errors.Join(err, file.Close()); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}
	return nil
}

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
)

const codeProjectFile = "file.project"

// projectFiles reads and writes the files the features keep in the project. Every access goes
// through an os.Root, so neither a path nor a link leads outside the project.
type projectFiles struct{ root *os.Root }

// Where pictures and web fonts are kept, inside the project.
const (
	shots  = config.DesignDir + "/.oac/shots"
	thumbs = config.DesignDir + "/.oac/thumbs"
	fonts  = config.DesignDir + "/.oac/fonts"
	// notes are not design files: undoing a change must not take back what the person said.
	notes = config.DesignDir + "/.oac/notes.json"
)

// ReadProject reads a file by its path inside the project.
func (p projectFiles) ReadProject(_ context.Context, name string) ([]byte, error) {
	data, err := p.root.ReadFile(filepath.Clean(name))
	if err != nil {
		return nil, projectFault("read", name)
	}
	return data, nil
}

// SaveProject writes a file the caller named.
func (p projectFiles) SaveProject(_ context.Context, name string, data []byte) error {
	name = filepath.Clean(name)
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

// SaveShot keeps a picture and says where.
func (p projectFiles) SaveShot(ctx context.Context, name string, data []byte) (string, error) {
	saved := path.Join(shots, path.Base(name))
	return saved, p.SaveProject(ctx, saved, data)
}

func thumbName(hash string, width int) string {
	return path.Join(thumbs, fmt.Sprintf("%s-%d.webp", hash, width))
}

// LoadThumb says false when the thumbnail was never made.
func (p projectFiles) LoadThumb(_ context.Context, hash string, width int) ([]byte, bool, error) {
	return p.kept(thumbName(hash, width))
}

// LoadFont says false when the font was never downloaded.
func (p projectFiles) LoadFont(_ context.Context, name string) ([]byte, bool, error) {
	return p.kept(path.Join(fonts, name))
}

// SaveFont keeps a font for the next run.
func (p projectFiles) SaveFont(ctx context.Context, name string, data []byte) error {
	return p.SaveProject(ctx, path.Join(fonts, name), data)
}

// kept reads a file that may not be there.
func (p projectFiles) kept(name string) ([]byte, bool, error) {
	data, err := p.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read a kept file: %w", err)
	}
	return data, true, nil
}

// SaveThumb keeps a thumbnail for the next run.
func (p projectFiles) SaveThumb(ctx context.Context, hash string, width int, data []byte) error {
	return p.SaveProject(ctx, thumbName(hash, width), data)
}

// LoadNotes reads the notes of the person. A file that cannot be understood is set aside, not lost.
func (p projectFiles) LoadNotes(context.Context) ([]noting.Note, error) {
	data, there, err := p.kept(notes)
	if err != nil || !there {
		return nil, err
	}
	var kept []noting.Note
	if json.Unmarshal(data, &kept) == nil {
		return kept, nil
	}
	if err := p.root.Rename(notes, fmt.Sprintf("%s.damaged-%d", notes, time.Now().UnixNano())); err != nil {
		return nil, fmt.Errorf("set the damaged notes aside: %w", err)
	}
	return nil, nil
}

// SaveNotes replaces the notes all at once.
func (p projectFiles) SaveNotes(ctx context.Context, kept []noting.Note) error {
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the notes: %w", err)
	}
	if err := p.SaveProject(ctx, notes+".new", data); err != nil {
		return err
	}
	if err := p.root.Rename(notes+".new", notes); err != nil {
		return fmt.Errorf("save the notes: %w", err)
	}
	return nil
}

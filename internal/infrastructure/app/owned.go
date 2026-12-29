package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/noting"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/config"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

// ownFiles is rooted at design/.oac.
type ownFiles struct{ root *os.Root }

const (
	shots  = "shots"
	thumbs = "thumbs"
	fonts  = "fonts"
	// Notes are not design files: undo must not take back what the person said.
	notes = "notes.json"
)

// Bytes kept for thumbnails, and again for fonts.
const mostKept = 200 << 20

func (o ownFiles) tidy() error {
	return errors.Join(o.trim(thumbs, mostKept), o.trim(fonts, mostKept))
}

func (o ownFiles) trim(dir string, limit int64) error {
	entries, err := fs.ReadDir(o.root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("list %s: %w", dir, err)
	}
	var files []fs.FileInfo
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			files = append(files, info)
		}
	}
	slices.SortFunc(files, func(a, b fs.FileInfo) int {
		return cmp.Or(b.ModTime().Compare(a.ModTime()), cmp.Compare(a.Name(), b.Name()))
	})
	var failed error
	for _, file := range files {
		if limit -= file.Size(); limit < 0 {
			// Another download may be making room too.
			if err := o.root.Remove(path.Join(dir, file.Name())); !errors.Is(err, fs.ErrNotExist) {
				failed = errors.Join(failed, err)
			}
		}
	}
	return failed
}

func (o ownFiles) SaveShot(_ context.Context, name string, data []byte) (string, error) {
	saved := path.Join(shots, path.Base(name))
	return path.Join(config.DesignDir, config.PrivateDir, saved), o.save(saved, data)
}

func thumbName(hash string, width int) string {
	return path.Join(thumbs, fmt.Sprintf("%s-%d.webp", hash, width))
}

func (o ownFiles) LoadThumb(_ context.Context, hash string, width int) ([]byte, bool, error) {
	return o.kept(thumbName(hash, width))
}

func (o ownFiles) LoadFont(_ context.Context, name string) ([]byte, bool, error) {
	return o.kept(path.Join(fonts, name))
}

func (o ownFiles) SaveFont(_ context.Context, name string, data []byte) error {
	return errors.Join(o.save(path.Join(fonts, name), data), o.trim(fonts, mostKept))
}

// A link counts as missing: the project may have arrived with it.
func (o ownFiles) kept(name string) ([]byte, bool, error) {
	if disk.Linked(o.root, name) {
		return nil, false, nil
	}
	data, err := o.root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read a kept file: %w", err)
	}
	return data, true, nil
}

func (o ownFiles) SaveThumb(_ context.Context, hash string, width int, data []byte) error {
	return o.save(thumbName(hash, width), data)
}

func (o ownFiles) LoadNotes(context.Context) ([]noting.Note, error) {
	data, there, err := o.kept(notes)
	if err != nil || !there {
		return nil, err
	}
	var kept []noting.Note
	if json.Unmarshal(data, &kept) == nil {
		return kept, nil
	}
	if err := o.root.Rename(notes, fmt.Sprintf("%s.damaged-%d", notes, time.Now().UnixNano())); err != nil {
		return nil, fmt.Errorf("set the damaged notes aside: %w", err)
	}
	return nil, nil
}

func (o ownFiles) SaveNotes(_ context.Context, kept []noting.Note) error {
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the notes: %w", err)
	}
	return o.save(notes, data)
}

// Write then rename: half a file would be taken for good in the next run.
func (o ownFiles) save(name string, data []byte) error {
	dir, fresh := path.Dir(name), name+".new"
	if disk.Linked(o.root, dir) {
		return fmt.Errorf("save %s: its folder is a link", name)
	}
	if err := o.root.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("save %s: %w", name, err)
	}
	// What is there may be a link, or left behind by a run that was killed.
	if err := o.root.Remove(fresh); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("save %s: %w", name, err)
	}
	err := o.root.WriteFile(fresh, data, 0o644)
	if err == nil {
		err = o.root.Rename(fresh, name)
	}
	if err != nil {
		return errors.Join(fmt.Errorf("save %s: %w", name, err), o.root.Remove(fresh))
	}
	return nil
}

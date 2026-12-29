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

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/config"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
)

// ownFiles keeps what is the tool's own: pictures, web fonts and notes. Its root is design/.oac.
type ownFiles struct{ root *os.Root }

const (
	shots  = "shots"
	thumbs = "thumbs"
	fonts  = "fonts"
	// notes are not design files: undoing a change must not take back what the person said.
	notes = "notes.json"
)

// mostKept is how much the pictures, or the fonts, of past runs may take on disk.
const mostKept = 200 << 20

// tidy deletes the oldest pictures and fonts past the limit: every look of a frame leaves a picture.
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
			failed = errors.Join(failed, o.root.Remove(path.Join(dir, file.Name())))
		}
	}
	return failed
}

// SaveShot keeps a picture and says where.
func (o ownFiles) SaveShot(_ context.Context, name string, data []byte) (string, error) {
	saved := path.Join(shots, path.Base(name))
	return path.Join(config.DesignDir, ".oac", saved), o.save(saved, data)
}

func thumbName(hash string, width int) string {
	return path.Join(thumbs, fmt.Sprintf("%s-%d.webp", hash, width))
}

// LoadThumb says false when the thumbnail was never made.
func (o ownFiles) LoadThumb(_ context.Context, hash string, width int) ([]byte, bool, error) {
	return o.kept(thumbName(hash, width))
}

// LoadFont says false when the font was never downloaded.
func (o ownFiles) LoadFont(_ context.Context, name string) ([]byte, bool, error) {
	return o.kept(path.Join(fonts, name))
}

// SaveFont keeps a font for the next run.
func (o ownFiles) SaveFont(_ context.Context, name string, data []byte) error {
	return o.save(path.Join(fonts, name), data)
}

// kept reads a file that may not be there. A link counts as nothing: the project may have come with it.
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

// SaveThumb keeps a thumbnail for the next run.
func (o ownFiles) SaveThumb(_ context.Context, hash string, width int, data []byte) error {
	return o.save(thumbName(hash, width), data)
}

// LoadNotes reads the notes of the person. A file that cannot be understood is set aside, not lost.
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

// SaveNotes replaces the notes all at once.
func (o ownFiles) SaveNotes(_ context.Context, kept []noting.Note) error {
	data, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the notes: %w", err)
	}
	return o.save(notes, data)
}

// save replaces a file all at once: half of one would be taken for good in the next run.
func (o ownFiles) save(name string, data []byte) error {
	dir, fresh := path.Dir(name), name+".new"
	if disk.Linked(o.root, dir) {
		return fmt.Errorf("save %s: its folder is a link", name)
	}
	if err := o.root.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("save %s: %w", name, err)
	}
	// What is there under that name may be a link, or left behind by a run that was killed.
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

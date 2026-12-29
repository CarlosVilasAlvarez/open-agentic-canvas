package disk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// walk visits the design files and folders at and under start, which may be gone. Links are not
// followed, and what is not part of the design is left out. It returns the folders, ending in /,
// that may not be listed.
func (f *Folder) walk(start string, visit func(name string, info fs.FileInfo) error) (locked []string, err error) {
	info, err := f.root.Lstat(start)
	switch {
	case absent(err) || err == nil && !info.IsDir() && !info.Mode().IsRegular():
		return nil, nil
	case errors.Is(err, fs.ErrPermission):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", start, err)
	}
	return locked, fs.WalkDir(f.root.FS(), start, func(name string, entry fs.DirEntry, err error) error {
		switch {
		case absent(err):
			return nil
		case errors.Is(err, fs.ErrPermission):
			locked = append(locked, name+"/")
			return fs.SkipDir
		case err != nil:
			return fmt.Errorf("read %s: %w", name, err)
		}
		return visitEntry(name, entry, visit)
	})
}

func visitEntry(name string, entry fs.DirEntry, visit func(string, fs.FileInfo) error) error {
	if name != "." && hidden(entry.Name()) {
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	}
	if !entry.IsDir() && (!entry.Type().IsRegular() || backup(name)) {
		return nil
	}
	info, err := entry.Info()
	if absent(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	if !info.IsDir() && info.Size() > largest {
		return nil
	}
	return visit(name, info)
}

// Load implements workspace.Disk.
func (f *Folder) Load(ctx context.Context) ([]workspace.File, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	var files []workspace.File
	loaded := map[string]stamp{}
	locked, err := f.walk(".", func(name string, info fs.FileInfo) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		seen := stampOf(info)
		file, err := f.load(name, seen)
		if absent(err) {
			return nil
		}
		if err != nil {
			file = workspace.File{Path: name, Unreadable: true}
		}
		if file.Data == nil && !file.Unreadable {
			seen.hash = file.Hash
		}
		loaded[name] = seen
		files = append(files, file)
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, dir := range locked {
		files = append(files, workspace.File{Path: dir, Unreadable: true})
	}
	f.loaded = loaded
	return files, nil
}

// load reads a design file, or only identifies it when it is an asset.
func (f *Folder) load(name string, seen stamp) (workspace.File, error) {
	if !strings.HasPrefix(name, workspace.AssetsDir) {
		return f.whole(name)
	}
	if before, ok := f.loaded[name]; ok && before.hash != "" && before.same(seen) {
		return workspace.File{Path: name, Hash: before.hash, Size: seen.size}, nil
	}
	opened, err := f.root.Open(name)
	if err != nil {
		return workspace.File{}, err
	}
	hash, size, err := digest(opened)
	if closed := opened.Close(); err == nil {
		err = closed
	}
	return workspace.File{Path: name, Hash: hash, Size: size}, err
}

// digest is workspace.Hash of what a reader gives, without holding it in memory.
func digest(content io.Reader) (string, int64, error) {
	sum := sha256.New()
	size, err := io.Copy(sum, content)
	return hex.EncodeToString(sum.Sum(nil)[:16]), size, err
}

func (f *Folder) whole(name string) (workspace.File, error) {
	data, err := f.root.ReadFile(name)
	if err != nil {
		return workspace.File{}, err
	}
	// Nil Data means an asset that was not read.
	if data == nil {
		data = []byte{}
	}
	return workspace.File{Path: name, Data: data, Hash: workspace.Hash(data), Size: int64(len(data))}, nil
}

// Read implements workspace.Disk. Links and what Load leaves out count as no file.
func (f *Folder) Read(_ context.Context, name string) (workspace.File, bool, error) {
	if err := f.check(name); err != nil {
		return workspace.File{}, false, err
	}
	info, err := f.root.Lstat(name)
	if absent(err) || err == nil && (!info.Mode().IsRegular() || info.Size() > largest || backup(name)) {
		return workspace.File{}, false, nil
	}
	var file workspace.File
	if err == nil {
		file, err = f.whole(name)
	}
	switch {
	case absent(err):
		return workspace.File{}, false, nil
	case err != nil:
		// There and not to be had, whatever the reason: the caller decides what that stops.
		return workspace.File{Path: name, Unreadable: true}, true, nil
	}
	return file, true, nil
}

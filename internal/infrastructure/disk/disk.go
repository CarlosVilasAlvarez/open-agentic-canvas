// Package disk keeps the design of one project on the filesystem: files, watcher and history.
package disk

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

const (
	private = ".oac"
	// Bigger files are not design assets and would be copied into the history on every change.
	largest = 50 << 20
)

type Folder struct {
	path  string
	root  *os.Root
	owned *os.Root
	// Gets what was repaired unasked. May be nil.
	Report func(error)

	mutex  sync.Mutex
	loaded map[string]stamp
	// nil until Changed is first called.
	latest map[string]stamp
}

type stamp struct {
	size     int64
	modified int64
	// Only known for assets.
	hash string
}

func stampOf(info fs.FileInfo) stamp {
	return stamp{size: info.Size(), modified: info.ModTime().UnixNano()}
}

func (s stamp) same(other stamp) bool { return s.size == other.size && s.modified == other.modified }

func Open(root string) (*Folder, error) {
	absolute, err := confined(root)
	if err != nil {
		return nil, err
	}
	opened, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, fmt.Errorf("open the design folder: %w", err)
	}
	owned, err := preparePrivate(opened)
	if err != nil {
		return nil, errors.Join(err, opened.Close())
	}
	return &Folder{path: absolute, root: opened, owned: owned}, nil
}

func (f *Folder) Gone() bool {
	now, err := os.Stat(f.path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	held, err := f.root.Stat(".")
	return err == nil && !os.SameFile(now, held)
}

func (f *Folder) Private(name string) string { return filepath.Join(f.path, private, name) }

func (f *Folder) Journal() *Journal {
	return &Journal{root: f.owned, report: func(err error) {
		if f.Report != nil {
			f.Report(err)
		}
	}}
}

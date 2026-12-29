// Package disk keeps the design of one project on the real filesystem: its files, the watcher that
// notices what others change in them and the history.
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
	// largest is the biggest file the design takes: more than that is not a design asset and
	// would be copied into the history on every change.
	largest = 50 << 20
)

// Folder is the design/ directory. It implements workspace.Disk.
type Folder struct {
	path string
	// root confines every access to the folder, whatever symlinks appear in it.
	root *os.Root
	// owned confines what the tool keeps for itself to the private folder.
	owned *os.Root
	// Report is told what was set right without being asked; nil when nobody listens.
	Report func(error)

	mutex sync.Mutex
	// loaded is what the last Load saw. It saves hashing assets again and tells Watch what
	// changed before it started.
	loaded map[string]stamp
	// latest is what Changed saw last, nil when it was never called.
	latest map[string]stamp
}

// stamp tells whether a file is still the one that was seen.
type stamp struct {
	size     int64
	modified int64
	// hash is only known for assets.
	hash string
}

func stampOf(info fs.FileInfo) stamp {
	return stamp{size: info.Size(), modified: info.ModTime().UnixNano()}
}

func (s stamp) same(other stamp) bool { return s.size == other.size && s.modified == other.modified }

// Open returns the design folder at root, creating it and its private folder when missing.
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

// Gone says that the folder is no longer where it was opened: deleted or moved away.
func (f *Folder) Gone() bool {
	now, err := os.Stat(f.path)
	if err != nil {
		return errors.Is(err, fs.ErrNotExist)
	}
	held, err := f.root.Stat(".")
	return err == nil && !os.SameFile(now, held)
}

// Private returns the absolute path of a file for the tool's own use, such as a cache.
func (f *Folder) Private(name string) string { return filepath.Join(f.path, private, name) }

// Journal returns the history kept in the folder.
func (f *Folder) Journal() *Journal {
	return &Journal{root: f.owned, report: func(err error) {
		if f.Report != nil {
			f.Report(err)
		}
	}}
}

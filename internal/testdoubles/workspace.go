// Package testdoubles has hand-written stand-ins for the ports, used by tests only.
package testdoubles

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// Disk is a design folder in memory.
type Disk struct {
	mutex sync.Mutex
	files map[string][]byte
	// touched are the files put since Changed was last called.
	touched []string
	// unreadable are the files that are there and cannot be read.
	unreadable map[string]bool
	// Notices receives the paths that the test says were changed by others.
	Notices chan []string
}

// NewDisk returns a folder with these files.
func NewDisk(files map[string]string) *Disk {
	d := &Disk{files: map[string][]byte{}, unreadable: map[string]bool{}, Notices: make(chan []string)}
	for path, text := range files {
		d.files[path] = []byte(text)
	}
	return d
}

// Put changes a file as another program would. A nil text deletes it.
func (d *Disk) Put(path string, data []byte) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.touched = append(d.touched, path)
	if data == nil {
		delete(d.files, path)
		return
	}
	d.files[path] = data
}

// Lock makes a file unreadable, or readable again, as a change of permissions would.
func (d *Disk) Lock(path string, locked bool) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.touched = append(d.touched, path)
	d.unreadable[path] = locked
}

// Text returns the content of a file, empty when there is none.
func (d *Disk) Text(path string) string {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return string(d.files[path])
}

// Load implements workspace.Disk.
func (d *Disk) Load(ctx context.Context) ([]workspace.File, error) {
	d.mutex.Lock()
	paths := slices.Sorted(maps.Keys(d.files))
	d.mutex.Unlock()
	var files []workspace.File
	for _, path := range paths {
		file, _, _ := d.Read(ctx, path)
		if strings.HasPrefix(path, workspace.AssetsDir) && !file.Unreadable {
			file.Data = nil
		}
		files = append(files, file)
	}
	return files, nil
}

// Read implements workspace.Disk.
func (d *Disk) Read(_ context.Context, path string) (workspace.File, bool, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	data, ok := d.files[path]
	if d.unreadable[path] {
		return workspace.File{Path: path, Unreadable: true}, true, nil
	}
	if !ok {
		return workspace.File{}, false, nil
	}
	return workspace.File{Path: path, Data: data, Hash: workspace.Hash(data), Size: int64(len(data))}, true, nil
}

// Write implements workspace.Disk.
func (d *Disk) Write(_ context.Context, changes []workspace.Change) error {
	for _, change := range changes {
		d.Put(change.Path, change.Data)
	}
	return nil
}

// Changed implements workspace.Disk.
func (d *Disk) Changed(context.Context) ([]string, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	touched := d.touched
	d.touched = nil
	return touched, nil
}

// Watch implements workspace.Disk with what the test sends to Notices.
func (d *Disk) Watch(ctx context.Context, changed func([]string)) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case paths := <-d.Notices:
			changed(paths)
		}
	}
}

// Journal is a history in memory.
type Journal struct {
	// Failure, when set, is what Append answers, as a full disk would.
	Failure   error
	revisions []workspace.Revision
	contents  map[string][]byte
}

// Revisions implements workspace.Journal.
func (j *Journal) Revisions(context.Context) ([]workspace.Revision, error) {
	return slices.Clone(j.revisions), nil
}

// Append implements workspace.Journal.
func (j *Journal) Append(_ context.Context, revision workspace.Revision, contents [][]byte) error {
	if j.Failure != nil {
		return j.Failure
	}
	if j.contents == nil {
		j.contents = map[string][]byte{}
	}
	for _, data := range contents {
		j.contents[workspace.Hash(data)] = data
	}
	j.revisions = append(j.revisions, revision)
	return nil
}

// Content implements workspace.Journal.
func (j *Journal) Content(_ context.Context, hash string) ([]byte, error) {
	return j.contents[hash], nil
}

// Clock always tells the same time.
type Clock struct{ Time time.Time }

// Now returns the time.
func (c Clock) Now() time.Time { return c.Time }

// Open returns a workspace over a folder in memory with these files.
func Open(files map[string]string) (*workspace.Workspace, *Disk, error) {
	disk := NewDisk(files)
	w, err := workspace.Open(context.Background(), workspace.Deps{Disk: disk, Journal: &Journal{}, Clock: Clock{}})
	return w, disk, err
}

// Package testdoubles has hand-written stand-ins for the ports, used by tests only.
package testdoubles

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
)

type Disk struct {
	mutex      sync.Mutex
	files      map[string][]byte
	touched    []string
	unreadable map[string]bool
	// The test sends here the paths that others changed.
	Notices chan []string
}

func NewDisk(files map[string]string) *Disk {
	d := &Disk{files: map[string][]byte{}, unreadable: map[string]bool{}, Notices: make(chan []string)}
	for path, text := range files {
		d.files[path] = []byte(text)
	}
	return d
}

// A nil data deletes the file.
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

// Lock makes a file unreadable, as a change of permissions would.
func (d *Disk) Lock(path string, locked bool) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.touched = append(d.touched, path)
	d.unreadable[path] = locked
}

func (d *Disk) Text(path string) string {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	return string(d.files[path])
}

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

func (d *Disk) Write(_ context.Context, changes []workspace.Change) error {
	for _, change := range changes {
		d.Put(change.Path, change.Data)
	}
	return nil
}

func (d *Disk) Changed(context.Context) ([]string, error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	touched := d.touched
	d.touched = nil
	return touched, nil
}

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

type Journal struct {
	// Returned by Append, as a full disk would.
	Failure   error
	revisions []workspace.Revision
	contents  map[string][]byte
}

func (j *Journal) Revisions(context.Context) ([]workspace.Revision, error) {
	return slices.Clone(j.revisions), nil
}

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

func (j *Journal) Content(_ context.Context, hash string) ([]byte, error) {
	return j.contents[hash], nil
}

type Clock struct{ Time time.Time }

func (c Clock) Now() time.Time { return c.Time }

func Open(files map[string]string) (*workspace.Workspace, *Disk, error) {
	disk := NewDisk(files)
	w, err := workspace.Open(context.Background(), workspace.Deps{Disk: disk, Journal: &Journal{}, Clock: Clock{}})
	return w, disk, err
}

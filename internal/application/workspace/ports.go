// Package workspace keeps the design of one project in memory: a snapshot to read, commits that
// change it, its history and the events that tell others.
package workspace

import (
	"context"
	"time"
)

// Disk is the design folder. Paths are relative to it, with forward slashes.
type Disk interface {
	// Load reads every design file. Files under assets/ come without Data.
	Load(ctx context.Context) ([]File, error)
	// Read reads one file whole, assets included. It says false when there is none.
	Read(ctx context.Context, path string) (File, bool, error)
	// Write creates, replaces and deletes files. Each one changes at once or not at all.
	Write(ctx context.Context, changes []Change) error
	// Changed lists the paths that may have changed since the last call, or since Load.
	Changed(ctx context.Context) ([]string, error)
	// Watch reports the paths that may have changed until the context ends.
	Watch(ctx context.Context, changed func(paths []string)) error
}

// Journal keeps the revisions and every version of every file.
type Journal interface {
	// Revisions returns all revisions, oldest first.
	Revisions(ctx context.Context) ([]Revision, error)
	// Append adds a revision after keeping the contents it refers to.
	Append(ctx context.Context, revision Revision, contents [][]byte) error
	// Content returns a version of a file by its hash.
	Content(ctx context.Context, hash string) ([]byte, error)
}

// Clock tells the time.
type Clock interface{ Now() time.Time }

// File is one design file.
type File struct {
	Path string
	// Data is nil for an asset that was not read.
	Data []byte
	Hash string
	Size int64
	// Unreadable says that the file is there and its content cannot be had. A path that ends in /
	// is a folder whose files cannot be listed.
	Unreadable bool
}

// Change creates or replaces a file, or deletes it when Data is nil.
type Change struct {
	Path string
	Data []byte
}

// Revision is one step of the history.
type Revision struct {
	Rev     int       `json:"rev"`
	Time    time.Time `json:"time"`
	Action  string    `json:"action"`
	Summary string    `json:"summary"`
	// Restored is the revision whose state this one brought back, 0 for a change of its own.
	Restored int          `json:"restored,omitempty"`
	Files    []FileChange `json:"files"`
}

// FileChange is what a revision did to a file. An empty hash means there was no file.
type FileChange struct {
	Path   string `json:"path"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

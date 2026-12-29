// Package workspace keeps the design of one project in memory, with its commits, history and events.
package workspace

import (
	"context"
	"time"
)

// Disk is the design folder. Paths are relative to it, with forward slashes.
type Disk interface {
	// Files under assets/ come without Data.
	Load(ctx context.Context) ([]File, error)
	Read(ctx context.Context, path string) (File, bool, error)
	// Write is atomic for each file, not across files.
	Write(ctx context.Context, changes []Change) error
	// Changed lists the paths that may have changed since the last call, or since Load.
	Changed(ctx context.Context) ([]string, error)
	Watch(ctx context.Context, changed func(paths []string)) error
}

type Journal interface {
	// Oldest first.
	Revisions(ctx context.Context) ([]Revision, error)
	// Append must store the contents before the revision that refers to them.
	Append(ctx context.Context, revision Revision, contents [][]byte) error
	Content(ctx context.Context, hash string) ([]byte, error)
}

type Clock interface{ Now() time.Time }

type File struct {
	Path string
	// Data is nil for an asset that was not read.
	Data []byte
	Hash string
	Size int64
	// Unreadable: the file exists but cannot be read. A path ending in / is a folder that cannot be listed.
	Unreadable bool
}

// A Change with nil Data deletes the file.
type Change struct {
	Path string
	Data []byte
}

type Revision struct {
	Rev     int       `json:"rev"`
	Time    time.Time `json:"time"`
	Action  string    `json:"action"`
	Summary string    `json:"summary"`
	// Restored is the revision whose state this one brought back, 0 if none.
	Restored int          `json:"restored,omitempty"`
	Files    []FileChange `json:"files"`
}

// An empty hash means there was no file.
type FileChange struct {
	Path   string `json:"path"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

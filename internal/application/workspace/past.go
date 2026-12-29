package workspace

import (
	"context"
	"fmt"
	"strings"
)

// At returns the whole design as it was after a revision.
func (w *Workspace) At(ctx context.Context, rev int) (*Snapshot, error) {
	now := w.Snapshot()
	if rev == now.Rev {
		return now, nil
	}
	if _, err := w.Revision(rev); err != nil {
		return nil, err
	}
	w.writing.Lock()
	state := w.stateAt(rev)
	w.writing.Unlock()
	// Reading the past makes no revision, which is when room is otherwise made.
	now.memo.age()
	files := make(map[string]File, len(state))
	for path, hash := range state {
		file, err := w.version(ctx, now, path, hash)
		if err != nil {
			return nil, err
		}
		files[path] = file
	}
	return newSnapshot(rev, files, now.memo), nil
}

// version is a file with the content of a hash. Assets come without theirs, as in the live design.
func (w *Workspace) version(ctx context.Context, now *Snapshot, path, hash string) (File, error) {
	if file := now.files[path]; file.Hash == hash {
		return file, nil
	}
	if strings.HasPrefix(path, AssetsDir) {
		return File{Path: path, Hash: hash}, nil
	}
	data, err := remember(now.memo, "content@"+hash, func() ([]byte, error) { return w.Content(ctx, hash) })
	if err != nil {
		return File{}, fmt.Errorf("read a version of %s: %w", path, err)
	}
	return File{Path: path, Data: data, Hash: hash, Size: int64(len(data))}, nil
}

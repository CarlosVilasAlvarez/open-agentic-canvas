package workspace

import (
	"context"
	"fmt"
	"maps"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

func (w *Workspace) lastRev() int {
	if len(w.revisions) == 0 {
		return 0
	}
	return w.revisions[len(w.revisions)-1].Rev
}

// Revisions returns the latest revisions, newest first.
func (w *Workspace) Revisions(limit int) []Revision {
	w.writing.Lock()
	defer w.writing.Unlock()
	from := max(0, len(w.revisions)-limit)
	latest := slices.Clone(w.revisions[from:])
	slices.Reverse(latest)
	return latest
}

// Revision returns one revision.
func (w *Workspace) Revision(rev int) (Revision, error) {
	w.writing.Lock()
	defer w.writing.Unlock()
	for _, revision := range w.revisions {
		if revision.Rev == rev {
			return revision, nil
		}
	}
	return Revision{}, fault.Newf(fault.NotFound, "history.missing", "there is no revision %d", rev).
		WithFix("Revisions go from 1 to %d", w.lastRev())
}

// Content returns a version of a file by its hash, empty for no file.
func (w *Workspace) Content(ctx context.Context, hash string) ([]byte, error) {
	if hash == "" {
		return nil, nil
	}
	data, err := w.journal.Content(ctx, hash)
	if data == nil {
		data = []byte{}
	}
	return data, err
}

// stateAt returns the hash of every file at a revision.
func (w *Workspace) stateAt(rev int) map[string]string {
	state := map[string]string{}
	for _, revision := range w.revisions {
		if revision.Rev > rev {
			break
		}
		for _, change := range revision.Files {
			if change.After == "" {
				delete(state, change.Path)
			} else {
				state[change.Path] = change.After
			}
		}
	}
	return state
}

// origin follows restores back to the revision whose state the design has now.
func (w *Workspace) origin() int {
	for i := len(w.revisions) - 1; i >= 0; i-- {
		revision := w.revisions[i]
		if revision.Restored == 0 {
			return revision.Rev
		}
		if revision.Restored < revision.Rev {
			i = slices.IndexFunc(w.revisions, func(r Revision) bool { return r.Rev == revision.Restored }) + 1
		}
	}
	return 0
}

// Undo brings back the state before the last change that was not undone yet.
func (w *Workspace) Undo(ctx context.Context) (Result, error) {
	w.writing.Lock()
	target := w.origin() - 1
	w.writing.Unlock()
	if target < 1 {
		return Result{}, fault.New(fault.Conflict, "history.nothing_to_undo", "there is nothing to undo", "")
	}
	return w.Restore(ctx, target, nil)
}

// Restore brings the design, or only some files, back to how they were at a revision. It is a new
// revision, so it can be undone too.
func (w *Workspace) Restore(ctx context.Context, rev int, paths []string) (Result, error) {
	if _, err := w.Revision(rev); err != nil {
		return Result{}, err
	}
	w.writing.Lock()
	target := w.stateAt(rev)
	w.writing.Unlock()
	restored := 0
	if len(paths) == 0 {
		restored = rev
		paths = slices.Sorted(maps.Keys(target))
		paths = append(paths, w.Snapshot().addedSince(target)...)
	}
	changes, err := w.changesTo(ctx, target, paths)
	if err != nil {
		return Result{}, err
	}
	summary := fmt.Sprintf("back to revision %d", rev)
	return w.Commit(ctx, Commit{Action: "restore", Summary: summary, Changes: changes, restored: restored, trusted: true})
}

func (s *Snapshot) addedSince(state map[string]string) []string {
	var added []string
	for path := range s.files {
		if _, ok := state[path]; !ok {
			added = append(added, path)
		}
	}
	return added
}

// changesTo returns what gives the paths the contents they have in a state.
func (w *Workspace) changesTo(ctx context.Context, state map[string]string, paths []string) ([]Change, error) {
	now := w.Snapshot()
	var changes []Change
	for _, path := range paths {
		hash := state[path]
		file, exists := now.File(path)
		if hash == "" && !exists {
			return nil, missingFile(path)
		}
		if hash == file.Hash {
			continue
		}
		data, err := w.Content(ctx, hash)
		if err != nil {
			return nil, fmt.Errorf("read a version of %s: %w", path, err)
		}
		changes = append(changes, Change{Path: path, Data: data})
	}
	return changes, nil
}

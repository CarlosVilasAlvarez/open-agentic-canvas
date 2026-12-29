package disk

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

// Each file changes atomically; if one cannot, those already changed are put back.
func (f *Folder) Write(_ context.Context, changes []workspace.Change) error {
	for _, change := range changes {
		if err := f.accept(change); err != nil {
			return err
		}
	}
	var done []workspace.Change
	for _, change := range changes {
		before, err := f.current(change.Path)
		if err == nil {
			err = f.apply(change)
		}
		if err != nil {
			return errors.Join(fmt.Errorf("write %s: %w", change.Path, err), f.undo(done))
		}
		done = append(done, before)
	}
	return nil
}

// accept refuses a change that Load would never give back.
func (f *Folder) accept(change workspace.Change) error {
	if err := f.check(change.Path); err != nil {
		return err
	}
	if backup(change.Path) {
		return invalidPath(change.Path, "is the name of an editor backup, which the design ignores",
			"use a name that does not end in ~, .swp or .tmp")
	}
	if len(change.Data) > largest {
		return fault.Newf(fault.Invalid, "file.size", "%s is larger than 50 MB", change.Path).
			WithFix("send a smaller file")
	}
	return nil
}

func (f *Folder) current(name string) (workspace.Change, error) {
	before := workspace.Change{Path: name}
	info, err := f.root.Lstat(name)
	if err != nil {
		// A file in place of a folder is left for apply to report.
		if absent(err) {
			return before, nil
		}
		return before, err
	}
	if info.IsDir() {
		return before, invalidPath(name, "is a folder", "send the path of a file")
	}
	if info.Mode().IsRegular() {
		file, err := f.whole(name)
		before.Data = file.Data
		return before, err
	}
	return before, nil
}

func (f *Folder) undo(done []workspace.Change) error {
	var failed []error
	for _, before := range slices.Backward(done) {
		if err := f.apply(before); err != nil {
			failed = append(failed, fmt.Errorf("put %s back: %w", before.Path, err))
		}
	}
	return errors.Join(failed...)
}

func (f *Folder) apply(change workspace.Change) error {
	if change.Data == nil {
		return f.remove(change.Path)
	}
	dir := path.Dir(change.Path)
	if err := f.root.MkdirAll(dir, 0o777); err != nil {
		return invalidPath(change.Path, "cannot have its folders: "+err.Error(), "use a path whose folders are not files")
	}
	// The dot keeps Load and Watch from seeing the half-written file.
	temporary := path.Join(dir, temporaryPrefix+rand.Text())
	err := f.root.WriteFile(temporary, change.Data, 0o666)
	if err == nil {
		err = f.root.Rename(temporary, change.Path)
	}
	if err != nil {
		if left := f.root.Remove(temporary); left != nil && !absent(left) {
			err = errors.Join(err, left)
		}
	}
	return err
}

func (f *Folder) remove(name string) error {
	if err := f.root.Remove(name); err != nil {
		if absent(err) {
			return nil
		}
		return err
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		// Removing a folder that still has something fails, which is where to stop.
		if f.root.Remove(dir) != nil {
			break
		}
	}
	return nil
}

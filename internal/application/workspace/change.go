package workspace

import (
	"context"
	"errors"
	"fmt"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// held is what an operation that changes the design worked from.
type held struct{ base *Snapshot }

type heldKey struct{}

// Change waits for the turn to change the design, so that no two changes are worked out from the
// same files. The context it returns is the one to commit with; done gives the turn away.
func (w *Workspace) Change(ctx context.Context) (changing context.Context, done func(), err error) {
	if ctx.Err() != nil {
		return ctx, nil, context.Cause(ctx)
	}
	select {
	case w.turn <- struct{}{}:
	case <-ctx.Done():
		return ctx, nil, context.Cause(ctx)
	}
	done = func() { <-w.turn }
	if err := w.CatchUp(ctx); err != nil {
		done()
		return ctx, nil, err
	}
	return context.WithValue(ctx, heldKey{}, &held{w.Snapshot()}), done, nil
}

// unchanged refuses the changes to files that are not what they were worked out from, and returns
// what puts them back. It is called with the writing lock held.
func (w *Workspace) unchanged(ctx context.Context, seen *Snapshot, changes []Change) ([]Change, error) {
	undo := make([]Change, 0, len(changes))
	var moved []string
	for _, change := range changes {
		file, ok, err := w.disk.Read(ctx, change.Path)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", change.Path, err)
		}
		if file.Unreadable {
			return nil, unreadable(change.Path)
		}
		if file.Hash != seen.files[change.Path].Hash {
			moved = append(moved, change.Path)
		}
		before := Change{Path: change.Path}
		if ok {
			before.Data = file.Data
		}
		undo = append(undo, before)
	}
	if len(moved) == 0 {
		return undo, nil
	}
	if err := w.take(ctx, moved); err != nil {
		return nil, err
	}
	return nil, fault.Newf(fault.Conflict, "design.changed", "%s changed while this was being worked out: nothing was saved", moved[0]).
		WithFix("Send the request again")
}

// revert puts back the files of a change that the history could not keep.
func (w *Workspace) revert(ctx context.Context, undo []Change, cause error) error {
	w.report(cause)
	if err := w.disk.Write(ctx, undo); err != nil {
		return errors.Join(cause, fmt.Errorf("put the files back: %w", err))
	}
	return fault.New(fault.Unavailable, "history.unwritable",
		"the history could not be written, so the change was not made",
		"Free disk space or make design/.oac/history writable, then send it again")
}

func unreadable(path string) *fault.Error {
	return fault.Newf(fault.Invalid, "file.unreadable", "%s cannot be read", path).
		WithFix("Give oac permission to read it, then save it again")
}

package disk

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	// quiet is how long after the last event a batch is reported, patience how long at most
	// after the first one, so a program that never stops writing is still followed.
	quiet    = 30 * time.Millisecond
	patience = 200 * time.Millisecond
)

// wait is how much longer to collect events, given when the first of the batch came.
func wait(first, now time.Time) time.Duration {
	return max(0, min(quiet, first.Add(patience).Sub(now)))
}

// watching is the state of one Watch.
type watching struct {
	folder *Folder
	notify *fsnotify.Watcher
	// known has the files last seen, to report those of a folder that was deleted.
	known map[string]stamp
	// pending are the files and folders with events not yet reported.
	pending map[string]bool
	first   time.Time
}

// Watch implements workspace.Disk. It starts by reporting what changed since the last Load.
func (f *Folder) Watch(ctx context.Context, changed func(paths []string)) (err error) {
	notify, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("watch the design: %w", err)
	}
	defer func() { err = errors.Join(err, notify.Close()) }()
	w := &watching{folder: f, notify: notify, known: map[string]stamp{}, pending: map[string]bool{}}
	if _, err := w.scan(".", w.known); err != nil {
		return err
	}
	if missed := w.sinceLoad(); len(missed) > 0 {
		changed(missed)
	}
	return w.run(ctx, changed)
}

func (w *watching) run(ctx context.Context, changed func([]string)) error {
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-w.notify.Events:
			w.note(event, timer)
		case err := <-w.notify.Errors:
			if !errors.Is(err, fsnotify.ErrEventOverflow) {
				return fmt.Errorf("watch the design: %w", err)
			}
			// Events were lost, so everything may have changed.
			w.queue(".", timer)
		case <-timer.C:
			paths, err := w.flush()
			if err != nil {
				return err
			}
			if len(paths) > 0 {
				changed(paths)
			}
		}
	}
}

func (w *watching) note(event fsnotify.Event, timer *time.Timer) {
	relative, err := filepath.Rel(w.folder.path, event.Name)
	name := filepath.ToSlash(relative)
	// A change of permissions or times leaves the content as it was.
	if err != nil || event.Op == fsnotify.Chmod || name != "." && slices.ContainsFunc(strings.Split(name, "/"), hidden) {
		return
	}
	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		w.unwatch(name)
	}
	w.queue(name, timer)
}

func (w *watching) queue(name string, timer *time.Timer) {
	now := time.Now()
	if len(w.pending) == 0 {
		w.first = now
	}
	w.pending[name] = true
	timer.Reset(wait(w.first, now))
}

// unwatch drops the watches of a folder that left its place: a renamed one would keep reporting
// under its old name.
func (w *watching) unwatch(name string) {
	gone := filepath.Join(w.folder.path, filepath.FromSlash(name))
	for _, watched := range w.notify.WatchList() {
		if watched == gone || strings.HasPrefix(watched, gone+string(filepath.Separator)) {
			// It may be gone already: the kernel drops the watch of a deleted folder itself.
			_ = w.notify.Remove(watched)
		}
	}
}

// scan watches the folders at and under start, adds their files to found and returns the paths.
func (w *watching) scan(start string, found map[string]stamp) ([]string, error) {
	var names []string
	_, err := w.folder.walk(start, func(name string, info fs.FileInfo) error {
		if !info.IsDir() {
			found[name] = stampOf(info)
			names = append(names, name)
			return nil
		}
		// Watched before its entries are listed, so nothing falls in between.
		err := w.notify.Add(filepath.Join(w.folder.path, filepath.FromSlash(name)))
		if err != nil && !absent(err) && !errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("watch %s: %w", name, err)
		}
		return nil
	})
	return names, err
}

// flush turns the pending events into the paths that may have changed: what was known at each
// place and what is there now.
func (w *watching) flush() ([]string, error) {
	report := map[string]bool{}
	for _, name := range slices.Sorted(maps.Keys(w.pending)) {
		for _, old := range under(w.known, name) {
			report[old] = true
			delete(w.known, old)
		}
		now, err := w.scan(name, w.known)
		if err != nil {
			return nil, err
		}
		for _, found := range now {
			report[found] = true
		}
	}
	clear(w.pending)
	return w.readable(report), nil
}

// under lists the known files at a path or inside it.
func under(known map[string]stamp, name string) []string {
	if _, ok := known[name]; ok {
		return []string{name}
	}
	var names []string
	for file := range known {
		if name == "." || strings.HasPrefix(file, name+"/") {
			names = append(names, file)
		}
	}
	return names
}

func (w *watching) readable(report map[string]bool) []string { return w.folder.readable(report) }

// readable leaves out what Read would refuse, such as files of a folder that is now a link to
// somewhere outside.
func (f *Folder) readable(report map[string]bool) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(report)) {
		if f.check(name) == nil {
			names = append(names, name)
		}
	}
	return names
}

// sinceLoad lists what differs from what the last Load saw: nobody was watching in between.
func (w *watching) sinceLoad() []string {
	w.folder.mutex.Lock()
	defer w.folder.mutex.Unlock()
	if w.folder.loaded == nil {
		return nil
	}
	return w.readable(differences(w.folder.loaded, w.known))
}

func differences(before, after map[string]stamp) map[string]bool {
	differ := map[string]bool{}
	for name, seen := range after {
		if old, ok := before[name]; !ok || !old.same(seen) {
			differ[name] = true
		}
	}
	for name := range before {
		if _, ok := after[name]; !ok {
			differ[name] = true
		}
	}
	return differ
}

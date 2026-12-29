package workspace

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// Workspace is the live design of one project.
type Workspace struct {
	disk    Disk
	journal Journal
	clock   Clock

	current atomic.Pointer[Snapshot]
	// writing serialises commits. Reads never wait for it.
	writing   sync.Mutex
	revisions []Revision

	// catching makes whoever catches up wait for who is already doing it.
	catching sync.Mutex
	// turn is held by the one operation that is changing the design.
	turn   chan struct{}
	report func(error)

	listening sync.Mutex
	listeners map[int]func(Event)
	nextID    int
}

// Deps are the adapters a workspace needs.
type Deps struct {
	Disk    Disk
	Journal Journal
	Clock   Clock
	// Report is told what failed without stopping anything; nil when nobody listens.
	Report func(error)
}

// Event says that the design changed.
type Event struct {
	Before, After *Snapshot
	Revision      Revision
}

// Paths lists the files that changed.
func (e Event) Paths() []string {
	paths := make([]string, len(e.Revision.Files))
	for i, file := range e.Revision.Files {
		paths[i] = file.Path
	}
	return paths
}

// Open reads the design from disk. What changed since the last revision becomes one.
func Open(ctx context.Context, d Deps) (*Workspace, error) {
	w := &Workspace{
		disk: d.Disk, journal: d.Journal, clock: d.Clock, report: d.Report,
		turn: make(chan struct{}, 1), listeners: map[int]func(Event){},
	}
	if w.report == nil {
		w.report = func(error) {}
	}
	revisions, err := d.Journal.Revisions(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the history: %w", err)
	}
	w.revisions = revisions
	loaded, err := d.Disk.Load(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the design: %w", err)
	}
	files := w.loadedFiles(loaded)
	w.current.Store(newSnapshot(w.lastRev(), files, newMemo()))
	if err := w.recordOffline(ctx, files); err != nil {
		w.report(err)
	}
	return w, nil
}

// loadedFiles indexes what was loaded. A file or folder that cannot be read keeps what the history
// knows of it, or it would count as deleted.
func (w *Workspace) loadedFiles(loaded []File) map[string]File {
	known := w.stateAt(w.lastRev())
	files := map[string]File{}
	for _, file := range loaded {
		switch {
		case !file.Unreadable:
			files[file.Path] = file
		case strings.HasSuffix(file.Path, "/"):
			w.report(unreadable(file.Path))
			for path, hash := range known {
				if strings.HasPrefix(path, file.Path) {
					files[path] = File{Path: path, Hash: hash, Unreadable: true}
				}
			}
		default:
			file.Hash = known[file.Path]
			files[file.Path] = file
		}
	}
	return files
}

// recordOffline adds a revision for what changed while nobody was watching.
func (w *Workspace) recordOffline(ctx context.Context, files map[string]File) error {
	known := w.stateAt(w.lastRev())
	var changes []FileChange
	for path, file := range files {
		if known[path] != file.Hash {
			changes = append(changes, FileChange{Path: path, Before: known[path], After: file.Hash})
		}
	}
	for path, hash := range known {
		if _, ok := files[path]; !ok {
			changes = append(changes, FileChange{Path: path, Before: hash})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	_, err := w.record(ctx, Revision{Action: "files", Summary: describe(changes), Files: changes}, files)
	return err
}

// Snapshot returns the design as it is now.
func (w *Workspace) Snapshot() *Snapshot { return w.current.Load() }

// ReadFile reads a file whole, assets included.
func (w *Workspace) ReadFile(ctx context.Context, path string) (File, bool, error) {
	file, ok, err := w.disk.Read(ctx, path)
	if err == nil && file.Unreadable {
		return File{}, false, unreadable(path)
	}
	return file, ok, err
}

// Commit is a set of changes that belong together.
type Commit struct {
	// Action is the operation that makes it, Summary what it did in a few words.
	Action, Summary string
	Changes         []Change
	// restored is the revision a full restore brings back.
	restored int
	// trusted contents come from the history and may have problems.
	trusted bool
}

// Result is what a commit did.
type Result struct {
	Rev     int      `json:"rev"`
	Changed []string `json:"changed"`
	// Problems are what is now wrong elsewhere because of it.
	Problems []Problem `json:"problems,omitempty"`
}

// Commit saves changes and makes them the current design. Contents that cannot be read are
// refused, so an operation never breaks a file, and so are changes to files saved meanwhile.
func (w *Workspace) Commit(ctx context.Context, c Commit) (Result, error) {
	w.writing.Lock()
	defer w.writing.Unlock()
	before := w.Snapshot()
	after, changes := before.with(c.Changes)
	if len(changes) == 0 {
		return Result{Rev: before.Rev, Changed: []string{}}, nil
	}
	if !c.trusted {
		if err := after.accept(changes); err != nil {
			return Result{}, err
		}
	}
	mine, holding := ctx.Value(heldKey{}).(*held)
	seen := before
	if holding {
		seen = mine.base
	}
	undo, err := w.unchanged(ctx, seen, c.Changes)
	if err != nil {
		return Result{}, err
	}
	if err := w.disk.Write(ctx, c.Changes); err != nil {
		return Result{}, fmt.Errorf("save the design: %w", err)
	}
	revision := Revision{Action: c.Action, Summary: c.Summary, Restored: c.restored, Files: changes}
	next, err := w.record(ctx, revision, after.files)
	if err != nil {
		return Result{}, w.revert(ctx, undo, err)
	}
	if holding {
		mine.base = next
	}
	return Result{Rev: next.Rev, Changed: Event{Revision: Revision{Files: changes}}.Paths(), Problems: newProblems(before, next)}, nil
}

// newProblems lists what was right before and is wrong now.
func newProblems(before, after *Snapshot) []Problem {
	old := before.Problems()
	return slices.DeleteFunc(after.Problems(), func(p Problem) bool { return slices.Contains(old, p) })
}

// with returns the snapshot after the changes, and those that really change something.
func (s *Snapshot) with(changes []Change) (*Snapshot, []FileChange) {
	files := maps.Clone(s.files)
	var made []FileChange
	for _, change := range changes {
		before := files[change.Path].Hash
		if change.Data == nil {
			delete(files, change.Path)
		} else {
			files[change.Path] = File{Path: change.Path, Data: change.Data, Hash: Hash(change.Data), Size: int64(len(change.Data))}
		}
		if after := files[change.Path].Hash; after != before {
			made = append(made, FileChange{Path: change.Path, Before: before, After: after})
		}
	}
	return newSnapshot(s.Rev, files, s.memo), made
}

// accept checks the files that changed, and the boards among them with their components.
func (s *Snapshot) accept(changes []FileChange) error {
	for _, change := range changes {
		if change.After == "" {
			continue
		}
		if err := s.acceptFile(change.Path); err != nil {
			return err
		}
	}
	return nil
}

func (s *Snapshot) acceptFile(path string) error {
	if err := s.read(path); err != nil {
		return err
	}
	name, ok := Boards.nameOf(path)
	if !ok {
		return nil
	}
	b, err := s.Board(name)
	if err != nil {
		return err
	}
	kit, err := s.Kit()
	if err != nil {
		return err
	}
	_, err = b.Expand(kit)
	return s.explain(err)
}

// record adds a revision and publishes the snapshot it leads to.
func (w *Workspace) record(ctx context.Context, revision Revision, files map[string]File) (*Snapshot, error) {
	revision.Rev = w.lastRev() + 1
	revision.Time = w.clock.Now().UTC()
	slices.SortFunc(revision.Files, func(a, b FileChange) int { return strings.Compare(a.Path, b.Path) })
	contents, err := w.contents(ctx, revision, files)
	if err != nil {
		return nil, err
	}
	if err := w.journal.Append(ctx, revision, contents); err != nil {
		return nil, fmt.Errorf("save the history: %w", err)
	}
	w.revisions = append(w.revisions, revision)
	return w.show(revision, files), nil
}

// show publishes the snapshot that a revision leads to.
func (w *Workspace) show(revision Revision, files map[string]File) *Snapshot {
	before := w.Snapshot()
	after := newSnapshot(revision.Rev, files, before.memo)
	after.memo.age()
	w.current.Store(after)
	w.publish(Event{Before: before, After: after, Revision: revision})
	return after
}

// contents collects the new contents of a revision, reading the assets that are not in memory.
func (w *Workspace) contents(ctx context.Context, revision Revision, files map[string]File) ([][]byte, error) {
	var contents [][]byte
	for _, change := range revision.Files {
		if change.After == "" {
			continue
		}
		file := files[change.Path]
		if file.Data == nil {
			read, ok, err := w.disk.Read(ctx, change.Path)
			if err != nil {
				return nil, fmt.Errorf("read %s: %w", change.Path, err)
			}
			if !ok || read.Unreadable {
				continue
			}
			file = read
		}
		contents = append(contents, file.Data)
	}
	return contents, nil
}

// Follow takes in what others change on disk until the context ends or the watcher fails. What
// cannot be taken in is reported, and following goes on.
func (w *Workspace) Follow(ctx context.Context) error {
	return w.disk.Watch(ctx, func(paths []string) {
		if err := w.refresh(ctx, paths); err != nil && ctx.Err() == nil {
			w.report(err)
		}
	})
}

// CatchUp takes in what is on disk now. Follow notices the same changes a moment later, which is
// too late for whoever saves a file and asks about it at once.
func (w *Workspace) CatchUp(ctx context.Context) error {
	w.catching.Lock()
	defer w.catching.Unlock()
	paths, err := w.disk.Changed(ctx)
	if err != nil {
		return fmt.Errorf("look for changes: %w", err)
	}
	return w.refresh(ctx, paths)
}

// refresh reads paths again and records those that changed.
func (w *Workspace) refresh(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	w.writing.Lock()
	defer w.writing.Unlock()
	return w.take(ctx, paths)
}

// intake is what reading files again found.
type intake struct {
	files   map[string]File
	changes []FileChange
	// marked says that a file became readable or stopped being so, which the history does not tell.
	marked bool
}

// add takes what is at a path now, a file or nothing.
func (in *intake) add(path string, file File, there bool) {
	old := in.files[path]
	if file.Unreadable {
		file.Hash = old.Hash
	}
	in.marked = in.marked || file.Unreadable != old.Unreadable
	if there {
		in.files[path] = file
	} else {
		delete(in.files, path)
	}
	if file.Hash != old.Hash {
		in.changes = append(in.changes, FileChange{Path: path, Before: old.Hash, After: file.Hash})
	}
}

// take is refresh with the writing lock held. The files are the truth: they are shown even when
// the history cannot keep them.
func (w *Workspace) take(ctx context.Context, paths []string) error {
	in := &intake{files: maps.Clone(w.Snapshot().files)}
	for _, path := range paths {
		file, there, err := w.disk.Read(ctx, path)
		if err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		in.add(path, file, there)
	}
	if len(in.changes) > 0 && w.kept(ctx, in) {
		return nil
	}
	if in.marked || len(in.changes) > 0 {
		w.show(Revision{Rev: w.lastRev()}, in.files)
	}
	return nil
}

// kept records what was taken in, and says whether the history holds it.
func (w *Workspace) kept(ctx context.Context, in *intake) bool {
	revision := Revision{Action: "files", Summary: describe(in.changes), Files: in.changes}
	if _, err := w.record(ctx, revision, in.files); err != nil {
		w.report(err)
		return false
	}
	return true
}

func describe(changes []FileChange) string {
	if len(changes) == 1 {
		return "changed " + changes[0].Path + " on disk"
	}
	return fmt.Sprintf("changed %d files on disk", len(changes))
}

// Subscribe calls the listener after every change, one at a time, until cancel is called. The
// listener must be quick.
func (w *Workspace) Subscribe(listener func(Event)) (cancel func()) {
	w.listening.Lock()
	defer w.listening.Unlock()
	w.nextID++
	id := w.nextID
	w.listeners[id] = listener
	return func() {
		w.listening.Lock()
		defer w.listening.Unlock()
		delete(w.listeners, id)
	}
}

func (w *Workspace) publish(event Event) {
	w.listening.Lock()
	defer w.listening.Unlock()
	for _, id := range slices.Sorted(maps.Keys(w.listeners)) {
		w.listeners[id](event)
	}
}

func missingFile(path string) *fault.Error {
	return fault.Newf(fault.NotFound, "file.missing", "there is no file %s", path)
}

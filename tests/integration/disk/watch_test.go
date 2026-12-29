//go:build integration

package disk_test

import (
	"context"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

const deadline = 10 * time.Second

// watcher collects what a Watch reports.
type watcher struct {
	t       *testing.T
	batches chan []string
	seen    []string
}

// watch loads first, so what changes before the watches are in place is reported too.
func (d design) watch() *watcher {
	d.t.Helper()
	d.load()
	return d.follow(func([]string) {})
}

// follow watches and calls before on each batch ahead of collecting it.
func (d design) follow(before func([]string)) *watcher {
	w := &watcher{t: d.t, batches: make(chan []string, 1000)}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- d.folder.Watch(ctx, func(paths []string) {
			before(paths)
			w.batches <- paths
		})
	}()
	d.t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				d.t.Error(err)
			}
		case <-time.After(deadline):
			d.t.Error("Watch did not return")
		}
	})
	return w
}

// expect waits until every path has been reported, in this or earlier batches not yet matched.
func (w *watcher) expect(paths ...string) {
	w.t.Helper()
	timeout := time.After(deadline)
	for !containsAll(w.seen, paths) {
		select {
		case batch := <-w.batches:
			w.seen = append(w.seen, batch...)
		case <-timeout:
			w.t.Fatalf("reported %v, want %v", w.seen, paths)
		}
	}
	w.seen = nil
}

func containsAll(all, wanted []string) bool {
	return !slices.ContainsFunc(wanted, func(path string) bool { return !slices.Contains(all, path) })
}

// ready makes sure the watches are in place.
func (d design) ready(w *watcher) {
	d.t.Helper()
	d.put("ready", "now")
	w.expect("ready")
}

func TestWatch_reportsCreateModifyAndDelete(t *testing.T) {
	d := newDesign(t)
	w := d.watch()
	d.ready(w)
	d.put("boards/cart.html", "one")
	w.expect("boards/cart.html")
	d.put("boards/cart.html", "two, longer")
	w.expect("boards/cart.html")
	d.must(os.Remove(d.path("boards/cart.html")))
	w.expect("boards/cart.html")
}

func TestWatch_reportsWhatChangedSinceLoad(t *testing.T) {
	d := newDesign(t)
	d.put("changed", "a")
	d.put("removed", "a")
	d.load()
	d.put("changed", "ab")
	d.put("added", "a")
	d.must(os.Remove(d.path("removed")))
	d.follow(func([]string) {}).expect("added", "changed", "removed")
}

func TestWatch_followsFoldersThatAreMadeRenamedAndDeleted(t *testing.T) {
	d := newDesign(t)
	d.put("assets/a/one.svg", "1")
	d.put("assets/a/deep/two.svg", "2")
	w := d.watch()
	d.ready(w)
	d.must(os.Rename(d.path("assets/a"), d.path("assets/b")))
	w.expect("assets/a/one.svg", "assets/a/deep/two.svg", "assets/b/one.svg", "assets/b/deep/two.svg")
	d.put("assets/b/deep/three.svg", "3")
	w.expect("assets/b/deep/three.svg")
	d.must(os.RemoveAll(d.path("assets/b")))
	w.expect("assets/b/one.svg", "assets/b/deep/two.svg", "assets/b/deep/three.svg")
	d.put("assets/b/again.svg", "4")
	w.expect("assets/b/again.svg")

	// A folder that arrives already full, as when it is moved in from elsewhere.
	elsewhere := newDesign(t)
	elsewhere.put("flows/buy.json", "{}")
	d.must(os.Rename(elsewhere.path("flows"), d.path("flows")))
	w.expect("flows/buy.json")
}

func TestWatch_reportsTheSaveOfAnEditorAndNothingItLeavesAround(t *testing.T) {
	d := newDesign(t)
	d.put("boards/cart.html", "old")
	w := d.watch()
	d.ready(w)
	// Private, hidden and temporary files first: none may show up before the save.
	d.put(".oac/cache", "x")
	d.put(".hidden", "x")
	d.put("boards/.cart.html.swp", "x")
	d.put("boards/cart.html.tmp", "new content")
	d.must(os.Rename(d.path("boards/cart.html.tmp"), d.path("boards/cart.html")))
	select {
	case batch := <-w.batches:
		if !slices.Equal(batch, []string{"boards/cart.html"}) {
			t.Errorf("reported %v", batch)
		}
	case <-time.After(deadline):
		t.Fatal("nothing reported")
	}
}

func TestWatch_reportsEverythingAfterAnOverflow(t *testing.T) {
	d := newDesign(t)
	d.load()
	release := make(chan struct{})
	blocked := make(chan struct{}, 1000)
	w := d.follow(func([]string) {
		blocked <- struct{}{}
		<-release
	})
	d.put("first", "x")
	select {
	case <-blocked:
	case <-time.After(deadline):
		t.Fatal("nothing reported")
	}
	// Nobody reads events now, so more than the kernel queues are lost.
	var made []string
	for i := range 20000 {
		name := "f" + strconv.Itoa(i)
		d.put(name, "")
		made = append(made, name)
	}
	close(release)
	seen := map[string]bool{}
	timeout := time.After(deadline)
	for len(seen) < len(made)+1 {
		select {
		case batch := <-w.batches:
			for _, path := range batch {
				seen[path] = true
			}
		case <-timeout:
			t.Fatalf("reported %d of %d", len(seen), len(made)+1)
		}
	}
}

type clock struct{}

func (clock) Now() time.Time { return time.Now() }

func TestWorkspace_followsTheFolderAndKeepsItsHistory(t *testing.T) {
	d := newDesign(t)
	d.put("boards/cart.html", "<main>one</main>")
	d.put("assets/logo.svg", "<svg></svg>")
	deps := workspace.Deps{Disk: d.folder, Journal: d.folder.Journal(), Clock: clock{}}
	w, err := workspace.Open(t.Context(), deps)
	d.must(err)

	events := make(chan workspace.Event, 100)
	w.Subscribe(func(e workspace.Event) { events <- e })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Follow(ctx) }()

	next := func() workspace.Event {
		t.Helper()
		select {
		case e := <-events:
			return e
		case <-time.After(deadline):
			t.Fatal("no event")
			return workspace.Event{}
		}
	}
	d.replace("boards/cart.html", "<main>two, edited</main>")
	if e := next(); !slices.Equal(e.Paths(), []string{"boards/cart.html"}) || e.After.Rev != 2 {
		t.Errorf("event = %v at %d", e.Paths(), e.After.Rev)
	}
	_, err = w.Undo(t.Context())
	d.must(err)
	next()
	if got := d.text("boards/cart.html"); got != "<main>one</main>" {
		t.Errorf("after undo = %q", got)
	}
	d.must(os.Remove(d.path("assets/logo.svg")))
	if e := next(); !slices.Equal(e.Paths(), []string{"assets/logo.svg"}) {
		t.Errorf("event = %v", e.Paths())
	}
	cancel()
	d.must(<-done)

	reopened, err := workspace.Open(t.Context(), deps)
	d.must(err)
	if rev := reopened.Snapshot().Rev; rev != 4 {
		t.Errorf("rev after reopening = %d", rev)
	}
}

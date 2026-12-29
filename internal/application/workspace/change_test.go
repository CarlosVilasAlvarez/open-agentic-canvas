package workspace_test

import (
	"context"
	"errors"
	"io/fs"
	"strconv"
	"sync"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

func put(path, text string) workspace.Commit {
	return workspace.Commit{Changes: []workspace.Change{{Path: path, Data: []byte(text)}}}
}

// appendStyle adds a rule the way an operation does: from the snapshot taken once it may change.
func appendStyle(t *testing.T, w *workspace.Workspace, rule string) error {
	t.Helper()
	ctx, done, err := w.Change(t.Context())
	if err != nil {
		return err
	}
	defer done()
	file, _ := w.Snapshot().File(workspace.StylesFile)
	_, err = w.Commit(ctx, put(workspace.StylesFile, string(file.Data)+rule))
	return err
}

func TestChange_letsOneAtATimeSoThatNothingIsLost(t *testing.T) {
	w, disk := open(t, shop())
	var running sync.WaitGroup
	for i := range 8 {
		running.Go(func() {
			if err := appendStyle(t, w, ".r"+strconv.Itoa(i)+"{}"); err != nil {
				t.Error(err)
			}
		})
	}
	running.Wait()
	if got := len(disk.Text(workspace.StylesFile)); got != len(shop()[workspace.StylesFile])+8*len(".r0{}") {
		t.Errorf("rules were lost: %q", disk.Text(workspace.StylesFile))
	}
}

func TestChange_givesUpWaitingWhenTheCallerLeaves(t *testing.T) {
	w, _ := open(t, shop())
	_, done, err := w.Change(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	ctx, leave := context.WithCancel(t.Context())
	leave()
	if _, _, err := w.Change(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

func TestCommit_refusesToOverwriteWhatWasSavedMeanwhile(t *testing.T) {
	for name, taken := range map[string]bool{"not taken in yet": false, "taken in by the watcher": true} {
		w, disk := open(t, shop())
		ctx, done, err := w.Change(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		disk.Put(cart, []byte("<p>saved by hand</p>"))
		if taken {
			if err := w.CatchUp(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		_, err = w.Commit(ctx, put(cart, "<p>computed before</p>"))
		done()
		requireCode(t, err, "design.changed")
		if now, _ := w.Snapshot().File(cart); disk.Text(cart) != "<p>saved by hand</p>" || string(now.Data) != disk.Text(cart) {
			t.Errorf("%s: disk %q, snapshot %q", name, disk.Text(cart), now.Data)
		}
	}
}

func TestCommit_putsTheFilesBackWhenTheHistoryCannotKeepThem(t *testing.T) {
	disk, journal := testdoubles.NewDisk(shop()), &testdoubles.Journal{}
	w, err := workspace.Open(t.Context(), workspace.Deps{Disk: disk, Journal: journal, Clock: testdoubles.Clock{}})
	if err != nil {
		t.Fatal(err)
	}
	journal.Failure = fs.ErrPermission
	_, err = w.Commit(t.Context(), workspace.Commit{Changes: []workspace.Change{
		{Path: cart, Data: []byte("<p>new</p>")}, {Path: "boards/new.html", Data: []byte("<p></p>")},
	}})
	requireCode(t, err, "history.unwritable")
	if disk.Text(cart) != shop()[cart] || disk.Text("boards/new.html") != "" {
		t.Errorf("not put back: %q %q", disk.Text(cart), disk.Text("boards/new.html"))
	}
}

func TestCatchUp_followsTheFilesEvenWhenTheHistoryCannotKeepThem(t *testing.T) {
	disk, journal := testdoubles.NewDisk(shop()), &testdoubles.Journal{}
	var reported []error
	journal.Failure = fs.ErrPermission
	w, err := workspace.Open(t.Context(), workspace.Deps{Disk: disk, Journal: journal, Clock: testdoubles.Clock{},
		Report: func(err error) { reported = append(reported, err) }})
	if err != nil {
		t.Fatalf("a history that cannot be written stops the server: %v", err)
	}
	disk.Put(cart, []byte("<p>new</p>"))
	if err := w.CatchUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if now, _ := w.Snapshot().File(cart); string(now.Data) != "<p>new</p>" || len(reported) != 2 {
		t.Errorf("%q, reported %v", now.Data, reported)
	}
}

func TestCatchUp_saysWhichFilesCannotBeRead(t *testing.T) {
	w, disk := open(t, shop())
	unreadable := func() []string {
		var paths []string
		for _, p := range w.Snapshot().Problems() {
			if p.Code == "file.unreadable" {
				paths = append(paths, p.Path)
			}
		}
		return paths
	}
	disk.Lock(cart, true)
	if err := w.CatchUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := unreadable(); len(got) != 1 || got[0] != cart {
		t.Fatalf("problems = %v", got)
	}
	_, _, err := w.ReadFile(t.Context(), cart)
	requireCode(t, err, "file.unreadable")
	_, err = w.Commit(t.Context(), put(cart, "<p>over it</p>"))
	requireCode(t, err, "file.unreadable")
	disk.Lock(cart, false)
	if err := w.CatchUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := unreadable(); len(got) != 0 {
		t.Errorf("still unreadable: %v", got)
	}
}

func TestOpen_doesNotTakeAnUnreadableFileForADeletedOne(t *testing.T) {
	disk, journal := testdoubles.NewDisk(shop()), &testdoubles.Journal{}
	deps := workspace.Deps{Disk: disk, Journal: journal, Clock: testdoubles.Clock{}}
	first, err := workspace.Open(t.Context(), deps)
	if err != nil {
		t.Fatal(err)
	}
	disk.Lock(cart, true)
	again, err := workspace.Open(t.Context(), deps)
	if err != nil {
		t.Fatal(err)
	}
	if again.Snapshot().Rev != first.Snapshot().Rev {
		t.Errorf("revision %d after %d", again.Snapshot().Rev, first.Snapshot().Rev)
	}
}

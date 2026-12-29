package workspace_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

const (
	cart   = "boards/cart.html"
	button = "components/button.html"
)

func shop() map[string]string {
	return map[string]string{
		cart:                  `<main><c-button label="Pay"></c-button></main>`,
		button:                `<script type="application/json" data-props>{"label":""}</script><button>{{label}}</button>`,
		"tokens.json":         `{"color":{"ink":"#000"}}`,
		"canvas.json":         `{"title":"Shop","pages":[{"id":"main","title":"Main","sections":[{"id":"cart","title":"Cart","frames":[{"id":"cart","board":"cart","size":"phone"}]}]}]}`,
		"assets/logo.svg":     `<svg></svg>`,
		"notes/something.txt": `kept`,
	}
}

func open(t *testing.T, files map[string]string) (*workspace.Workspace, *testdoubles.Disk) {
	t.Helper()
	w, disk, err := testdoubles.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	return w, disk
}

func write(t *testing.T, w *workspace.Workspace, path, text string) workspace.Result {
	t.Helper()
	result, err := w.Commit(t.Context(), workspace.Commit{Action: "write", Changes: []workspace.Change{{Path: path, Data: []byte(text)}}})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func hashOf(t *testing.T, w *workspace.Workspace, target string) string {
	t.Helper()
	frame, err := w.Snapshot().Frame(target)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := w.Snapshot().Build(frame)
	if err != nil {
		t.Fatal(err)
	}
	return doc.Hash
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	var f *fault.Error
	if !errors.As(err, &f) || f.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

func TestOpen_recordsWhatIsThere(t *testing.T) {
	w, _ := open(t, shop())
	if rev := w.Snapshot().Rev; rev != 1 {
		t.Errorf("rev = %d", rev)
	}
	if got := w.Snapshot().Names(workspace.Boards); !slices.Equal(got, []string{"cart"}) {
		t.Errorf("boards = %v", got)
	}
	if problems := w.Snapshot().Problems(); len(problems) > 0 {
		t.Errorf("problems = %v", problems)
	}
}

func TestCommit_changesDiskSnapshotAndTellsOthers(t *testing.T) {
	w, disk := open(t, shop())
	old := w.Snapshot()
	var events []workspace.Event
	cancel := w.Subscribe(func(e workspace.Event) { events = append(events, e) })
	result := write(t, w, cart, "<p>new</p>")
	if result.Rev != 2 || !slices.Equal(result.Changed, []string{cart}) {
		t.Errorf("result = %+v", result)
	}
	if disk.Text(cart) != "<p>new</p>" {
		t.Error("the disk has the old text")
	}
	if file, _ := old.File(cart); string(file.Data) == "<p>new</p>" {
		t.Error("an old snapshot changed")
	}
	cancel()
	write(t, w, cart, "<p>newer</p>")
	if len(events) != 1 || !slices.Equal(events[0].Paths(), []string{cart}) {
		t.Errorf("events = %+v", events)
	}
	if again := write(t, w, cart, "<p>newer</p>"); again.Rev != 3 || len(again.Changed) != 0 {
		t.Errorf("writing the same made a revision: %+v", again)
	}
}

func TestCommit_refusesWhatCannotBeRead(t *testing.T) {
	cases := map[string]struct{ path, text, code string }{
		"broken board":      {cart, "<p>", "markup.unclosed"},
		"unknown component": {cart, "<c-nope></c-nope>", "component.missing"},
		"broken tokens":     {"tokens.json", "{", "tokens.syntax"},
		"broken canvas":     {"canvas.json", `{"nope":1}`, "canvas.syntax"},
		"broken app":        {"app.json", `[]`, "app.syntax"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w, disk := open(t, shop())
			before := disk.Text(c.path)
			_, err := w.Commit(t.Context(), workspace.Commit{Changes: []workspace.Change{{Path: c.path, Data: []byte(c.text)}}})
			requireCode(t, err, c.code)
			if disk.Text(c.path) != before || w.Snapshot().Rev != 1 {
				t.Error("a refused change was kept")
			}
		})
	}
}

func TestCommit_reportsWhatItBreaksElsewhere(t *testing.T) {
	w, _ := open(t, shop())
	result := write(t, w, button, `<button>Fixed</button>`)
	if len(result.Problems) != 1 || result.Problems[0].Path != cart || result.Problems[0].Code != "component.unknown_prop" {
		t.Errorf("problems = %+v", result.Problems)
	}
}

func TestBuild_hashChangesOnlyWithThePicture(t *testing.T) {
	w, _ := open(t, shop())
	first := hashOf(t, w, "cart")
	write(t, w, "flows/buy.json", `{"start":"cart","steps":[{"note":"x"}]}`)
	if hashOf(t, w, "cart") != first {
		t.Error("a flow changed the picture of a board")
	}
	write(t, w, "tokens.json", `{"color":{"ink":"#111"}}`)
	second := hashOf(t, w, "cart")
	write(t, w, "assets/logo.svg", `<svg><g></g></svg>`)
	if second == first || hashOf(t, w, "cart") == second {
		t.Error("tokens and assets must change the picture")
	}
}

func TestFrame_resolvesBoardsAndSaysWhatThereIs(t *testing.T) {
	w, _ := open(t, shop())
	write(t, w, "boards/home.html", "<p>Home</p>")
	if frame, err := w.Snapshot().Frame("home"); err != nil || frame.Size != "desktop" {
		t.Errorf("home = %+v, %v", frame, err)
	}
	_, err := w.Snapshot().Frame("nope")
	requireCode(t, err, "board.missing")
	if !strings.Contains(err.Error(), "cart, home") {
		t.Errorf("the error does not list the boards: %v", err)
	}
}

func TestSnapshot_explainsABrokenComponent(t *testing.T) {
	files := shop()
	files[button] = "<button>"
	w, _ := open(t, files)
	_, err := w.Snapshot().Build(canvas.Frame{ID: "cart", Board: "cart", Size: "phone"})
	requireCode(t, err, "markup.unclosed")
}

func TestUndo_goesBackStepByStep(t *testing.T) {
	w, disk := open(t, shop())
	original := disk.Text(cart)
	write(t, w, cart, "<p>2</p>")
	write(t, w, cart, "<p>3</p>")
	write(t, w, "boards/extra.html", "<p>4</p>")
	for step, want := range []string{"<p>3</p>", "<p>2</p>", original} {
		if _, err := w.Undo(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := disk.Text(cart); got != want {
			t.Errorf("after undo %d: %s, want %s", step+1, got, want)
		}
	}
	if disk.Text("boards/extra.html") != "" {
		t.Error("undo kept a file that was added")
	}
	_, err := w.Undo(t.Context())
	requireCode(t, err, "history.nothing_to_undo")
	if _, err := w.Restore(t.Context(), 4, nil); err != nil || disk.Text("boards/extra.html") == "" {
		t.Errorf("redo: %v", err)
	}
	if _, err := w.Undo(t.Context()); err != nil || disk.Text(cart) != "<p>3</p>" || disk.Text("boards/extra.html") != "" {
		t.Errorf("undo after redo: %v %s", err, disk.Text(cart))
	}
}

func TestRestore_onlySomeFiles(t *testing.T) {
	w, disk := open(t, shop())
	original := disk.Text(cart)
	write(t, w, cart, "<p>2</p>")
	write(t, w, "tokens.json", `{}`)
	if _, err := w.Restore(t.Context(), 1, []string{cart}); err != nil {
		t.Fatal(err)
	}
	if disk.Text(cart) != original || disk.Text("tokens.json") != "{}" {
		t.Error("restored the wrong files")
	}
	if _, err := w.Undo(t.Context()); err != nil || disk.Text(cart) != "<p>2</p>" {
		t.Errorf("undo of a partial restore: %v", err)
	}
	_, err := w.Restore(t.Context(), 99, nil)
	requireCode(t, err, "history.missing")
}

func TestFollow_takesInChangesOnDisk(t *testing.T) {
	w, disk := open(t, shop())
	changed := make(chan workspace.Event, 1)
	w.Subscribe(func(e workspace.Event) { changed <- e })
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- w.Follow(ctx) }()
	disk.Put(cart, []byte("<p>"))
	disk.Notices <- []string{cart, "tokens.json"}
	event := <-changed
	if event.Revision.Action != "files" || !slices.Equal(event.Paths(), []string{cart}) {
		t.Errorf("event = %+v", event.Revision)
	}
	problems := w.Snapshot().Problems()
	if len(problems) != 1 || problems[0].Code != "markup.unclosed" || problems[0].Path != cart {
		t.Errorf("problems = %+v", problems)
	}
	stop()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestCatchUp_takesInWhatWasJustSaved(t *testing.T) {
	w, disk := open(t, shop())
	before := w.Snapshot().Rev
	disk.Put(cart, []byte("<p>new</p>"))
	for range 2 {
		if err := w.CatchUp(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if rev := w.Snapshot().Rev; rev != before+1 {
		t.Errorf("rev = %d, want one more than %d", rev, before)
	}
}

func TestAt_showsTheDesignOfARevision(t *testing.T) {
	w, disk := open(t, shop())
	disk.Put("assets/logo.svg", []byte("<svg>new</svg>"))
	write(t, w, cart, "<main>two</main>")
	write(t, w, cart, "<main>three</main>")
	text := func(rev int) string {
		then, err := w.At(t.Context(), rev)
		if err != nil {
			t.Fatal(err)
		}
		file, _ := then.File(cart)
		return string(file.Data)
	}
	last := w.Snapshot().Rev
	if text(last) != "<main>three</main>" || text(last-1) != "<main>two</main>" || text(1) != shop()[cart] {
		t.Errorf("%q %q %q", text(last), text(last-1), text(1))
	}
	then, err := w.At(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if logo, ok := then.File("assets/logo.svg"); !ok || logo.Hash == "" {
		t.Error("the past has no assets")
	}
	if _, err := w.At(t.Context(), 99); err == nil {
		t.Error("there is no revision 99")
	}
}

// Looking at the past builds many designs and makes no revision.
func TestAt_forgetsWhatWasNotAskedForInALongTime(t *testing.T) {
	w, _ := open(t, shop())
	write(t, w, cart, "<main>two</main>")
	computed := 0
	remember := func(name string) {
		_, err := workspace.Remember(w.Snapshot(), name, cart, func() (int, error) { computed++; return 0, nil })
		if err != nil {
			t.Fatal(err)
		}
	}
	remember("first")
	for round := range 2 {
		for i := range 4001 {
			remember(fmt.Sprintf("%d-%d", round, i))
		}
		if _, err := w.At(t.Context(), 1); err != nil {
			t.Fatal(err)
		}
	}
	computed = 0
	remember("first")
	if computed != 1 {
		t.Error("nothing is forgotten while the past is read")
	}
}

func TestProblems_aBrokenFileIsToldOnce(t *testing.T) {
	files := shop()
	files["tokens.json"] = "{"
	files["boards/two.html"], files["boards/three.html"] = "<p>2</p>", "<p>3</p>"
	w, _ := open(t, files)
	if problems := w.Snapshot().Problems(); len(problems) != 1 || problems[0].Path != "tokens.json" {
		t.Errorf("problems = %+v", problems)
	}
}

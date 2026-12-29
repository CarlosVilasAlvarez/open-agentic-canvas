//go:build integration

package disk_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/disk"
)

// design is a design folder under test.
type design struct {
	t      *testing.T
	root   string
	folder *disk.Folder
}

func newDesign(t *testing.T) design {
	t.Helper()
	root := filepath.Join(t.TempDir(), "design")
	folder, err := disk.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	return design{t, root, folder}
}

func (d design) path(name string) string { return filepath.Join(d.root, filepath.FromSlash(name)) }

// put writes a file as another program would.
func (d design) put(name, text string) {
	d.t.Helper()
	d.must(os.MkdirAll(filepath.Dir(d.path(name)), 0o755))
	d.must(os.WriteFile(d.path(name), []byte(text), 0o644))
}

// replace saves a file at once, as editors do: a watcher never finds it half written.
func (d design) replace(name, text string) {
	d.t.Helper()
	whole := filepath.Join(d.t.TempDir(), "whole")
	d.must(os.WriteFile(whole, []byte(text), 0o644))
	d.must(os.Rename(whole, d.path(name)))
}

func (d design) must(err error) {
	d.t.Helper()
	if err != nil {
		d.t.Fatal(err)
	}
}

func (d design) text(name string) string {
	data, err := os.ReadFile(d.path(name))
	if err != nil {
		return "<none>"
	}
	return string(data)
}

func (d design) load() map[string]workspace.File {
	d.t.Helper()
	files, err := d.folder.Load(context.Background())
	d.must(err)
	byPath := map[string]workspace.File{}
	for _, file := range files {
		byPath[file.Path] = file
	}
	return byPath
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	var f *fault.Error
	if !errors.As(err, &f) || f.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

func change(path, text string) workspace.Change {
	return workspace.Change{Path: path, Data: []byte(text)}
}

func TestOpen_createsThePrivateFolderThatIgnoresItself(t *testing.T) {
	d := newDesign(t)
	if got := d.text(".oac/.gitignore"); got != "*\n" {
		t.Errorf("gitignore = %q", got)
	}
	if got := d.folder.Private("server.json"); !filepath.IsAbs(got) || !strings.HasSuffix(got, ".oac/server.json") {
		t.Errorf("private = %s", got)
	}
}

func TestOpen_refusesAPrivateFolderThatIsALink(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, ".oac")); err != nil {
		t.Fatal(err)
	}
	_, err := disk.Open(root)
	if err == nil {
		t.Fatal("opened")
	}
}

func TestLoad_readsDesignFilesAndOnlyIdentifiesAssets(t *testing.T) {
	d := newDesign(t)
	d.put("boards/cart.html", "<main></main>")
	d.put("styles.css", "")
	d.put("assets/img/logo.svg", "<svg></svg>")
	for _, ignored := range []string{".hidden", ".git/config", "boards/cart.html~", "boards/.cart.swp", "boards/x.swp", "a.tmp"} {
		d.put(ignored, "no")
	}
	d.put("assets/huge.bin", "")
	d.must(os.Truncate(d.path("assets/huge.bin"), 50<<20+1))
	d.must(os.Symlink(d.path("styles.css"), d.path("link.css")))

	for range 2 { // The second load takes the asset hash from the first.
		files := d.load()
		if len(files) != 3 {
			t.Fatalf("files = %v", files)
		}
		logo := files["assets/img/logo.svg"]
		if logo.Data != nil || logo.Hash != workspace.Hash([]byte("<svg></svg>")) || logo.Size != 11 {
			t.Errorf("logo = %+v", logo)
		}
		if styles := files["styles.css"]; styles.Data == nil || len(styles.Data) != 0 {
			t.Errorf("empty file = %+v", styles)
		}
	}
	d.put("assets/img/logo.svg", "<svg/>")
	if logo := d.load()["assets/img/logo.svg"]; logo.Hash != workspace.Hash([]byte("<svg/>")) {
		t.Errorf("changed logo = %+v", logo)
	}
}

func TestRead_givesAssetsWholeAndSaysWhenThereIsNoFile(t *testing.T) {
	d := newDesign(t)
	d.put("assets/logo.svg", "<svg></svg>")
	d.put("a~", "backup")
	file, ok, err := d.folder.Read(t.Context(), "assets/logo.svg")
	if err != nil || !ok || string(file.Data) != "<svg></svg>" {
		t.Fatalf("%+v %v %v", file, ok, err)
	}
	for _, name := range []string{"nothing", "assets", "assets/logo.svg/below", "a~"} {
		if _, ok, err := d.folder.Read(t.Context(), name); ok || err != nil {
			t.Errorf("%s: %v %v", name, ok, err)
		}
	}
}

func TestWrite_createsReplacesAndDeletesWithEmptyFolders(t *testing.T) {
	d := newDesign(t)
	d.must(d.folder.Write(t.Context(), []workspace.Change{change("boards/a.html", "one"), change("assets/x/y/z.svg", "z")}))
	d.must(d.folder.Write(t.Context(), []workspace.Change{change("boards/a.html", "two"), change("empty.css", "")}))
	if d.text("boards/a.html") != "two" || d.text("assets/x/y/z.svg") != "z" || d.text("empty.css") != "" {
		t.Fatal("not written")
	}
	d.must(d.folder.Write(t.Context(), []workspace.Change{{Path: "assets/x/y/z.svg"}, {Path: "boards/never.html"}, {Path: "empty.css"}}))
	if _, err := os.Stat(d.path("assets")); !os.IsNotExist(err) {
		t.Errorf("empty folders stay: %v", err)
	}
	if _, err := os.Stat(d.root); err != nil {
		t.Error("the root is gone")
	}
	entries, err := os.ReadDir(d.path("boards"))
	d.must(err)
	if len(entries) != 1 {
		t.Errorf("temporary files stay: %v", entries)
	}
}

func TestWrite_putsBackWhatWasDoneWhenOneChangeFails(t *testing.T) {
	d := newDesign(t)
	d.put("kept.json", "old")
	d.put("gone.json", "deleted")
	d.put("dir/inner", "x")
	for _, failing := range []workspace.Change{change("dir", "a folder"), change("kept.json/below", "a file in the way"), {Path: "dir"}} {
		err := d.folder.Write(t.Context(), []workspace.Change{
			change("kept.json", "new"), change("made/new.json", "new"), {Path: "gone.json"}, failing,
		})
		requireCode(t, err, "file.path")
		if d.text("kept.json") != "old" || d.text("gone.json") != "deleted" || d.text("made/new.json") != "<none>" {
			t.Fatalf("%s: %q %q %q", failing.Path, d.text("kept.json"), d.text("gone.json"), d.text("made/new.json"))
		}
	}
}

func TestWrite_refusesWhatLoadWouldNotGiveBack(t *testing.T) {
	d := newDesign(t)
	requireCode(t, d.folder.Write(t.Context(), []workspace.Change{change("a.tmp", "")}), "file.path")
	big := workspace.Change{Path: "assets/big", Data: make([]byte, 50<<20+1)}
	requireCode(t, d.folder.Write(t.Context(), []workspace.Change{big}), "file.size")
}

func TestPaths_cannotLeaveTheFolder(t *testing.T) {
	d := newDesign(t)
	outside := t.TempDir()
	d.must(os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o644))
	d.must(os.Symlink(outside, d.path("out")))
	d.must(os.Symlink(filepath.Join(outside, "secret"), d.path("secret")))
	d.put("real/x", "x")
	d.must(os.Symlink("real", d.path("inner")))
	d.must(os.Symlink(".oac", d.path("private")))
	for _, name := range []string{"../x", "/etc/passwd", ".oac/.gitignore", "out/secret", "out/new/deep", "inner/x", "private/.gitignore"} {
		_, _, err := d.folder.Read(t.Context(), name)
		requireCode(t, err, "file.path")
		requireCode(t, d.folder.Write(t.Context(), []workspace.Change{change("ok", ""), change(name, "x")}), "file.path")
	}
	if _, ok, err := d.folder.Read(t.Context(), "secret"); ok || err != nil {
		t.Errorf("a link to outside was read: %v %v", ok, err)
	}
	d.must(os.RemoveAll(d.path("real")))
	if files := d.load(); len(files) != 0 {
		t.Errorf("loaded %v", files)
	}
	// Writing over a link replaces the link, not what it points to.
	d.must(d.folder.Write(t.Context(), []workspace.Change{change("secret", "mine")}))
	data, err := os.ReadFile(filepath.Join(outside, "secret"))
	d.must(err)
	entries, err := os.ReadDir(outside)
	d.must(err)
	if string(data) != "secret" || len(entries) != 1 || d.text("secret") != "mine" {
		t.Errorf("outside changed: %q %v", data, entries)
	}
}

func revision(rev int, paths ...string) workspace.Revision {
	files := []workspace.FileChange{}
	for _, path := range paths {
		files = append(files, workspace.FileChange{Path: path, After: workspace.Hash([]byte(path))})
	}
	return workspace.Revision{Rev: rev, Action: "write", Summary: "rev " + strconv.Itoa(rev), Files: files}
}

func TestJournal_keepsRevisionsAndContents(t *testing.T) {
	d := newDesign(t)
	journal := d.folder.Journal()
	revisions, err := journal.Revisions(t.Context())
	d.must(err)
	if len(revisions) != 0 {
		t.Fatalf("new history = %v", revisions)
	}
	d.must(journal.Append(t.Context(), revision(1, "a"), [][]byte{[]byte("one"), {}}))
	d.must(journal.Append(t.Context(), revision(2, "a"), [][]byte{[]byte("one")}))

	again := d.folder.Journal()
	revisions, err = again.Revisions(t.Context())
	d.must(err)
	if len(revisions) != 2 || revisions[1].Summary != "rev 2" || revisions[0].Files[0].Path != "a" {
		t.Fatalf("revisions = %+v", revisions)
	}
	for _, text := range []string{"one", ""} {
		data, err := again.Content(t.Context(), workspace.Hash([]byte(text)))
		d.must(err)
		if data == nil || string(data) != text {
			t.Errorf("content = %q", data)
		}
	}
	for _, hash := range []string{workspace.Hash([]byte("never")), "", "../../../../etc/passwd"} {
		_, err := again.Content(t.Context(), hash)
		requireCode(t, err, "history.content")
	}
}

func TestJournal_dropsATornLastLine(t *testing.T) {
	d := newDesign(t)
	d.must(d.folder.Journal().Append(t.Context(), revision(1), nil))
	log := d.path(".oac/history/log.jsonl")
	file, err := os.OpenFile(log, os.O_APPEND|os.O_WRONLY, 0)
	d.must(err)
	_, err = file.WriteString(`{"rev":2,"act`)
	d.must(errors.Join(err, file.Close()))

	journal := d.folder.Journal()
	revisions, err := journal.Revisions(t.Context())
	d.must(err)
	d.must(journal.Append(t.Context(), revision(2), nil))
	after, err := journal.Revisions(t.Context())
	d.must(err)
	if len(revisions) != 1 || len(after) != 2 {
		t.Errorf("revisions = %d then %d", len(revisions), len(after))
	}
}

func TestJournal_staysQuickWithTenThousandRevisions(t *testing.T) {
	d := newDesign(t)
	journal := d.folder.Journal()
	for rev := range 10000 {
		d.must(journal.Append(t.Context(), revision(rev+1, "boards/a.html"), [][]byte{[]byte("same")}))
	}
	start := time.Now()
	revisions, err := journal.Revisions(t.Context())
	d.must(err)
	if took := time.Since(start); len(revisions) != 10000 || took > 500*time.Millisecond {
		t.Errorf("%d revisions in %v", len(revisions), took)
	}
	if !slices.IsSortedFunc(revisions, func(a, b workspace.Revision) int { return a.Rev - b.Rev }) {
		t.Error("out of order")
	}
}

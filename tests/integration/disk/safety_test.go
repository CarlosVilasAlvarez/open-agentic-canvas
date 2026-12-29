//go:build integration

package disk_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

func TestOpen_refusesADesignThatLeadsOutOfTheProject(t *testing.T) {
	outside, project := t.TempDir(), t.TempDir()
	design := filepath.Join(project, "design")
	if err := os.Symlink(outside, design); err != nil {
		t.Fatal(err)
	}
	_, err := disk.Open(design)
	requireCode(t, err, "file.design")
	_, err = disk.Private(design)
	requireCode(t, err, "file.design")
	if left, err := os.ReadDir(outside); err != nil || len(left) != 0 {
		t.Errorf("written outside: %v %v", left, err)
	}
}

func TestOpen_takesADesignThatLeadsElsewhereInTheProject(t *testing.T) {
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, "ui", "canvas"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("ui", "canvas"), filepath.Join(project, "design")); err != nil {
		t.Fatal(err)
	}
	if _, err := disk.Open(filepath.Join(project, "design")); err != nil {
		t.Error(err)
	}
}

func TestPrivate_followsNoLinkOutOfIt(t *testing.T) {
	d := newDesign(t)
	victim := filepath.Join(t.TempDir(), "victim")
	d.must(os.WriteFile(victim, []byte("precious"), 0o600))
	d.must(os.Symlink(victim, d.path(".oac/server.log")))
	private, err := disk.Private(d.root)
	d.must(err)
	if err := private.WriteFile("server.log", []byte("x"), 0o600); err == nil {
		t.Error("the link was followed")
	}
	d.must(os.MkdirAll(d.path(".oac/history"), 0o755))
	d.must(os.Symlink(victim, d.path(".oac/history/log.jsonl")))
	if err := d.folder.Journal().Append(t.Context(), revision(1), nil); err == nil {
		t.Error("the history followed the link")
	}
	if data, err := os.ReadFile(victim); err != nil || string(data) != "precious" {
		t.Errorf("victim: %q %v", data, err)
	}
}

func TestJournal_setsADamagedLogAsideAndKeepsWhatCanBeRead(t *testing.T) {
	d := newDesign(t)
	var reported []error
	d.folder.Report = func(err error) { reported = append(reported, err) }
	journal := d.folder.Journal()
	for rev := 1; rev <= 3; rev++ {
		d.must(journal.Append(t.Context(), revision(rev), nil))
	}
	lines := strings.SplitAfter(d.text(".oac/history/log.jsonl"), "\n")
	d.put(".oac/history/log.jsonl", lines[0]+"garbage\n"+lines[2])
	kept, err := journal.Revisions(t.Context())
	d.must(err)
	if len(kept) != 2 || kept[1].Rev != 3 || len(reported) != 1 {
		t.Fatalf("kept %+v, reported %v", kept, reported)
	}
	aside, err := filepath.Glob(d.path(".oac/history/log.damaged-*.jsonl"))
	d.must(err)
	if len(aside) != 1 || d.text(".oac/history/log.jsonl") != lines[0]+lines[2] {
		t.Errorf("set aside %v, log %q", aside, d.text(".oac/history/log.jsonl"))
	}
}

func TestFolder_tellsWhatItCannotReadAndGoesOn(t *testing.T) {
	d := newDesign(t)
	d.put("boards/a.html", "<p></p>")
	d.put("locked/b.html", "<p></p>")
	d.put("boards/c.html", "<p></p>")
	d.must(os.Chmod(d.path("boards/a.html"), 0))
	d.must(os.Chmod(d.path("locked"), 0))
	t.Cleanup(func() { _ = os.Chmod(d.path("locked"), 0o755) })
	files := d.load()
	if !files["boards/a.html"].Unreadable || !files["locked/"].Unreadable || files["boards/c.html"].Unreadable {
		t.Errorf("loaded %+v", files)
	}
	read, ok, err := d.folder.Read(t.Context(), "boards/a.html")
	if err != nil || !ok || !read.Unreadable {
		t.Errorf("read %+v %v %v", read, ok, err)
	}
	if _, err := d.folder.Changed(t.Context()); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Errorf("changed: %v", err)
	}
}

package disk_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

func TestValidate_acceptsOnlyPathsInsideTheDesign(t *testing.T) {
	for _, name := range []string{"canvas.json", "boards/cart.html", "assets/a b/é.png", "x.tmp/a"} {
		if err := disk.Validate(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{
		"", "/etc/passwd", "..", "../x", "boards/../../x", "./x", "boards/./x", "boards//x", "boards/",
		`boards\x`, "a\x00b", ".oac/history/log.jsonl", "boards/.hidden",
	} {
		var f *fault.Error
		if err := disk.Validate(name); !errors.As(err, &f) || f.Code != "file.path" || f.Kind != fault.Invalid || f.Fix == "" {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

func TestBackup_tellsEditorLeftovers(t *testing.T) {
	for name, want := range map[string]bool{
		"boards/cart.html~": true, "boards/cart.swp": true, "a.tmp": true,
		"boards/cart.html": false, "x.tmp/a.css": false,
	} {
		if disk.Backup(name) != want {
			t.Errorf("%q: want %v", name, want)
		}
	}
}

func TestWait_reportsSoonAfterTheLastEventAndNeverTooLate(t *testing.T) {
	first := time.Unix(100, 0)
	for after, want := range map[time.Duration]time.Duration{
		0:                                   disk.Quiet,
		disk.Patience - disk.Quiet:          disk.Quiet,
		disk.Patience - time.Millisecond*10: 10 * time.Millisecond,
		disk.Patience + time.Second:         0,
	} {
		if got := disk.Wait(first, first.Add(after)); got != want {
			t.Errorf("after %v: got %v, want %v", after, got, want)
		}
	}
}

func TestDigest_isTheWorkspaceHash(t *testing.T) {
	for _, text := range []string{"", "a", strings.Repeat("design", 20000)} {
		hash, size, err := disk.Digest(strings.NewReader(text))
		if err != nil || hash != workspace.Hash([]byte(text)) || size != int64(len(text)) {
			t.Errorf("%d bytes: %s %d %v", len(text), hash, size, err)
		}
	}
}

func TestUnder_findsAFileOrWhatAFolderHad(t *testing.T) {
	files := []string{"boards/a.html", "boards/b.html", "boards-old/c.html", "canvas.json"}
	for name, want := range map[string][]string{
		"canvas.json": {"canvas.json"},
		"boards":      {"boards/a.html", "boards/b.html"},
		"missing":     nil,
		".":           files,
	} {
		got := disk.Under(files, name)
		slices.Sort(got)
		want = slices.Sorted(slices.Values(want))
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", name, got, want)
		}
	}
}

func TestDifferences_listsAddedChangedAndRemoved(t *testing.T) {
	got := disk.Differences(map[string]int64{"same": 1, "changed": 1, "removed": 1}, map[string]int64{"same": 1, "changed": 2, "added": 1})
	if names := slices.Sorted(maps.Keys(got)); !slices.Equal(names, []string{"added", "changed", "removed"}) {
		t.Errorf("got %v", names)
	}
}

func TestParseLog_dropsOnlyATornLastLine(t *testing.T) {
	const good = `{"rev":1}` + "\n" + `{"rev":2}` + "\n"
	for _, tail := range []string{"", `{"rev":3`, `{"rev":3}`, "\x00\x00\n"} {
		revisions, size, err := disk.ParseLog([]byte(good + tail))
		if err != nil || len(revisions) != 2 || size != len(good) {
			t.Errorf("tail %q: %d revisions, %d bytes, %v", tail, len(revisions), size, err)
		}
	}
	if _, _, err := disk.ParseLog([]byte("broken\n" + good)); err == nil {
		t.Error("a broken line before others was accepted")
	}
}

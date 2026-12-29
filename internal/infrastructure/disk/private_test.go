package disk_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/disk"
)

func TestReadPrivate(t *testing.T) {
	project := t.TempDir()
	design := filepath.Join(project, "design")
	if _, err := disk.ReadPrivate(design, "a"); !errors.Is(err, fs.ErrNotExist) {
		t.Error(err)
	}
	if _, err := os.Stat(design); !errors.Is(err, fs.ErrNotExist) {
		t.Error("reading created the folder")
	}
	private := filepath.Join(design, ".oac")
	secret := filepath.Join(project, "secret")
	err := errors.Join(
		os.MkdirAll(private, 0o755), os.WriteFile(secret, []byte("secret"), 0o600), os.WriteFile(filepath.Join(private, "a"), []byte("own"), 0o600),
		os.Symlink(secret, filepath.Join(private, "out")), os.Symlink("a", filepath.Join(private, "in")),
	)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := disk.ReadPrivate(design, "a"); err != nil || string(data) != "own" {
		t.Errorf("%q %v", data, err)
	}
	for _, name := range []string{"out", "in"} {
		if data, err := disk.ReadPrivate(design, name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: %q %v", name, data, err)
		}
	}
	outside := filepath.Join(t.TempDir(), "design")
	if err := os.Symlink(design, outside); err != nil {
		t.Fatal(err)
	}
	if data, err := disk.ReadPrivate(outside, "a"); err == nil {
		t.Errorf("a design that leads out of its project gave %q", data)
	}
}

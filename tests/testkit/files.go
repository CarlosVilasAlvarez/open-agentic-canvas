package testkit

import (
	"os"
	"path/filepath"
	"testing"
)

func Write(t testing.TB, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func WriteDesign(t testing.TB, root, name, text string) {
	t.Helper()
	Write(t, filepath.Join(root, "design", name), text)
}

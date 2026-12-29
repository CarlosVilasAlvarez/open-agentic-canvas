package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFetchFor_onlyAPageOfThisComputerBringsItsFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("internal"))
	}))
	t.Cleanup(server.Close)
	if data, _, err := (downloader{}).FetchFor(t.Context(), server.URL+"/page", server.URL+"/a"); err != nil || string(data) != "internal" {
		t.Errorf("its own page: %q %v", data, err)
	}
	for _, page := range []string{"", "https://example.com/"} {
		if data, _, err := (downloader{}).FetchFor(t.Context(), page, server.URL+"/a"); err == nil {
			t.Errorf("%q brought %q", page, data)
		}
	}
}

func TestOnlyPublic(t *testing.T) {
	for address, public := range map[string]bool{
		"8.8.8.8:443": true, "[2001:4860:4860::8888]:443": true, "127.0.0.1:80": false, "[::1]:80": false, "10.0.0.1:80": false,
		"192.168.1.1:80": false, "169.254.169.254:80": false, "100.100.1.1:80": false, "[::ffff:127.0.0.1]:80": false, "0.0.0.0:80": false,
	} {
		if err := onlyPublic("tcp", address, nil); (err == nil) != public {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestOwnFiles_deletesTheOldestPastTheLimit(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	own := ownFiles{root}
	for i, name := range []string{"old", "middle", "new"} {
		if err := own.save("thumbs/"+name, make([]byte, 10)); err != nil {
			t.Fatal(err)
		}
		then := time.Now().Add(time.Duration(i-3) * time.Hour)
		if err := os.Chtimes(filepath.Join(dir, "thumbs", name), then, then); err != nil {
			t.Fatal(err)
		}
	}
	if err := own.trim(thumbs, 25); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(filepath.Join(dir, "thumbs"))
	if err != nil || len(left) != 2 || left[0].Name() != "middle" || left[1].Name() != "new" {
		t.Errorf("%v %v", left, err)
	}
}

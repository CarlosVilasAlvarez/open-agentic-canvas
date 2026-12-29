package app

import (
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFetchFor_reachesTheLocalNetworkOnlyWhereThePageCameFrom(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("internal"))
	}))
	t.Cleanup(server.Close)
	for _, from := range []string{"127.0.0.1", "::1"} {
		if data, _, err := (downloader{}).FetchFor(t.Context(), from, server.URL+"/a"); err != nil || string(data) != "internal" {
			t.Errorf("a page of this computer, %s: %q %v", from, data, err)
		}
	}
	// A site can point its own name here after it has sent the page.
	renamed := strings.Replace(server.URL, "127.0.0.1", "localhost", 1)
	for _, from := range []string{"", "8.8.8.8", "192.168.1.5"} {
		if data, _, err := (downloader{}).FetchFor(t.Context(), from, renamed+"/a"); err == nil {
			t.Errorf("a page of %q brought %q", from, data)
		}
	}
}

func TestPublicOr(t *testing.T) {
	for address, public := range map[string]bool{
		"8.8.8.8:443": true, "[2001:4860:4860::8888]:443": true, "127.0.0.1:80": false, "[::1]:80": false, "10.0.0.1:80": false,
		"192.168.1.1:80": false, "169.254.169.254:80": false, "100.100.1.1:80": false, "[::ffff:127.0.0.1]:80": false, "0.0.0.0:80": false,
	} {
		if err := publicOr(netip.Addr{})("tcp", address, nil); (err == nil) != public {
			t.Errorf("%s: %v", address, err)
		}
	}
	to := publicOr(netip.MustParseAddr("192.168.1.5"))
	if err := to("tcp", "192.168.1.5:80", nil); err != nil {
		t.Error(err)
	}
	if to("tcp", "192.168.1.6:80", nil) == nil || to("tcp", "127.0.0.1:80", nil) == nil {
		t.Error("reached another computer")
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

func TestOwnFiles_makeRoomWhenAFontArrives(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	own := ownFiles{root}
	if err := own.SaveFont(t.Context(), "old", nil); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "fonts", "old")
	then := time.Now().Add(-time.Hour)
	// A file with a hole takes no room on the disk.
	if err := errors.Join(os.Truncate(old, mostKept), os.Chtimes(old, then, then)); err != nil {
		t.Fatal(err)
	}
	if err := own.SaveFont(t.Context(), "new", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if _, there, err := own.LoadFont(t.Context(), "new"); !there || err != nil {
		t.Error(there, err)
	}
	if _, err := os.Stat(old); !errors.Is(err, fs.ErrNotExist) {
		t.Error("the old font is still there:", err)
	}
}

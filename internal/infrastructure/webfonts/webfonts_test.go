package webfonts_test

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/webfonts"
)

type web struct {
	asked atomic.Int32
	last  atomic.Value
	err   error
	body  string
}

func (w *web) Fetch(_ context.Context, address string) (data []byte, kind string, err error) {
	w.asked.Add(1)
	w.last.Store(address)
	return []byte(cmp.Or(w.body, "src:url(https://fonts.gstatic.com/s/a.woff2)")), "text/css", w.err
}

type files struct{ sync.Map }

func (f *files) LoadFont(_ context.Context, name string) ([]byte, bool, error) {
	data, ok := f.Load(name)
	if !ok {
		return nil, false, nil
	}
	return data.([]byte), true, nil
}

func (f *files) SaveFont(_ context.Context, name string, data []byte) error {
	f.Store(name, data)
	return nil
}

// opened returns a store and the address of its fonts, which only its own pages know.
func opened(t *testing.T, remote *web, kept *files) (store *webfonts.Store, at string) {
	t.Helper()
	store = webfonts.New(remote, kept)
	link := store.Localize("(https://fonts.googleapis.com/")
	at, ok := strings.CutSuffix(strings.TrimPrefix(link, "("+webfonts.Path), "css/")
	if !ok || len(at) < 20 {
		t.Fatal(link)
	}
	return store, at
}

func TestLocalize_onlyTouchesLinksToTheService(t *testing.T) {
	store, at := opened(t, &web{}, &files{})
	got := store.Localize(`@import url("https://fonts.googleapis.com/css2?family=A"); <p>see https://fonts.googleapis.com/</p> url(https://a.test/)`)
	want := `@import url("/_fonts/` + at + `css/css2?family=A"); <p>see https://fonts.googleapis.com/</p> url(https://a.test/)`
	if got != want {
		t.Error(got)
	}
}

func TestLocalize_hidesSemicolonsThatProxiesDrop(t *testing.T) {
	store, at := opened(t, &web{}, &files{})
	got := store.Localize(`<link href="https://fonts.googleapis.com/css2?family=A:wght@400;700&amp;family=B"><style>@import url(https://fonts.googleapis.com/css2?family=A:wght@400;700&family=B);</style>`)
	want := `<link href="/_fonts/` + at + `css/css2?family=A:wght@400%3B700&amp;family=B"><style>@import url(/_fonts/` + at + `css/css2?family=A:wght@400%3B700&family=B);</style>`
	if got != want {
		t.Error(got)
	}
}

func TestGet_downloadsOnceAndPointsToItself(t *testing.T) {
	remote := &web{}
	store, at := opened(t, remote, &files{})
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			data, kind, err := store.Get(t.Context(), at+"css/css2?family=A:wght@400;500")
			if err != nil || kind != "text/css; charset=utf-8" || string(data) != "src:url(../files/s/a.woff2)" {
				t.Error(string(data), kind, err)
			}
		})
	}
	all.Wait()
	if _, _, err := store.Get(t.Context(), at+"css/css2?family=A:wght@400%3B500"); err != nil {
		t.Error(err)
	}
	if remote.asked.Load() != 1 || remote.last.Load() != "https://fonts.googleapis.com/css2?family=A:wght@400;500" {
		t.Error(remote.asked.Load(), remote.last.Load())
	}
}

func TestGet_passesFailuresOn(t *testing.T) {
	remote := &web{err: errors.New("offline")}
	store, at := opened(t, remote, &files{})
	for want := int32(1); want < 3; want++ {
		if _, _, err := store.Get(t.Context(), at+"files/s/a.woff2"); err == nil || remote.asked.Load() != want {
			t.Error("a failure was kept")
		}
	}
}

func TestGet_downloadsOnlyFontsAndOnlyForItsOwnPages(t *testing.T) {
	remote := &web{}
	store, at := opened(t, remote, &files{})
	_, another := opened(t, remote, &files{})
	for _, name := range []string{
		at + "css/x", at + "css/css2", at + "files/other/a", at + "css/", at + "other/s/a", at + "evil.test/x", at,
		"css/css2?family=A", "/css/css2?family=A", another + "css/css2?family=A", another + "files/s/a.woff2",
	} {
		if _, _, err := store.Get(t.Context(), name); err == nil {
			t.Errorf("%s was given", name)
		}
	}
	if remote.asked.Load() != 0 {
		t.Error("something was downloaded")
	}
}

func TestGet_saysTheTypeOfTheFontItself(t *testing.T) {
	for _, c := range []struct{ name, data, want string }{
		{"files/s/a.woff2?v=1", "wOF2....", "font/woff2"},
		{"files/l/font?kit=abc&v=v20", "wOF2....", "font/woff2"},
		{"files/s/a.ttf", "\x00\x01\x00\x00....", "font/ttf"},
		{"files/s/a.woff2", "<script>alert(1)</script>", "application/octet-stream"},
	} {
		store, at := opened(t, &web{body: c.data}, &files{})
		if _, kind, err := store.Get(t.Context(), at+c.name); err != nil || kind != c.want {
			t.Errorf("%s: %s %v", c.name, kind, err)
		}
	}
}

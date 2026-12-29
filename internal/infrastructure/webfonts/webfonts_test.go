package webfonts_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/webfonts"
)

type web struct {
	asked atomic.Int32
	last  atomic.Value
	err   error
}

func (w *web) Fetch(_ context.Context, address string) (data []byte, kind string, err error) {
	w.asked.Add(1)
	w.last.Store(address)
	return []byte("src:url(https://fonts.gstatic.com/s/a.woff2)"), "text/css", w.err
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

func TestLocalize_onlyTouchesLinksToTheService(t *testing.T) {
	got := webfonts.Localize(`@import url("https://fonts.googleapis.com/css2?family=A"); <p>see https://fonts.googleapis.com/</p> url(https://a.test/)`)
	want := `@import url("/_fonts/css/css2?family=A"); <p>see https://fonts.googleapis.com/</p> url(https://a.test/)`
	if got != want {
		t.Error(got)
	}
}

func TestLocalize_hidesSemicolonsThatProxiesDrop(t *testing.T) {
	got := webfonts.Localize(`<link href="https://fonts.googleapis.com/css2?family=A:wght@400;700&amp;family=B"><style>@import url(https://fonts.googleapis.com/css2?family=A:wght@400;700&family=B);</style>`)
	want := `<link href="/_fonts/css/css2?family=A:wght@400%3B700&amp;family=B"><style>@import url(/_fonts/css/css2?family=A:wght@400%3B700&family=B);</style>`
	if got != want {
		t.Error(got)
	}
}

func TestGet_downloadsOnceAndPointsToItself(t *testing.T) {
	remote := &web{}
	store := webfonts.New(remote, &files{})
	var all sync.WaitGroup
	for range 8 {
		all.Go(func() {
			data, kind, err := store.Get(t.Context(), "css/css2?family=A:wght@400;500")
			if err != nil || kind != "text/css; charset=utf-8" || string(data) != "src:url(/_fonts/files/s/a.woff2)" {
				t.Error(string(data), kind, err)
			}
		})
	}
	all.Wait()
	if _, _, err := store.Get(t.Context(), "css/css2?family=A:wght@400%3B500"); err != nil {
		t.Error(err)
	}
	if remote.asked.Load() != 1 || remote.last.Load() != "https://fonts.googleapis.com/css2?family=A:wght@400;500" {
		t.Error(remote.asked.Load(), remote.last.Load())
	}
}

func TestGet_refusesOtherHostsAndPassesFailuresOn(t *testing.T) {
	remote := &web{err: errors.New("offline")}
	store := webfonts.New(remote, &files{})
	if _, _, err := store.Get(t.Context(), "evil.test/x"); err == nil || remote.asked.Load() != 0 {
		t.Error("asked another host")
	}
	for want := int32(1); want < 3; want++ {
		if _, _, err := store.Get(t.Context(), "files/s/a.woff2"); err == nil || remote.asked.Load() != want {
			t.Error("a failure was kept")
		}
	}
}

func TestGet_onlyAsksForFonts(t *testing.T) {
	remote := &web{}
	store := webfonts.New(remote, &files{})
	for _, name := range []string{"css/x", "css/css2", "files/other/a", "css/", "other/s/a"} {
		if _, _, err := store.Get(t.Context(), name); err == nil {
			t.Errorf("%s was given", name)
		}
	}
	if remote.asked.Load() != 0 {
		t.Error("something was downloaded")
	}
}

//go:build integration

package chromium_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/chromium"
)

const simple = `<!doctype html><meta name="viewport" content="width=device-width">
<style>body{margin:0;background:#fff}#box{width:100px;height:100px;background:#f00}#far{position:absolute;top:2000px;width:100px;height:100px;background:#00f}</style>
<div id="box"></div><div id="far"></div>`

var sites = map[string]string{
	"/":     simple,
	"/bare": `<!doctype html><style>body{margin:0}</style><p>clear</p>`,
	"/broken": `<!doctype html><img src="/missing.png"><img src="/missing.png" loading="lazy">
<script>console.error("bad thing", 42); console.error("bad thing", 42); fetch("http://127.0.0.1:1/refused").catch(()=>{}); throw new Error("boom")</script>`,
	"/motion": `<!doctype html><script>var reduced = matchMedia("(prefers-reduced-motion: reduce)").matches</script>`,
	"/frames": `<!doctype html><script>var frames = 0; (function tick(){ frames++; requestAnimationFrame(tick) })()</script>`,
	"/dialog": `<!doctype html><script>alert("stop")</script><p>went on</p>`,
	"/loop":   `<!doctype html><script>for(;;){}</script>`,
}

func serve(t *testing.T) string {
	t.Helper()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hang" {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			return
		}
		body, found := sites[r.URL.Path]
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})
	return server.URL
}

func start(t *testing.T, options chromium.Options) *chromium.Browser {
	t.Helper()
	options.Binary = os.Getenv("OAC_CHROMIUM")
	b := chromium.New(options)
	t.Cleanup(func() {
		if err := b.Close(); err != nil {
			t.Error(err)
		}
	})
	return b
}

func context30(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func open(t *testing.T, b *chromium.Browser, spec ports.PageSpec) ports.Page {
	t.Helper()
	if spec.Width == 0 {
		spec.Width, spec.Height = 390, 844
	}
	p, err := b.Open(context30(t), spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func shoot(t *testing.T, p ports.Page, shot ports.Shot) []byte {
	t.Helper()
	data, err := p.Screenshot(context30(t), shot)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func decode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func checkPixel(t *testing.T, img image.Image, width, height, x, y int, want [4]uint32) {
	t.Helper()
	if got := img.Bounds().Size(); got != image.Pt(width, height) {
		t.Fatalf("size %v, want %dx%d", got, width, height)
	}
	r, g, b, a := img.At(x, y).RGBA()
	if got := [4]uint32{r >> 8, g >> 8, b >> 8, a >> 8}; got != want {
		t.Fatalf("pixel %d,%d is %v, want %v", x, y, got, want)
	}
}

var (
	red  = [4]uint32{255, 0, 0, 255}
	blue = [4]uint32{0, 0, 255, 255}
)

func TestScreenshot_hasTheSizeAndColoursOfThePage(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{})
	p := open(t, b, ports.PageSpec{URL: url})
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{})), 390, 844, 50, 50, red)
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{Scale: 0.5})), 195, 422, 25, 25, red)
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{Clip: &ports.Rect{Width: 100, Height: 50}})), 100, 50, 10, 10, red)
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{Clip: &ports.Rect{Y: 2000, Width: 100, Height: 100}})), 100, 100, 50, 50, blue)
	webp := shoot(t, p, ports.Shot{Format: "webp", Quality: 60})
	if len(webp) < 12 || string(webp[8:12]) != "WEBP" {
		t.Fatal("not a WebP picture")
	}
	if err := p.Resize(context30(t), 200, 300); err != nil {
		t.Fatal(err)
	}
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{})), 200, 300, 50, 50, red)

	double := open(t, b, ports.PageSpec{URL: url, Scale: 2})
	checkPixel(t, decode(t, shoot(t, double, ports.Shot{})), 780, 1688, 150, 150, red)
	checkPixel(t, decode(t, shoot(t, double, ports.Shot{Clip: &ports.Rect{Width: 100, Height: 100}, Scale: 0.5})), 100, 100, 50, 50, red)
}

func TestScreenshot_refusesAPictureOverTheLimitsOfItsFormat(t *testing.T) {
	p := open(t, start(t, chromium.Options{}), ports.PageSpec{URL: serve(t)})
	clip := &ports.Rect{Width: 100, Height: 17000}
	if data, err := p.Screenshot(context30(t), ports.Shot{Format: "webp", Quality: 60, Clip: clip}); err == nil {
		t.Errorf("got %d bytes and no error", len(data))
	}
}

func TestScreenshot_canLeaveOutTheBackgroundOnce(t *testing.T) {
	b := start(t, chromium.Options{})
	p := open(t, b, ports.PageSpec{URL: serve(t) + "/bare"})
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{Transparent: true})), 390, 844, 300, 500, [4]uint32{})
	checkPixel(t, decode(t, shoot(t, p, ports.Shot{})), 390, 844, 300, 500, [4]uint32{255, 255, 255, 255})
}

func TestEvaluate_decodesValuesPromisesAndExceptions(t *testing.T) {
	b := start(t, chromium.Options{})
	p := open(t, b, ports.PageSpec{URL: serve(t)})
	var value struct{ A []int }
	if err := p.Evaluate(context30(t), `({a:[1,2]})`, &value); err != nil || !slices.Equal(value.A, []int{1, 2}) {
		t.Fatal(value, err)
	}
	var text string
	if err := p.Evaluate(context30(t), `new Promise(r => setTimeout(() => r("later"), 10))`, &text); err != nil || text != "later" {
		t.Fatal(text, err)
	}
	if err := p.Evaluate(context30(t), `undefined`, &text); err != nil {
		t.Fatal(err)
	}
	for expression, message := range map[string]string{
		`(() => { throw new TypeError("nope") })()`: "TypeError: nope",
		`Promise.reject("plain")`:                   "plain",
	} {
		var script *chromium.ScriptError
		if err := p.Evaluate(context30(t), expression, nil); !errors.As(err, &script) || script.Message != message {
			t.Fatal(expression, err)
		}
	}
	p.Close()
	var closed *chromium.ClosedPageError
	if err := p.Evaluate(context30(t), `1`, nil); !errors.As(err, &closed) {
		t.Fatal(err)
	}
}

func TestProblems_listsExceptionsConsoleErrorsAndFailedRequestsOnce(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{Pages: 1})
	p := open(t, b, ports.PageSpec{URL: url + "/broken"})
	time.Sleep(200 * time.Millisecond)
	got := p.Problems()
	for _, want := range []string{"HTTP 404: /missing.png", "console error: bad thing 42", "exception: Error: boom", "request failed: /refused"} {
		found := 0
		for _, problem := range got {
			if strings.HasPrefix(problem, want) {
				found++
			}
		}
		if found != 1 {
			t.Errorf("%q appears %d times in %q", want, found, got)
		}
	}
	p.Close()
	if clean := open(t, b, ports.PageSpec{URL: url}).Problems(); len(clean) != 0 {
		t.Fatal(clean)
	}
}

func TestOpen_emulatesReducedMotionAndForgetsIt(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{Pages: 1})
	for _, want := range []bool{true, false} {
		p := open(t, b, ports.PageSpec{URL: url + "/motion", ReducedMotion: want})
		var reduced bool
		if err := p.Evaluate(context30(t), `reduced`, &reduced); err != nil || reduced != want {
			t.Fatal(reduced, err)
		}
		p.Close()
	}
}

func TestOpen_dismissesDialogs(t *testing.T) {
	b := start(t, chromium.Options{})
	open(t, b, ports.PageSpec{URL: serve(t) + "/dialog"})
}

func TestPDF_printsThePage(t *testing.T) {
	b := start(t, chromium.Options{})
	data, err := open(t, b, ports.PageSpec{URL: serve(t)}).PDF(context30(t))
	if err != nil || !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatal(len(data), err)
	}
}

func TestOpen_keepsFourPagesDrawingAtOnce(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{})
	var pages []ports.Page
	for range 4 {
		pages = append(pages, open(t, b, ports.PageSpec{URL: url + "/frames"}))
	}
	var wait sync.WaitGroup
	for _, p := range pages {
		wait.Go(func() {
			var drawn int
			err := p.Evaluate(context30(t), `new Promise(r => { const from = frames; setTimeout(() => r(frames - from), 500) })`, &drawn)
			if err != nil || drawn < 15 {
				t.Error("frames in half a second:", drawn, err)
			}
			if _, err := p.Screenshot(context30(t), ports.Shot{}); err != nil {
				t.Error(err)
			}
		})
	}
	wait.Wait()
}

func TestOpen_waitsForAFreeTabUntilTheContextEnds(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{Pages: 1})
	held := open(t, b, ports.PageSpec{URL: url})
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := b.Open(ctx, ports.PageSpec{URL: url, Width: 10, Height: 10}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	held.Close()
	open(t, b, ports.PageSpec{URL: url})
}

func TestOpen_freesTheTabWhenCancelled(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{Pages: 1})
	ctx, cancel := context.WithTimeout(context30(t), time.Second)
	defer cancel()
	if _, err := b.Open(ctx, ports.PageSpec{URL: url + "/hang", Width: 10, Height: 10}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	p := open(t, b, ports.PageSpec{URL: url})
	busy, stop := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer stop()
	if err := p.Evaluate(busy, `for(;;){}`, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	p.Close()
	checkPixel(t, decode(t, shoot(t, open(t, b, ports.PageSpec{URL: url}), ports.Shot{})), 390, 844, 50, 50, red)
}

func TestOpen_reportsAnUnreachableAddress(t *testing.T) {
	b := start(t, chromium.Options{})
	_, err := b.Open(context30(t), ports.PageSpec{URL: "http://127.0.0.1:1/x", Width: 10, Height: 10})
	var navigation *chromium.NavigationError
	if !errors.As(err, &navigation) || navigation.Path != "/x" {
		t.Fatal(err)
	}
}

func TestServedBy_isWhoSentThePageThatIsShown(t *testing.T) {
	b := start(t, chromium.Options{})
	// It asks for another address, which answers without replacing the page.
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/none" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<p>shown</p>`)
	}))
	t.Cleanup(site.Close)
	p := open(t, b, ports.PageSpec{URL: site.URL})
	if got := p.ServedBy(); got != "127.0.0.1" {
		t.Errorf("served by %q", got)
	}
	blank := open(t, b, ports.PageSpec{URL: "about:blank"})
	elsewhere := `new Promise(done => { location.href = ` + strconv.Quote(site.URL+"/none") + `; setTimeout(done, 300); })`
	if err := blank.Evaluate(context30(t), elsewhere, nil); err != nil {
		t.Fatal(err)
	}
	if got := blank.ServedBy(); got != "" {
		t.Errorf("a page that nobody sent says %q", got)
	}
}

func processes(t *testing.T, dir string) []int {
	t.Helper()
	entries, err := os.ReadDir("/proc")
	if err != nil {
		t.Fatal(err)
	}
	var found []int
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		line, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err == nil && bytes.Contains(line, []byte(dir)) {
			found = append(found, pid)
		}
	}
	return found
}

func checkGone(t *testing.T, dir string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for len(processes(t, dir)) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("Chromium processes are still running:", processes(t, dir))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestBrowser_recoversAfterTheProcessIsKilled(t *testing.T) {
	url := serve(t)
	dir := t.TempDir()
	b := start(t, chromium.Options{UserDataDir: dir})
	p := open(t, b, ports.PageSpec{URL: url})
	inFlight := make(chan error, 1)
	go func() { inFlight <- p.Evaluate(context30(t), `new Promise(() => {})`, nil) }()
	time.Sleep(100 * time.Millisecond)
	for _, pid := range processes(t, dir) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	var lost *fault.Error
	if err := <-inFlight; !errors.As(err, &lost) || lost.Code != "browser.crashed" {
		t.Fatal(err)
	}
	p.Close()
	open(t, b, ports.PageSpec{URL: url}).Close()
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	checkGone(t, dir)
}

func TestBrowser_stopsWhenIdleAndStartsAgain(t *testing.T) {
	url := serve(t)
	dir := t.TempDir()
	b := start(t, chromium.Options{UserDataDir: dir, IdleTimeout: 100 * time.Millisecond})
	open(t, b, ports.PageSpec{URL: url}).Close()
	checkGone(t, dir)
	open(t, b, ports.PageSpec{URL: url})
}

func TestBrowser_removesItsTemporaryProfile(t *testing.T) {
	temporary := t.TempDir()
	t.Setenv("TMPDIR", temporary)
	b := start(t, chromium.Options{})
	open(t, b, ports.PageSpec{URL: "about:blank"}).Close()
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(temporary)
	if err != nil || slices.ContainsFunc(left, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), "oac-") }) {
		t.Fatal(left, err)
	}
	checkGone(t, temporary)
	var closed *fault.Error
	_, err = b.Open(context30(t), ports.PageSpec{URL: "about:blank", Width: 10, Height: 10})
	if !errors.As(err, &closed) || closed.Code != "browser.closed" {
		t.Fatal(err)
	}
}

func TestOpen_explainsAMissingOrBrokenBinary(t *testing.T) {
	for binary, code := range map[string]string{"/nonexistent/chromium": "browser.missing", "/bin/false": "browser.start"} {
		b := chromium.New(chromium.Options{Binary: binary})
		_, err := b.Open(context30(t), ports.PageSpec{URL: "about:blank", Width: 10, Height: 10})
		var missing *fault.Error
		if !errors.As(err, &missing) || missing.Code != code || missing.Kind != fault.Unavailable {
			t.Error(binary, err)
		}
		_ = b.Close()
	}
}

func TestPage_givesUpOnAPageThatNeverAnswers(t *testing.T) {
	url := serve(t)
	b := start(t, chromium.Options{Pages: 1, PageLimit: time.Second})
	ctx := context30(t)
	_, err := b.Open(ctx, ports.PageSpec{URL: url + "/loop", Width: 200, Height: 200})
	requireTimeout(t, err)
	page := open(t, b, ports.PageSpec{URL: url + "/"})
	requireTimeout(t, page.Evaluate(ctx, "for(;;){}", nil))
	page.Close()
	again := open(t, b, ports.PageSpec{URL: url + "/"})
	var sum int
	if err := again.Evaluate(ctx, "1+1", &sum); err != nil || sum != 2 {
		t.Errorf("the next page: %d %v", sum, err)
	}
	again.Close()
}

func requireTimeout(t *testing.T, err error) {
	t.Helper()
	var f *fault.Error
	if !errors.As(err, &f) || f.Code != "browser.timeout" || f.Kind != fault.Unavailable {
		t.Fatalf("got %v", err)
	}
}

//go:build integration

// Package rendering_test checks the rendering feature against a real Chromium.
package rendering_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/reading"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/rendering"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/chromium"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/webassets"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/testdoubles"
	"github.com/carlosvilasalvarez/open-agentic-canvas/tests/testkit"
)

const tokens = `{"color":{"ink":"#111111","paper":"#ffffff","accent":"#1d46c4"},"space":{"4":"16px"},
"radius":{"control":"8px"},"text":{"body":{"size":"16px"},"title":{"size":"28px","weight":700}}}`

const cleanBoard = `<script type="application/json" data-state>{"status":{"values":["idle","error"],"default":"idle"}}</script>
<style>
.page{padding:var(--space-4);display:grid;gap:var(--space-4);color:var(--color-ink);background:var(--color-paper);min-height:100vh;align-content:start}
.pay{min-height:56px;border:0;border-radius:var(--radius-control);background:var(--color-accent);color:var(--color-paper)}
.spin{width:20px;height:20px;background:var(--color-accent);animation:turn 1s linear infinite}
.more{display:block;padding:var(--space-4) 0}
@keyframes turn{to{transform:rotate(1turn)}}
@media (prefers-reduced-motion: reduce){.spin{animation:none}}
.badge{position:relative;justify-self:start}
.badge span{position:absolute;right:0;top:0;background:var(--color-ink);color:var(--color-paper)}
</style>
<main class="page">
  <h1 class="text-title">Your cart</h1>
  <h2>Items</h2>
  <label>Email <input type="email" style="min-height:44px"></label>
  <p>Read the <a href="board:clean">terms</a> first.</p>
  <img src="assets/dot.svg" alt="A dot" width="20" height="20">
  <img src="assets/dot.svg" alt="" width="20" height="20">
  <div class="spin" role="img" aria-label="Loading"></div>
  <p data-if="status == 'error'" role="alert">Declined</p>
  <button class="pay text-body" data-id="pay">Pay now</button>
  <button class="pay badge" data-id="bag" style="min-width:80px">Bag<span>2</span></button>
</main>`

const brokenBoard = `<style>
.page{padding:16px;background:#fff;color:#111}
.clip{width:80px;overflow:hidden;white-space:nowrap}
.pale{color:#aaaaaa}
.small{width:20px;height:20px;border:0;padding:0}
.a{position:relative;top:24px}
.tiny{font-size:9px}
.spin{width:20px;height:20px;animation:turn 1s linear infinite;background:#111}
.hidden-box{height:30px;overflow:hidden;width:200px}
.hidden-box p{margin:10px 0 0;line-height:40px}
@keyframes turn{to{transform:rotate(1turn)}}
</style>
<main class="page">
  <h1 data-id="title">Title</h1>
  <h3 data-id="jump">Jumped</h3>
  <div class="clip" data-id="clipped">This sentence is far too long for it</div>
  <p class="pale" data-id="pale">Hard to read</p>
  <button class="small" data-id="small">x</button>
  <button style="width:60px;height:60px" data-id="nameless"><svg width="10" height="10"></svg></button>
  <input data-id="unlabelled" style="height:48px">
  <img data-id="broken" src="assets/none.png" alt="Missing" width="30" height="30">
  <p class="tiny" data-id="fine">Fine print</p>
  <div class="spin" data-id="spinner"></div>
  <div class="hidden-box" data-id="box"><p data-id="cut">Half of this line is cut</p></div>
  <p data-id="under" style="margin:0">Underneath this</p>
  <p data-id="over" style="margin:-20px 0 0">Over the other</p>
  <div data-id="wide" style="width:500px;height:10px;background:#111"></div>
</main>`

var design = map[string]string{
	"tokens.json":        tokens,
	"assets/dot.svg":     `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><circle cx="10" cy="10" r="8"/></svg>`,
	"boards/clean.html":  cleanBoard,
	"boards/broken.html": brokenBoard,
	"boards/tall.html":   `<main style="height:1700px;background:#eee">Tall</main>`,
	"boards/tower.html":  `<main style="height:20000px;background:#eee"><div style="height:19000px">Tower</div><div style="height:1000px;background:#00f"></div></main>`,
	"boards/moving.html": `<style>@keyframes slide{from{transform:translateX(0)}to{transform:translateX(200px)}}
.dot{width:40px;height:40px;background:#f00;animation:slide 1s linear forwards}
@media (prefers-reduced-motion: reduce){.dot{animation:none}}</style><div class="dot" data-id="dot"></div>`,
	"boards/stuck.html": `<script>delete window.__oac</script><main>Stuck</main>`,
	"canvas.json": `{"pages":[{"id":"main","sections":[{"id":"s","frames":[
{"id":"clean","board":"clean","size":"phone"},{"id":"broken","board":"broken","size":"phone"},
{"id":"tall","board":"tall","size":"390xauto"},{"id":"tower","board":"tower","size":"390xauto"},{"id":"moving","board":"moving","size":"phone"}]}]}]}`,
}

func start(t *testing.T) (*rendering.Service, *testdoubles.PictureStore, *workspace.Workspace) {
	t.Helper()
	return startWith(t, design)
}

func startWith(t *testing.T, files map[string]string) (*rendering.Service, *testdoubles.PictureStore, *workspace.Workspace) {
	t.Helper()
	space, _, err := testdoubles.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	browser := chromium.New(chromium.Options{Binary: os.Getenv("OAC_CHROMIUM")})
	t.Cleanup(func() {
		if err := browser.Close(); err != nil {
			t.Error(err)
		}
	})
	server := httptest.NewServer(testkit.Boards(space))
	t.Cleanup(server.Close)
	scripts, err := fs.ReadFile(webassets.Files(), "inspect.js")
	if err != nil {
		t.Fatal("run `make web` first: ", err)
	}
	store := &testdoubles.PictureStore{}
	service := rendering.New(rendering.Deps{
		Workspace: space, Browser: browser, BaseURL: func() string { return server.URL }, Scripts: string(scripts),
		Shots: store, Files: store, Thumbnails: store, Report: func(err error) { t.Error(err) },
	})
	return service, store, space
}

func deadline(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	return ctx
}

func findings(t *testing.T, service *rendering.Service, target string) []string {
	t.Helper()
	out, err := service.Check(deadline(t), rendering.CheckInput{Target: target})
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, p := range out.Problems {
		if p.ID != "" {
			found = append(found, p.Rule+" "+p.ID)
		} else if p.Rule != "raw-color" && p.Rule != "raw-size" {
			found = append(found, p.Rule)
		}
	}
	slices.Sort(found)
	t.Log(out.Text())
	return found
}

func TestCheck_aCleanBoardHasNoProblems(t *testing.T) {
	service, _, _ := start(t)
	if found := findings(t, service, "clean"); len(found) != 0 {
		t.Errorf("got %q", found)
	}
}

func TestCheck_aBrokenBoardHasExactlyTheExpectedProblems(t *testing.T) {
	service, _, _ := start(t)
	want := []string{
		"broken-asset",
		"broken-image broken/broken",
		"content-overflow broken/cut",
		"content-overflow broken/wide",
		"contrast broken/pale",
		"missing-name broken/nameless",
		"heading-order broken/jump",
		"missing-label broken/unlabelled",
		"overlap broken/over",
		"reduced-motion broken/spinner",
		"text-clipped broken/clipped",
		"tiny-text broken/fine",
		"touch-target broken/small",
	}
	slices.Sort(want)
	found := findings(t, service, "broken")
	if !slices.Equal(found, want) {
		t.Errorf("got  %q\nwant %q", found, want)
	}
}

func TestInspect_measuresTheFrameAndNamesTokens(t *testing.T) {
	service, _, _ := start(t)
	out, err := service.Inspect(deadline(t), rendering.InspectInput{Target: "clean"})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	t.Log(text)
	for _, want := range []string{
		"clean 390x", "pay  button \"Pay now\"  16,", "bg accent", "radius control", "color paper", "text body",
		"pad space-4", "animation clean/div-loading turn", "media: @media (prefers-reduced-motion: reduce)",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q", want)
		}
	}
}

func pngSize(t *testing.T, data []byte) (int, int) {
	t.Helper()
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return config.Width, config.Height
}

func TestScreenshot_takesFramesElementsAndMoments(t *testing.T) {
	service, _, _ := start(t)
	for _, c := range []struct {
		in            rendering.ScreenshotInput
		width, height int
	}{
		{rendering.ScreenshotInput{Target: "clean", Scale: 2}, 780, 1688},
		{rendering.ScreenshotInput{Target: "tall"}, 390, 1700},
		{rendering.ScreenshotInput{Target: "moving/dot"}, 40, 40},
	} {
		out, err := service.Screenshot(deadline(t), c.in)
		if err != nil {
			t.Fatal(err)
		}
		width, height := pngSize(t, out.Pictures()[0].Data)
		if width != c.width || height != c.height {
			t.Errorf("%s: %dx%d, want %dx%d", c.in.Target, width, height, c.width, c.height)
		}
	}
	at := rendering.ScreenshotInput{Target: "moving", At: []float64{0, 500, 500}}
	out, err := service.Screenshot(deadline(t), at)
	if err != nil {
		t.Fatal(err)
	}
	pictures := out.Pictures()
	if bytes.Equal(pictures[0].Data, pictures[1].Data) || !bytes.Equal(pictures[1].Data, pictures[2].Data) {
		t.Error("the moments should differ, and the same moment look the same")
	}
}

// What keeps a board from starting is the agent's to correct, so it is told and not "internal".
func TestScreenshot_saysWhyABoardDoesNotStart(t *testing.T) {
	service, _, _ := start(t)
	_, err := service.Screenshot(deadline(t), rendering.ScreenshotInput{Target: "stuck"})
	broken := new(fault.Error)
	if !errors.As(err, &broken) || broken.Code != "board.start" || !strings.Contains(broken.Message, "window.__oac") {
		t.Errorf("got %v", err)
	}
}

func TestPictures_showAVeryTallPageWhole(t *testing.T) {
	service, _, _ := start(t)
	out, err := service.Screenshot(deadline(t), rendering.ScreenshotInput{Target: "tower"})
	if err != nil {
		t.Fatal(err)
	}
	picture, err := png.Decode(bytes.NewReader(out.Pictures()[0].Data))
	if err != nil {
		t.Fatal(err)
	}
	if size := picture.Bounds().Size(); size.X != 156 || size.Y != 8000 || out.Shots[0].Reduced != 0.4 {
		t.Errorf("size %v, shot %+v", size, out.Shots[0])
	}
	if red, green, blue, _ := picture.At(50, 7990).RGBA(); red != 0 || green != 0 || blue != 0xffff {
		t.Errorf("the end of the page is missing: %x %x %x", red, green, blue)
	}
	thumb, _, err := service.Thumb(deadline(t), "tower", 1280)
	if err != nil || len(thumb) == 0 {
		t.Errorf("thumbnail of %d bytes, error %v", len(thumb), err)
	}
}

func TestThumb_isAWebPAndMeasuresGrowingFrames(t *testing.T) {
	service, _, space := start(t)
	data, hash, err := service.Thumb(deadline(t), "tall", 195)
	if err != nil {
		t.Fatal(err)
	}
	if hash == "" || !bytes.HasPrefix(data, []byte("RIFF")) || !bytes.Contains(data[:16], []byte("WEBP")) {
		t.Errorf("not a WebP: %q", fmt.Sprintf("%.16s", data))
	}
	now := space.Snapshot()
	frame, err := now.Frame("tall")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := now.Build(frame)
	if err != nil {
		t.Fatal(err)
	}
	if height, ok := service.Height(doc); !ok || height != 1700 {
		t.Errorf("height %d %t", height, ok)
	}
}

func TestFind_byAreaUsesTheRealLayout(t *testing.T) {
	service, _, space := start(t)
	read := reading.New(reading.Deps{Workspace: space, Boxes: service, ViewerURL: func() string { return "" }})
	out, err := read.Find(deadline(t), reading.FindInput{Area: "top", Role: "heading", In: "clean"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text(), "clean/h1-your-cart") {
		t.Errorf("got %q", out.Text())
	}
}

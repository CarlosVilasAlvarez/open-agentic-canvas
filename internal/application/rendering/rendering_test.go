package rendering_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

var design = map[string]string{
	"tokens.json": `{"color":{"ink":"#111111","accent":"#2456e6"},"space":{"4":"16px"},"radius":{"control":"8px"},
"text":{"body":{"size":"16px"}},"themes":{"dark":{"color":{"ink":"#eeeeee"}}}}`,
	"boards/cart.html": `<script type="application/json" data-state>{"status":{"values":["idle","error"],"default":"idle"}}</script>
<style>.pay{background:var(--color-accent);padding:0 var(--space-4)}</style>
<main><p data-if="status == 'error'">No</p><button data-id="pay" class="pay text-body">Pay</button></main>`,
	"boards/long.html": `<main>Long</main>`,
	"canvas.json": `{"pages":[{"id":"main","sections":[{"id":"s","frames":[
{"id":"cart","board":"cart","size":"phone"},{"id":"cart-error","board":"cart","size":"phone","state":{"status":"error"}},
{"id":"long","board":"long","size":"390xauto"}]}]}]}`,
}

type fixture struct {
	service *rendering.Service
	browser *testdoubles.Browser
	store   *testdoubles.PictureStore
	disk    *testdoubles.Disk
	space   *workspace.Workspace
}

func open(t *testing.T, files map[string]string) *fixture {
	t.Helper()
	space, disk, err := testdoubles.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{browser: &testdoubles.Browser{}, store: &testdoubles.PictureStore{}, disk: disk, space: space}
	f.browser.Answer = answer
	f.service = rendering.New(rendering.Deps{
		Workspace: space, Browser: f.browser, BaseURL: func() string { return "http://host" }, Scripts: "bundle",
		Shots: f.store, Files: f.store, Thumbnails: f.store, Report: func(err error) { t.Error(err) },
	})
	return f
}

func element(id string, parent int, styles map[string]string) rendering.Element {
	return rendering.Element{ID: id, Parent: parent, Tag: "div", Box: ports.Rect{Width: 10, Height: 10}, Visible: true, Styles: styles}
}

func answer(_ ports.PageSpec, expression string) (any, error) {
	switch {
	case expression == "window.oacInspect.measure()":
		button := element("cart/pay", 1, map[string]string{
			"background-color": "rgb(36, 86, 230)", "padding": "0px 16px", "color": "rgb(17, 17, 17)",
		})
		button.Tag, button.Role, button.Name, button.Classes = "button", "button", "Pay", []string{"pay", "text-body"}
		button.Box = ports.Rect{X: 24, Y: 700, Width: 342, Height: 56}
		return rendering.Measurement{Width: 390, Height: 900, Elements: []rendering.Element{
			element("cart/main", -1, nil), element("cart/div", 0, nil), button,
		}}, nil
	case strings.HasPrefix(expression, "window.oacInspect.check"):
		return []rendering.Finding{{Rule: "contrast", Severity: "error", ID: "cart/pay", Message: "low", Fix: "darker"}}, nil
	case expression == "window.oacInspect.spread()":
		return []rendering.Finding{{Rule: "too-wide", Severity: "warning", ID: "wide/p", Message: "spreads", Fix: "container"}}, nil
	case expression == "document.documentElement.scrollHeight":
		return documentHeight, nil
	case strings.Contains(expression, "querySelector"):
		return ports.Rect{X: 1, Y: 2, Width: 100, Height: 40}, nil
	}
	return nil, nil
}

// documentHeight is how tall the fake browser says a page is.
var documentHeight = 1500

func code(t *testing.T, err error, want string) {
	t.Helper()
	failed := new(fault.Error)
	if !errors.As(err, &failed) || failed.Code != want {
		t.Fatalf("got %v, want code %s", err, want)
	}
}

func TestScreenshot_savesASettledPictureOfTheFrame(t *testing.T) {
	f := open(t, design)
	out, err := f.service.Screenshot(context.Background(), rendering.ScreenshotInput{Target: "cart", Scale: 2, Out: "docs/cart.png"})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Text(); got != "docs/cart.png 780x1688\n" {
		t.Errorf("text %q", got)
	}
	files := f.store.Files()
	if files["docs/cart.png"] == nil || files["design/.oac/shots/cart.png"] == nil {
		t.Errorf("saved %v", files)
	}
	if len(out.Pictures()) != 1 || out.Pictures()[0].MIME != "image/png" {
		t.Errorf("pictures %v", out.Pictures())
	}
	spec := f.browser.Specs()[0]
	if spec.Width != 390 || spec.Height != 844 || spec.Scale != 2 || spec.URL != "http://host/render/cart?size=phone" {
		t.Errorf("spec %+v", spec)
	}
	if f.browser.OpenPages() != 0 {
		t.Error("a page was left open")
	}
}

func TestScreenshot_takesEachMomentInTimeOrderFromOneLoad(t *testing.T) {
	f := open(t, design)
	out, err := f.service.Screenshot(context.Background(), rendering.ScreenshotInput{Target: "cart/pay", At: []float64{600, 200}})
	if err != nil {
		t.Fatal(err)
	}
	var advanced []string
	for _, e := range f.browser.Expressions() {
		if strings.Contains(e, "advance") {
			advanced = append(advanced, e)
		}
	}
	if fmt.Sprint(advanced) != "[window.__oac.advance(200) window.__oac.advance(400)]" {
		t.Errorf("advanced %v", advanced)
	}
	if *out.Shots[0].At != 600 || out.Shots[0].Path != "design/.oac/shots/cart-pay-600ms.png" || out.Shots[0].Width != 100 {
		t.Errorf("first shot %+v", out.Shots[0])
	}
	if len(f.browser.Specs()) != 1 || f.browser.Shots()[0].Clip.Width != 100 {
		t.Error("want one load and element clips")
	}
}

func TestScreenshot_passesOverridesToThePageAndTakesAutoHeightWhole(t *testing.T) {
	f := open(t, design)
	in := rendering.ScreenshotInput{Target: "cart", Size: "390xauto", Theme: "dark", State: map[string]any{"status": "error"}}
	out, err := f.service.Screenshot(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := "http://host/render/cart?size=390xauto&state=%7B%22status%22%3A%22error%22%7D&theme=dark"
	if got := f.browser.Specs()[0].URL; got != want {
		t.Errorf("url %s", got)
	}
	if out.Shots[0].Height != 1500 {
		t.Errorf("height %d", out.Shots[0].Height)
	}
}

func TestScreenshot_shrinksAPageTooTallForOnePictureAndSaysSo(t *testing.T) {
	documentHeight = 10000
	t.Cleanup(func() { documentHeight = 1500 })
	f := open(t, design)
	out, err := f.service.Screenshot(context.Background(), rendering.ScreenshotInput{Target: "cart", Size: "390xauto", Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.Text(); !strings.Contains(got, "312x8000 (whole, at scale 0.80") {
		t.Errorf("text %q", got)
	}
	if shot := f.browser.Shots()[0]; shot.Clip.Height != 10000 || shot.Scale != 0.4 {
		t.Errorf("shot %+v of %+v", shot, shot.Clip)
	}
}

func TestScreenshot_refusesWhatCannotBeShown(t *testing.T) {
	cases := map[string]struct {
		in   rendering.ScreenshotInput
		code string
	}{
		"unknown board":   {rendering.ScreenshotInput{Target: "nope"}, "target.missing"},
		"unknown element": {rendering.ScreenshotInput{Target: "cart/pya"}, "element.missing"},
		"unknown state":   {rendering.ScreenshotInput{Target: "cart", State: map[string]any{"x": 1}}, "render.state"},
		"unknown theme":   {rendering.ScreenshotInput{Target: "cart", Theme: "neon"}, "render.theme"},
		"a plain file":    {rendering.ScreenshotInput{Target: "tokens.json"}, "render.target"},
		"scale":           {rendering.ScreenshotInput{Target: "cart", Scale: 9}, "screenshot.input"},
		"out of project":  {rendering.ScreenshotInput{Target: "cart", Out: "../x.png"}, "screenshot.input"},
		"negative moment": {rendering.ScreenshotInput{Target: "cart", At: []float64{-1}}, "screenshot.input"},
	}
	f := open(t, design)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := f.service.Screenshot(context.Background(), c.in)
			code(t, err, c.code)
		})
	}
}

func TestInspect_namesValuesWithTheirTokens(t *testing.T) {
	f := open(t, design)
	out, err := f.service.Inspect(context.Background(), rendering.InspectInput{Target: "cart/pay"})
	if err != nil {
		t.Fatal(err)
	}
	want := "cart 390x900\npay  button \"Pay\"  24,700 342x56  bg accent · pad 0px space-4 · color ink · text body\n"
	if got := out.Text(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if _, err := f.service.Inspect(context.Background(), rendering.InspectInput{Target: "cart"}); err != nil {
		t.Fatal(err)
	}
	if len(f.browser.Specs()) != 1 {
		t.Error("the same document must be measured once")
	}
}

func TestInspect_cutsTheTreeAtTheDepthAsked(t *testing.T) {
	f := open(t, design)
	out, err := f.service.Inspect(context.Background(), rendering.InspectInput{Target: "cart", Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Elements) != 2 {
		t.Errorf("elements %d", len(out.Elements))
	}
}

func TestCheck_reportsAProblemOnceForAllTheFramesThatShowIt(t *testing.T) {
	f := open(t, design)
	out, err := f.service.Check(context.Background(), rendering.CheckInput{Target: "cart"})
	if err != nil {
		t.Fatal(err)
	}
	want := "1 error, 0 warnings\ncart, cart-error\n  error contrast cart/pay: low → darker\n"
	if got := out.Text(); got != want {
		t.Errorf("got %q", got)
	}
	if out.Frames != 2 {
		t.Errorf("frames %d", out.Frames)
	}
}

func TestCheck_findsMistakesInTheSources(t *testing.T) {
	files := map[string]string{
		"tokens.json": design["tokens.json"],
		"boards/a.html": `<script type="application/json" data-state>{"used":1,"spare":2}</script>
<style>.a{color:#2456e6;background:#ff0000;margin:13px;gap:var(--space-9);width:10px;border:1px solid var(--color-ink)}</style>
<main class="a">{{used}}<a href="board:gone">x</a><img src="assets/none.png"><button data-on-click="go('nowhere')">y</button></main>`,
		"flows/f.json": `{"start":"a","steps":[{"tap":"missing"},{"go":"gone"}]}`,
	}
	f := open(t, files)
	f.browser.Answer = nil
	f.browser.Errors = []string{"exception: boom", "HTTP 404: /favicon.ico"}
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil {
		t.Fatal(err)
	}
	var rules []string
	for _, p := range out.Problems {
		rules = append(rules, p.Rule)
	}
	for _, want := range []string{"raw-color", "unknown-token", "broken-link", "broken-asset", "image-size", "unused-state", "flow-target", "script-error"} {
		if !strings.Contains(strings.Join(rules, " "), want) {
			t.Errorf("missing %s in %v", want, rules)
		}
	}
	if got := out.Text(); strings.Count(got, "\n") > 40 || !strings.Contains(got, "#2456e6 written 1 time is the token color-accent → Write var(--color-accent)") {
		t.Errorf("text:\n%s", got)
	}
}

func TestCheck_reportsValuesWithoutATokenOnlyWhenRepeated(t *testing.T) {
	f := open(t, map[string]string{
		"tokens.json": design["tokens.json"],
		"boards/a.html": `<style>.a{margin:13px;gap:7px;color:#ff0000;padding:calc(21px + 2px) max(21px, 1vw) clamp(21px, calc(1px + 1vw), 40px)}
.b{gap:7px;top:21px}</style><main class="a b">a</main>`,
		"boards/b.html": `<style>.c{margin:7px 16px}</style><main class="c">b</main>`,
	})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{Target: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Problems) != 1 || out.Problems[0].Message != "spacing 7px written 3 times matches no token" {
		t.Errorf("got %+v", out.Problems)
	}
}

func TestCheck_knowsVariablesSetInAttributesStylesAndFallbacks(t *testing.T) {
	f := open(t, map[string]string{
		"boards/a.html": `<style>.a{--own:1;order:var(--own);z-index:var(--i);opacity:var(--none, 1);line-height:var(--j)}</style>
<main class="a" style="--i: {{ 1 + 1 }}; --k: 2"><p style="--j: 3">a</p></main>`,
	})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil || len(out.Problems) != 0 {
		t.Errorf("%+v %v", out.Problems, err)
	}
}

func TestCheck_keepsTheReportShort(t *testing.T) {
	var css strings.Builder
	for i := range 60 {
		fmt.Fprintf(&css, ".c%d{gap:var(--nothing-%d)}", i, i)
	}
	f := open(t, map[string]string{"boards/a.html": "<style>" + css.String() + "</style><main>a</main>"})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	if strings.Count(text, "\n") != 40 || !strings.Contains(text, "more") {
		t.Errorf("%d lines:\n%s", strings.Count(text, "\n"), text)
	}
}

func TestCheck_saysThereIsNothingWrong(t *testing.T) {
	f := open(t, map[string]string{"boards/a.html": "<main>a</main>"})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil || out.Text() != "no problems in 1 frame\n" {
		t.Errorf("%q %v", out.Text(), err)
	}
}

func TestThumb_rendersOnceForAllWhoAskAndKeepsIt(t *testing.T) {
	f := open(t, design)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if _, _, err := f.service.Thumb(context.Background(), "cart", 195); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	_, hash, err := f.service.Thumb(context.Background(), "cart", 195)
	if err != nil || hash == "" {
		t.Fatal(err)
	}
	if n := len(f.browser.Specs()); n != 1 {
		t.Errorf("rendered %d times", n)
	}
	shot := f.browser.Shots()[0]
	if shot.Format != "webp" || shot.Scale != 0.5 {
		t.Errorf("shot %+v", shot)
	}
	if f.store.Files()["thumbs/"+hash+"@195"] == nil {
		t.Error("not kept on disk")
	}
}

func TestThumb_passesOnThatThereIsNoBrowser(t *testing.T) {
	f := open(t, design)
	f.browser.Failure = fault.New(fault.Unavailable, "browser.missing", "no chromium", "")
	_, _, err := f.service.Thumb(context.Background(), "cart", 100)
	code(t, err, "browser.missing")
}

func TestHeight_isKnownForFixedSizesAndLearnedForGrowingOnes(t *testing.T) {
	f := open(t, design)
	snapshot := f.space.Snapshot()
	frame, err := snapshot.Frame("long")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := snapshot.Build(frame)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := f.service.Height(doc); ok {
		t.Fatal("unmeasured height is known")
	}
	learned := make(chan int, 1)
	f.service.OnHeight(func(id string, height int) {
		if id == "long" {
			learned <- height
		}
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		f.service.Follow(ctx)
	}()
	if got := <-learned; got != 900 {
		t.Errorf("height %d", got)
	}
	cancel()
	<-done
	if got, ok := f.service.Height(doc); !ok || got != 900 {
		t.Errorf("height %d %t", got, ok)
	}
}

func TestBoxes_listsTheShownElements(t *testing.T) {
	f := open(t, design)
	boxes, err := f.service.Boxes(context.Background(), "cart")
	if err != nil || boxes["cart/pay"].Width != 342 {
		t.Errorf("%v %v", boxes, err)
	}
}

func TestWatch_preparesThePictureOfEveryFrameOnceNobodyWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := open(t, design)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		go f.service.Follow(ctx)
		if _, _, err := f.service.Thumb(ctx, "cart", 640); err != nil {
			t.Fatal(err)
		}
		f.service.Watch()
		synctest.Wait()
		if got := len(f.store.Files()); got != 1 {
			t.Errorf("%d pictures right after a request", got)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		c, err := f.space.Snapshot().Canvas()
		if err != nil {
			t.Fatal(err)
		}
		if got, want := len(f.store.Files()), len(c.Frames()); got != want {
			t.Errorf("%d pictures of %d frames", got, want)
		}
	})
}

func TestCheck_findsStateThatIsNotThere(t *testing.T) {
	f := open(t, map[string]string{
		"tokens.json": design["tokens.json"],
		"app.json":    `{"user":"ana"}`,
		"boards/a.html": `<style>.a{color:var(--only-dark)}</style>
<main class="a">{{app.user}} {{app.items}}<p data-each="app in [1]">x</p></main>`,
		"boards/b.html": `<main data-on-click="x = app.cart">{{app.user}}</main>`,
		"canvas.json":   `{"pages":[{"id":"main","sections":[{"id":"s","frames":[{"id":"b","board":"b","size":"phone","state":{"bogus":1}}]}]}]}`,
	})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	for _, want := range []string{"app.cart", `no state "bogus"`} {
		if !strings.Contains(text, want) {
			t.Errorf("misses %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "app.user") || strings.Contains(text, "app.items") {
		t.Error(text)
	}
}

func TestCheck_knowsATokenThatOnlyAThemeDefines(t *testing.T) {
	f := open(t, map[string]string{
		"tokens.json":   `{"themes":{"dark":{"color":{"only":"#000000"}}}}`,
		"boards/a.html": `<style>.a{color:var(--color-only)}</style><main class="a">a</main>`,
	})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil || out.Errors != 1 || !strings.Contains(out.Text(), "only in a theme") {
		t.Error(out.Text(), err)
	}
}

func TestCheck_doesNotBlameFlowsForABoardThatCannotBeBuilt(t *testing.T) {
	f := open(t, map[string]string{
		"boards/a.html": `<main><c-gone></c-gone><p data-id="total">1</p></main>`,
		"flows/f.json":  `{"start":"a","steps":[{"expect":"total"}]}`,
	})
	f.browser.Answer = nil
	out, err := f.service.Check(context.Background(), rendering.CheckInput{})
	if err != nil || strings.Contains(out.Text(), "flow-target") {
		t.Error(out.Text(), err)
	}
}

func TestScreenshot_refusesWhatItCannotShow(t *testing.T) {
	f := open(t, design)
	_, err := f.service.Screenshot(context.Background(), rendering.ScreenshotInput{Target: "cart", State: map[string]any{"status": "zzz"}})
	code(t, err, "render.state")
	_, err = f.service.Screenshot(context.Background(), rendering.ScreenshotInput{Target: "cart", At: []float64{1e12}})
	code(t, err, "screenshot.input")
}

func TestScreenshot_replacesAFileOfTheProjectOnlyWhenTold(t *testing.T) {
	f := open(t, design)
	ctx := context.Background()
	if err := f.store.SaveProject(ctx, "logo.png", []byte("mine")); err != nil {
		t.Fatal(err)
	}
	in := rendering.ScreenshotInput{Target: "cart", Out: "logo.png"}
	_, err := f.service.Screenshot(ctx, in)
	var refused *fault.Error
	if !errors.As(err, &refused) || refused.Code != "screenshot.exists" || string(f.store.Files()["logo.png"]) != "mine" {
		t.Errorf("%v %q", err, f.store.Files()["logo.png"])
	}
	in.Overwrite = true
	if _, err := f.service.Screenshot(ctx, in); err != nil || string(f.store.Files()["logo.png"]) == "mine" {
		t.Errorf("not replaced: %v", err)
	}
}

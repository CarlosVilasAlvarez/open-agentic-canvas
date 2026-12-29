//go:build integration

// Package watching_test looks at the canvas and plays prototypes in a real browser, as a person does.
package watching_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/chromium"
	"github.com/carlosvilasalvarez/open-agentic-canvas/tests/testkit"
)

const limit = 60 * time.Second

var binary string

var design = map[string]string{
	"canvas.json": `{"title":"Test","pages":[{"id":"one","title":"One","sections":[{"id":"s","frames":[
{"id":"named","board":"named","size":"phone","state":{"label":"first"}},{"id":"home","board":"home","size":"phone"}]}]},
{"id":"two","title":"Two","sections":[{"id":"t","frames":[{"id":"load","board":"load","size":"phone"}]}]}]}`,
	"app.json": `{"shared":"one"}`,
	"boards/named.html": `<script type="application/json" data-state>{"label":"none","typed":"kept"}</script>
<p id="label">{{label}}</p><p id="shared">{{app.shared}}</p><input id="typed" data-model="typed">`,
	"boards/home.html": `<p>Home</p><script>let n = 0; setInterval(() => parent.postMessage({ ticks: ++n }, '*'), 50)</script>`,
	"boards/load.html": `<script type="application/json" data-state>{"seen":0}</script>
<h1>Title</h1><p data-on-load="seen = seen + 1">seen {{seen}}</p>`,
	"boards/twins.html": `<script type="application/json" data-state>{"n":0,"items":[{"id":1,"name":"A"},{"id":1,"name":"B"}]}</script>
<p data-each="item in items">{{item.name}}{{n}}</p><button data-on-click="n = n + 1">More</button>`,
	"boards/pick.html": `<script type="application/json" data-state>{"size":"m","more":false}</script>
<select data-model="size"><option value="s">S</option><option data-if="more" value="m">M</option></select>
<button data-on-click="more = true">More</button>`,
	"boards/clock.html": `<p>Clock</p><script>
window.ticks = 0; setInterval(() => { window.ticks++ }, 50); setTimeout(() => { throw new TypeError('boom') }, 120);
requestAnimationFrame(() => { throw new TypeError('frame') }); requestAnimationFrame(() => { window.drew = true });
</script>`,
	"boards/loop.html":  `<p>Loop</p><script>setTimeout(() => oac.go('loop', 'none'), 60)</script>`,
	"flows/steps.json":  `{"title":"Steps","start":"home","steps":[{"note":"One"},{"note":"Two"},{"note":"Three"}]}`,
	"flows/looped.json": `{"title":"Looped","start":"loop","steps":[]}`,
}

type project struct {
	testkit.Project
	address string
	browser *chromium.Browser
	ctx     context.Context
}

func TestMain(m *testing.M) { testkit.Main(m, &binary) }

func start(t *testing.T) *project {
	t.Helper()
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	p := &project{Project: testkit.Project{T: t, Binary: binary, Root: t.TempDir()}, ctx: ctx}
	t.Cleanup(cancel)
	for name, text := range design {
		testkit.WriteDesign(t, p.Root, name, text)
	}
	t.Cleanup(func() { p.Run("stop") })
	p.address = strings.TrimSpace(p.Run("open"))
	p.browser = chromium.New(chromium.Options{Binary: os.Getenv("OAC_CHROMIUM")})
	t.Cleanup(func() {
		if err := p.browser.Close(); err != nil {
			t.Error(err)
		}
	})
	return p
}

type screen struct {
	*project
	page ports.Page
}

func (p *project) look(path string, width, height int) screen {
	p.T.Helper()
	page, err := p.browser.Open(p.ctx, ports.PageSpec{URL: strings.TrimSuffix(p.address, "/") + path, Width: width, Height: height})
	if err != nil {
		p.T.Fatal(err)
	}
	p.T.Cleanup(page.Close)
	return screen{project: p, page: page}
}

func (s screen) do(expression string) {
	s.T.Helper()
	if err := s.page.Evaluate(s.ctx, "(async () => { const wait = (ms) => new Promise((r) => setTimeout(r, ms)); const $ = (q) => document.querySelector(q); "+expression+" })()", nil); err != nil {
		s.T.Fatalf("%s: %v", expression, err)
	}
}

func (s screen) becomes(what, expression, want string) {
	s.T.Helper()
	var got string
	var err error // A page that is loading again does not answer.
	for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if err = s.page.Evaluate(s.ctx, "String("+expression+")", &got); err == nil && got == want {
			return
		}
	}
	s.T.Errorf("%s: %q, want %q (%v)", what, got, want, err)
}

const text = "document.body.innerText.trim().split(/\\s+/).join(' ')"

func TestBoard_keepsThePageEqualToItsState(t *testing.T) {
	p := start(t)
	load := p.look("/render/load", 390, 844)
	load.becomes("an action on load that changes the state", text, "Title seen 1")

	twins := p.look("/render/twins?size=phone", 390, 844)
	twins.do("for (let i = 0; i < 3; i++) $('button').click();")
	twins.becomes("entries with the same id", text, "A3 B3 More")

	pick := p.look("/render/pick?size=phone", 390, 844)
	pick.do("$('button').click();")
	pick.becomes("an option that arrives later", "document.querySelector('select').value", "m")
}

func TestBoard_goesOnAfterAnErrorOfTheDesign(t *testing.T) {
	s := start(t).look("/render/clock?size=phone", 390, 844)
	s.becomes("the interval after a timer that fails", "window.ticks > 8", "true")
	s.becomes("the frame after one that fails", "window.drew", "true")
	s.becomes("the date as a function", "typeof Date()", "string")
	s.becomes("a date", "new Date(0).toISOString() + (new Date() instanceof Date)", "1970-01-01T00:00:00.000Ztrue")
	if problems := strings.Join(s.page.Problems(), "\n"); !strings.Contains(problems, "boom") || !strings.Contains(problems, "frame") {
		t.Errorf("the errors were not reported: %s", problems)
	}
}

func TestBoard_takesTheNewStateOfItsFrame(t *testing.T) {
	p := start(t)
	s := p.look("/", 1280, 800)
	s.do(`const host = document.createElement('iframe'); host.id = 'host'; host.srcdoc = await (await fetch('/render/named')).text(); document.body.append(host);
await new Promise((r) => { host.onload = r; }); const doc = host.contentDocument;
doc.querySelector('#typed').value = 'mine'; doc.querySelector('#typed').dispatchEvent(new Event('input'));`)
	const board = "document.querySelector('#host').contentDocument.querySelector"
	s.becomes("the state of the frame", board+"('#label').textContent", "first")
	testkit.WriteDesign(t, p.Root, "canvas.json", strings.Replace(design["canvas.json"], "first", "second", 1))
	testkit.WriteDesign(t, p.Root, "app.json", `{"shared":"two"}`)
	p.Run("status")
	s.do("const host = $('#host'); host.contentWindow.postMessage({ oac: 1, type: 'update', html: await (await fetch('/render/named')).text() }, '*');")
	s.becomes("the new state of the frame", board+"('#label').textContent", "second")
	s.becomes("the new shared state", board+"('#shared').textContent", "two")
	s.becomes("what a person wrote", board+"('#typed').value", "mine")
}

func TestCanvas_keepsTheFocusOfAPerson(t *testing.T) {
	p := start(t)
	s := p.look("/", 1280, 800)
	const focus = "document.activeElement.textContent || document.activeElement.className || document.activeElement.tagName"
	s.becomes("the pages", "document.querySelectorAll('#tabs button').length", "2")
	s.do("$('#tabs button:last-child').focus(); $('#tabs button:last-child').click();")
	s.becomes("the page", "document.querySelector('#tabs [aria-current]').textContent", "Two")
	s.becomes("the focus after changing the page", focus, "Two")
	p.Run("write", "load", "<h1>Changed</h1>")
	s.do("await wait(400);")
	s.becomes("the focus after a change of the agent", focus, "Two")

	s.do("$('.label .monitor').focus(); $('.label .monitor').click(); await wait(900);")
	s.becomes("the canvas under the monitor", "document.querySelector('#stage').inert && document.querySelector('#bar').inert", "true")
	s.do("$('#monitor').contentDocument.querySelector('#full').click(); await wait(200);")
	s.becomes("the focus after the full screen", focus, "monitor")
	s.becomes("the canvas after the full screen", "document.querySelector('#stage').inert", "false")
}

func TestCanvas_neverOpensOnNothing(t *testing.T) {
	s := start(t).look("/", 1280, 800)
	s.becomes("the frames", "document.querySelectorAll('.frame').length", "2")
	s.do(`window.before = true; addEventListener('pagehide', () => sessionStorage.setItem('oac:Test:one', '{"x":90000,"y":0,"zoom":1}')); setTimeout(() => location.reload(), 50);`)
	s.becomes("the page after it loads again", "window.before === undefined && document.querySelectorAll('.frame').length", "2")
	s.becomes("the frames in sight", `[...document.querySelectorAll('.frame')].some((frame) => {
const { left, right } = frame.getBoundingClientRect(); return right > 0 && left < innerWidth })`, "true")
}

func TestCanvas_saysThatTheServerStopped(t *testing.T) {
	p := start(t)
	s := p.look("/", 1280, 800)
	const hidden = "document.querySelector('#offline').hidden"
	s.becomes("the warning at the start", hidden, "true")
	s.do("await wait(500);")
	p.Run("stop")
	s.becomes("the warning when the server stops", hidden, "false")
	if again := strings.TrimSpace(p.Run("open")); again != p.address {
		t.Fatalf("the server is now at %s", again)
	}
	s.becomes("the warning when it is back", hidden, "true")
}

func TestPlayer_holdsOnlyWhatItNeeds(t *testing.T) {
	p := start(t)
	const screens = "document.querySelectorAll('.screen').length"
	s := p.look("/play/steps", 1280, 800)
	s.do("for (let i = 0; i < 6; i++) { $('#restart').click(); await wait(20); }")
	s.becomes("the screens after several restarts", screens, "1")
	s.do("window.ticks = 0; addEventListener('message', ({ data }) => { if (data.ticks) window.ticks++; }); $('#restart').click(); $('#play').click(); await wait(1200); window.before = window.ticks; await wait(500);")
	s.becomes("the mode", "document.body.dataset.mode", "paused")
	s.becomes("the time of a board that arrived during a pause", "window.ticks - window.before", "0")

	loop := p.look("/play/looped", 1280, 800)
	loop.do("await wait(4000);")
	loop.becomes("the screens of a prototype that goes round", screens+" <= 8", "true")
}

func TestPlayer_fitsAPhone(t *testing.T) {
	p := start(t)
	for _, path := range []string{"/play/steps", "/play/home"} {
		s := p.look(path, 360, 640)
		s.becomes(path+": the controls that overlap", `(() => {
const boxes = [...document.querySelectorAll('#bar a, #bar button')].map((e) => [e.id, e.getBoundingClientRect()]).filter(([, r]) => r.width > 0);
const bad = boxes.flatMap(([a, x], i) => boxes.slice(i + 1).filter(([, y]) => x.right > y.left + 0.5 && y.right > x.left + 0.5).map(([b]) => a + '/' + b));
return [...bad, ...boxes.filter(([, r]) => r.left < 0 || r.right > innerWidth).map(([a]) => a)].join(' ') })()`, "")
	}
	missing := p.look("/play/nothing", 1280, 800)
	missing.becomes("what is wrong", "document.querySelector('#caption').textContent", `There is no flow "nothing".`)
	missing.becomes("the controls without a flow", "[...document.querySelectorAll('#controls :is(a, button)')].filter((e) => e.checkVisibility()).map((e) => e.id).join()", "canvas")
}

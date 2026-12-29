package delivering_test

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
)

// player resolves targets as the player would: flows of the design, or a board on its own.
type player struct{ design *workspace.Workspace }

func (p player) Playable(id string) (*flow.Playable, error) {
	now := p.design.Snapshot()
	f, err := now.Flow(id)
	if err != nil {
		f = &flow.Flow{Start: id}
	}
	start, err := now.Frame(f.Start)
	if err != nil {
		return nil, fault.New(fault.NotFound, "target.missing", "there is no "+id, "")
	}
	boards := map[string]string{}
	for _, name := range now.Names(workspace.Boards) {
		boards[name] = strings.ToUpper(name)
	}
	return &flow.Playable{
		ID: id, Title: id, Start: f.Start, Board: start.Board, Size: "390x844", State: f.State, Steps: f.Steps, Boards: boards,
	}, nil
}

// sharedData is what an exported file gives its player.
type sharedData struct {
	Playable flow.Playable
	Parts    []string
	Start    string
	Boards   map[string]string
}

const playerPage = `<head><meta charset="utf-8" /><link rel="icon" href="/_oac/player.svg" />` +
	`<link rel="stylesheet" href="/_oac/player.css" /></head><body><script src="/_oac/player.js"></script></body>`

var trail = map[string]string{
	"canvas.json": `{"title":"Trail","pages":[{"id":"main","sections":[{"id":"a","title":"A","frames":[
{"id":"home","board":"home","size":"phone"},{"id":"other","board":"other","size":"phone"}]}]},
{"id":"menus","sections":[{"id":"m","title":"M","frames":[{"id":"menu","board":"menu","size":"phone"},{"id":"near","board":"near","size":"phone"}]}]}]}`,
	"styles.css":           `@import url("https://fonts.test/f.css");`,
	"assets/dot.svg":       `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	"components/go.html":   `<script type="application/json" data-props>{"to":"home"}</script><button data-on-click="go('{{to}}')">Go</button>`,
	"boards/home.html":     `<main><img src="assets/dot.svg" alt=""><c-go to="linked"></c-go><a href="board:anchored">x</a></main>`,
	"boards/linked.html":   `<main><img src="assets/dot.svg" alt=""><p>a </p><button data-on-click="wait(1); go('deeper')">on</button></main>`,
	"boards/anchored.html": `<main>anchored</main>`,
	"boards/deeper.html":   "<main>end \u2028 of line</main><script>var x='<!--'+'<\\/script>'</script>",
	"boards/other.html":    `<main>nobody links here</main>`,
	"boards/expected.html": `<main>only a step goes here</main>`,
	"boards/menu.html":     `<script type="application/json" data-state>{"to":"home"}</script><main data-on-click="go(to)">menu</main>`,
	"boards/near.html":     `<main>near</main>`,
	"boards/scripted.html": `<main>s</main><script>oac.go('near')</script>`,
	"flows/walk.json":      `{"start":"home","state":{"seen":true},"steps":[{"go":"expected"},{"expect":"nothing"}]}`,
	"flows/choose.json":    `{"start":"menu","steps":[{"tap":"main"}]}`,
}

func shareable(t *testing.T, design map[string]string) (*fixture, *delivering.Service) {
	t.Helper()
	f := open(t, design)
	return f, delivering.New(delivering.Deps{
		Workspace: f.design, Project: f.project, Fetcher: f.project, RuntimeScript: "run('</script>')",
		Prototypes: player{f.design},
		Player:     delivering.PlayerFiles{Page: playerPage, Style: "body{}", Script: "play()", Icon: "<svg/>"},
	})
}

func carried(t *testing.T, page string) sharedData {
	t.Helper()
	_, rest, found := strings.Cut(page, `<script type="application/json" id="oac-shared">`)
	encoded, _, closed := strings.Cut(rest, "</script>")
	if !found || !closed {
		t.Fatal("no data in", page)
	}
	if strings.Contains(encoded, "<") || strings.Contains(encoded, "\u2028") {
		t.Error("the data can end its element or break its script")
	}
	var data sharedData
	if err := json.Unmarshal([]byte(encoded), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestExport_aPrototypeHoldsWhatItsStartCanReachAndSharesTheRestOnce(t *testing.T) {
	f, service := shareable(t, trail)
	out, err := service.Export(t.Context(), delivering.ExportInput{Format: "prototype", Targets: []string{"walk"}})
	if err != nil || len(out.Files) != 1 || out.Files[0].Path != "exports/walk.html" || len(out.Notes) != 0 {
		t.Fatal(out, err)
	}
	page := f.project.files["exports/walk.html"]
	data := carried(t, page)
	want := []string{"anchored", "deeper", "expected", "home", "linked"}
	if got := slices.Sorted(maps.Keys(data.Boards)); !slices.Equal(got, want) || len(data.Playable.Boards) != len(want) {
		t.Error(got, data.Playable.Boards)
	}
	parts := strings.Join(data.Parts, "\n")
	boards := strings.Join(slices.Collect(maps.Values(data.Boards)), "\n")
	for _, once := range []string{"data:image", `<script>run('<\/script>')</script>`, "@font-face"} {
		if strings.Contains(boards, once) || !strings.Contains(parts, once) {
			t.Errorf("%q is not kept apart from the boards", once)
		}
	}
	// The style sheet, its font, the picture and the runtime.
	if len(data.Parts) != 4 {
		t.Error(data.Parts)
	}
	if !strings.Contains(data.Start, `"seen":true`) || strings.Contains(data.Boards["home"], `"seen":true`) {
		t.Error("only the first screen has the state of the flow:", data.Start)
	}
	for _, inside := range []string{"Content-Security-Policy", "connect-src 'none'", "<style>body{}</style>", "<script>play()</script>", "data:image/svg+xml;base64,"} {
		if !strings.Contains(page, inside) {
			t.Error("misses", inside)
		}
	}
	if strings.Contains(page, `="/_oac/`) || !strings.Contains(data.Boards["deeper"], "Content-Security-Policy") {
		t.Error(page)
	}
}

func TestExport_aBoardThatChoosesWhileItRunsBringsItsCanvasPage(t *testing.T) {
	f, service := shareable(t, trail)
	out, err := service.Export(t.Context(), delivering.ExportInput{Format: "prototype", Targets: []string{"scripted", "choose"}})
	if err != nil || len(out.Files) != 2 || len(out.Notes) != 3 {
		t.Fatal(out, err)
	}
	chosen := carried(t, f.project.files["exports/choose.html"])
	if got := slices.Sorted(maps.Keys(chosen.Boards)); !slices.Equal(got, []string{"menu", "near"}) {
		t.Error(got)
	}
	// A board that is on no page can mean any.
	if all := carried(t, f.project.files["exports/scripted.html"]); len(all.Boards) != 9 {
		t.Error(slices.Sorted(maps.Keys(all.Boards)))
	}
	if !strings.Contains(out.Text(), "note: choose: menu chooses where to go") {
		t.Error(out.Text())
	}
}

func TestExport_withoutTargetsMakesAFilePerFlow(t *testing.T) {
	_, service := shareable(t, trail)
	out, err := service.Export(t.Context(), delivering.ExportInput{Format: "prototype"})
	if err != nil || len(out.Files) != 2 || out.Files[0].Path != "exports/choose.html" || out.Files[1].Path != "exports/walk.html" {
		t.Fatal(out, err)
	}
}

func TestExport_saysWhatAPrototypeCannotCarry(t *testing.T) {
	_, service := shareable(t, map[string]string{
		"boards/a.html": `<main><img src="https://pictures.test/gone.png" alt=""><img src="assets/{{name}}.png" alt=""><p data-x="/view/canvas">x</p></main>`,
	})
	out, err := service.Export(t.Context(), delivering.ExportInput{Format: "prototype", Targets: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"could not copy https://pictures.test/gone.png: it is not in the file", "name of an asset", "asks the server"} {
		if !strings.Contains(out.Text(), want) {
			t.Errorf("misses %q in %s", want, out.Text())
		}
	}
}

func TestExport_refusesAPrototypeOfNothing(t *testing.T) {
	_, service := shareable(t, map[string]string{"boards/a.html": `<main>a</main>`})
	_, err := service.Export(t.Context(), delivering.ExportInput{Format: "prototype"})
	wantFault(t, err, "deliver.nothing")
	_, err = service.Export(t.Context(), delivering.ExportInput{Format: "prototype", Targets: []string{"nope"}})
	wantFault(t, err, "target.missing")
}

// web answers as servers of the web do, and counts what it is asked for.
type web struct {
	kind  string
	files map[string]string
	asked map[string]int
}

func (w web) FetchFor(ctx context.Context, _, address string) ([]byte, string, error) {
	return w.Fetch(ctx, address)
}

func (w web) Fetch(_ context.Context, address string) ([]byte, string, error) {
	w.asked[address]++
	text, ok := w.files[address]
	if !ok {
		return nil, "", errors.New("not there")
	}
	return []byte(text), w.kind, nil
}

func fromTheWeb(t *testing.T, served web, board string) (sharedData, delivering.ExportOutput) {
	t.Helper()
	f := open(t, map[string]string{"boards/a.html": board, "styles.css": `@import url("https://web.test/f.css");`})
	service := delivering.New(delivering.Deps{
		Workspace: f.design, Project: f.project, Fetcher: served, RuntimeScript: "run()",
		Prototypes: player{f.design},
		Player:     delivering.PlayerFiles{Page: playerPage, Style: "body{}", Script: "play()", Icon: "<svg/>"},
	})
	out, err := service.Export(t.Context(), delivering.ExportInput{Format: "prototype", Targets: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	return carried(t, f.project.files["exports/a.html"]), out
}

// A server says what it sends in its own words, which must not become markup of the board.
func TestExport_takesOnlyTheTypeFromWhatAServerSaysOfAPicture(t *testing.T) {
	for kind, want := range map[string]string{
		`image/svg+xml; charset="utf-8"`: "data:image/svg+xml;base64,",
		`image/png" onerror="alert(1)`:   "data:application/octet-stream;base64,",
	} {
		served := web{kind: kind, files: map[string]string{"https://web.test/p": "x"}, asked: map[string]int{}}
		data, _ := fromTheWeb(t, served, `<main><img src="https://web.test/p" alt=""></main>`)
		if parts := strings.Join(data.Parts, "\n"); !strings.Contains(parts, want) || strings.Contains(parts, `utf-8"`) || strings.Contains(parts, "onerror") {
			t.Error(kind, data.Parts)
		}
	}
}

// Each try can take as long as a download may.
func TestExport_asksOnceForAFileThatCannotBeHad(t *testing.T) {
	served := web{asked: map[string]int{}}
	fromTheWeb(t, served, `<main><img src="https://web.test/gone" alt=""><img src="https://web.test/gone" alt=""></main>`)
	if served.asked["https://web.test/gone"] != 1 {
		t.Error(served.asked)
	}
}

func TestExport_copiesAPictureNamedInAStyleWithDoubleQuotes(t *testing.T) {
	served := web{kind: "image/png", files: map[string]string{"https://web.test/p?a=1&b=2": "x"}, asked: map[string]int{}}
	data, _ := fromTheWeb(t, served, `<main style='background-image:url("https://web.test/p?a=1&amp;b=2")'>x</main>`)
	if !strings.Contains(data.Boards["a"], "url(__oac_part_") || strings.Contains(data.Boards["a"], "https://web.test/p") {
		t.Error(data.Boards["a"])
	}
}

func TestExport_aCopiedStyleSheetCannotEndItsElement(t *testing.T) {
	served := web{kind: "text/css", files: map[string]string{"https://web.test/f.css": "a{}</STYLE><p>out</p>"}, asked: map[string]int{}}
	data, _ := fromTheWeb(t, served, `<main>x</main>`)
	if parts := strings.Join(data.Parts, "\n"); strings.Contains(strings.ToLower(parts), "</style><p>") {
		t.Error(parts)
	}
}

func TestExport_leavesAStyleSheetThatCannotBeHadAsItWasWritten(t *testing.T) {
	data, _ := fromTheWeb(t, web{asked: map[string]int{}}, `<main>x</main>`)
	if !strings.Contains(data.Boards["a"], `<style>@import url("https://web.test/f.css");</style>`) {
		t.Error(data.Boards["a"])
	}
}

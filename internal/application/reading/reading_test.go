package reading_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/reading"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/testdoubles"
)

var design = map[string]string{
	"components/button.html": `<script type="application/json" data-props>{"label":"Button"}</script>
<style>.button{background:var(--color-accent)}</style>
<button class="button"><span data-id="label">{{label}}</span></button>`,
	"boards/cart.html": `<script type="application/json" data-state>{"status":"idle","items":[]}</script>
<style>.cart h1{color:var(--color-ink)} .cart{padding:var(--space-4)}</style>
<main class="cart">
  <h1 class="text-title">Tu selección</h1>
  <ul data-id="list"><li class="row">1</li><li class="row">2</li><li class="row">3</li><li class="row">4</li><li class="row">5</li></ul>
  <p data-if="status == 'error'" role="alert">Declined</p>
  <c-button data-id="pay" label="Pay" data-on-click="go('cart')"></c-button>
  <a href="board:cart">Back</a>
  <input type="checkbox" aria-label="Gift">
</main>`,
	"canvas.json": `{"title":"Shop","pages":[{"id":"main","sections":[{"id":"cart","title":"Cart","frames":[
{"id":"cart","board":"cart","size":"phone"},{"id":"cart-error","board":"cart","size":"phone","state":{"status":"error"},"title":"Declined"}]}]}]}`,
	"flows/buy.json": `{"title":"Buy","start":"cart","steps":[{"tap":"pay"}]}`,
	"tokens.json":    `{"color":{"accent":"#2456e6","ink":"#111111"},"space":{"4":"16px"}}`,
}

type boxes map[string]ports.Rect

func (b boxes) Boxes(context.Context, string) (map[string]ports.Rect, error) { return b, nil }

func open(t *testing.T, files map[string]string, shown boxes) (*reading.Service, *workspace.Workspace) {
	t.Helper()
	space, _, err := testdoubles.Open(files)
	if err != nil {
		t.Fatal(err)
	}
	return reading.New(reading.Deps{Workspace: space, Boxes: shown, ViewerURL: func() string { return "http://viewer" }}), space
}

func code(t *testing.T, err error, want string) {
	t.Helper()
	failed := new(fault.Error)
	if !errors.As(err, &failed) || failed.Code != want {
		t.Fatalf("got %v, want code %s", err, want)
	}
}

func TestStatus_listsTheCanvasAndWhatThereIs(t *testing.T) {
	s, _ := open(t, design, nil)
	out, err := s.Status(context.Background(), reading.StatusInput{})
	if err != nil {
		t.Fatal(err)
	}
	want := `Shop · rev 1 · http://viewer
canvas
  page main
    Cart (cart)
      cart phone
      cart-error cart phone status=error "Declined"
boards 1: cart
components 1: button(label)
flows 1: buy (1 steps)
`
	if got := out.Text(); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestStatus_countsTheOpenNotesAlsoForOnePage(t *testing.T) {
	space, _, err := testdoubles.Open(design)
	if err != nil {
		t.Fatal(err)
	}
	s := reading.New(reading.Deps{Workspace: space, ViewerURL: func() string { return "" }, OpenNotes: func() int { return 2 }})
	for _, page := range []string{"", "main"} {
		out, err := s.Status(context.Background(), reading.StatusInput{Page: page})
		if err != nil || !strings.Contains(out.Text(), "open notes of the person 2") {
			t.Errorf("page %q: %v\n%s", page, err, out.Text())
		}
	}
}

func TestStatus_reportsBrokenFilesAndUnplacedBoards(t *testing.T) {
	s, _ := open(t, map[string]string{"boards/a.html": "<main>", "boards/b.html": "<main>b</main>"}, nil)
	out, err := s.Status(context.Background(), reading.StatusInput{})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	if !strings.Contains(text, "problems 1") || !strings.Contains(text, "not on the canvas 2: a, b") {
		t.Errorf("got:\n%s", text)
	}
}

func TestStatus_summarizesABigCanvasAndListsThePageAskedFor(t *testing.T) {
	files := map[string]string{}
	var many []string
	for i := range 61 {
		files[fmt.Sprintf("boards/b%d.html", i)] = "<main>b</main>"
		many = append(many, fmt.Sprintf(`{"id":"b%d","board":"b%d","size":"phone"}`, i, i))
	}
	files["canvas.json"] = `{"title":"Big","pages":[{"id":"one","title":"First","sections":[{"id":"s","frames":[` + strings.Join(many[1:], ",") +
		`]}]},{"id":"two","sections":[{"id":"t","frames":[` + many[0] + `]}]},{"id":"empty"}]}`
	s, _ := open(t, files, nil)
	out, err := s.Status(context.Background(), reading.StatusInput{})
	if err != nil {
		t.Fatal(err)
	}
	want := `Big · rev 1 · http://viewer
canvas
  page First (one): 60 frames in 1 sections
  page two: 1 frames in 1 sections
  page empty
boards 61: give status a page to list its frames, or use find
`
	if got := out.Text(); got != want {
		t.Errorf("got:\n%s", got)
	}
	page, err := s.Status(context.Background(), reading.StatusInput{Page: "two"})
	if err != nil {
		t.Fatal(err)
	}
	if got := page.Text(); got != "Big · rev 1 · http://viewer\ncanvas\n  page two\n    t\n      b0 phone\n" {
		t.Errorf("got:\n%s", got)
	}
	_, err = s.Status(context.Background(), reading.StatusInput{Page: "tow"})
	code(t, err, "canvas.missing")
}

func TestOutline_showsBindingsAndCollapsesRepeatedSiblings(t *testing.T) {
	s, _ := open(t, design, nil)
	out, err := s.Outline(context.Background(), reading.OutlineInput{Target: "cart"})
	if err != nil {
		t.Fatal(err)
	}
	text := out.Text()
	for _, want := range []string{
		"  h1-tu-seleccion  h1 \"Tu selección\"", "… 4 more like li-1", "[if status == 'error']",
		"  pay  c-button \"Pay\"  [click go('cart')]", "[href board:cart]",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
	shallow, err := s.Outline(context.Background(), reading.OutlineInput{Target: "cart/list", Depth: 1})
	if err != nil || len(shallow.Lines) != 3 {
		t.Errorf("%v %v", shallow.Lines, err)
	}
	_, err = s.Outline(context.Background(), reading.OutlineInput{Target: "tokens.json"})
	code(t, err, "outline.target")
}

func TestRead_returnsExactlyTheSource(t *testing.T) {
	s, _ := open(t, design, nil)
	out, err := s.Read(context.Background(), reading.ReadInput{Target: "cart/pay"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Text() != `<c-button data-id="pay" label="Pay" data-on-click="go('cart')"></c-button>` || out.From != 7 || out.To != 7 {
		t.Errorf("%+v", out)
	}
	whole, err := s.Read(context.Background(), reading.ReadInput{Target: "c-button"})
	if err != nil || whole.Text() != design["components/button.html"] || whole.To != 3 {
		t.Errorf("%+v %v", whole, err)
	}
	_, err = s.Read(context.Background(), reading.ReadInput{Target: "cart/nothing"})
	code(t, err, "element.missing")
}

func find(t *testing.T, s *reading.Service, in reading.FindInput) string {
	t.Helper()
	out, err := s.Find(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	return out.Text()
}

func TestFind_matchesEverythingGiven(t *testing.T) {
	s, _ := open(t, design, nil)
	cases := []struct {
		in   reading.FindInput
		want string
	}{
		{reading.FindInput{Text: "SELECCION"}, "cart/h1-tu-seleccion  heading \"Tu selección\"\n"},
		{reading.FindInput{Role: "button", Text: "pay", In: "cart"}, "cart/pay  button \"Pay\"\n"},
		{reading.FindInput{Role: "checkbox"}, "cart/input-gift  checkbox \"Gift\"\n"},
		{reading.FindInput{Component: "button", In: "cart"}, "cart/pay  button \"Pay\"\n"},
		{reading.FindInput{Token: "color-ink"}, "cart/h1-tu-seleccion  heading \"Tu selección\"\n"},
		{reading.FindInput{Token: "text-title"}, "cart/h1-tu-seleccion  heading \"Tu selección\"\n"},
		{reading.FindInput{Token: "accent", In: "cart"}, "cart/pay  button \"Pay\"\n"},
		{reading.FindInput{Role: "link", In: "cart-error"}, "cart/a-back  link \"Back\"\n"},
		{reading.FindInput{Text: "nothing at all"}, "nothing matches\n"},
	}
	for _, c := range cases {
		if got := find(t, s, c.in); got != c.want {
			t.Errorf("%+v: got %q want %q", c.in, got, c.want)
		}
	}
	if got := find(t, s, reading.FindInput{Tag: "li", Limit: 2}); !strings.Contains(got, "… 3 more") {
		t.Errorf("limit: %s", got)
	}
}

func TestFind_usesMeasuredBoxesForAPlace(t *testing.T) {
	shown := boxes{
		"cart/main": {Width: 390, Height: 844}, "cart/h1-tu-seleccion": {X: 24, Y: 20, Width: 340, Height: 30},
		"cart/a-back": {X: 300, Y: 800, Width: 80, Height: 20},
	}
	s, _ := open(t, design, shown)
	got := find(t, s, reading.FindInput{Area: "bottom right", In: "cart"})
	if got != "cart/a-back  link \"Back\"  (frame cart 300,800 80x20)\n" {
		t.Errorf("got %q", got)
	}
	if got := find(t, s, reading.FindInput{Area: "top", Role: "heading"}); !strings.Contains(got, "frame cart 24,20") {
		t.Errorf("got %q", got)
	}
}

func TestFind_refusesWhatItCannotSearch(t *testing.T) {
	s, _ := open(t, design, nil)
	for name, in := range map[string]reading.FindInput{
		"nothing":    {},
		"bad area":   {Area: "northwest"},
		"plain file": {Text: "x", In: "tokens.json"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.Find(context.Background(), in)
			code(t, err, "find.input")
		})
	}
}

func TestHistory_listsRevisionsAndShowsOneAsADiff(t *testing.T) {
	s, space := open(t, design, nil)
	_, err := space.Commit(context.Background(), workspace.Commit{
		Action: "write", Summary: "new board",
		Changes: []workspace.Change{{Path: "boards/thanks.html", Data: []byte("<main>Thanks</main>\n")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := s.History(context.Background(), reading.HistoryInput{})
	if err != nil || len(list.Revisions) != 2 || !strings.HasPrefix(list.Text(), "2  ") {
		t.Errorf("%q %v", list.Text(), err)
	}
	one, err := s.History(context.Background(), reading.HistoryInput{Target: "thanks"})
	if err != nil || len(one.Revisions) != 1 {
		t.Errorf("%+v %v", one, err)
	}
	diff, err := s.History(context.Background(), reading.HistoryInput{Rev: 2})
	if err != nil || !strings.Contains(diff.Text(), "+<main>Thanks</main>") {
		t.Errorf("%q %v", diff.Text(), err)
	}
	_, err = s.History(context.Background(), reading.HistoryInput{Rev: 2, Target: "cart"})
	code(t, err, "history.unchanged")
	_, err = s.History(context.Background(), reading.HistoryInput{Rev: 9})
	code(t, err, "history.missing")
}

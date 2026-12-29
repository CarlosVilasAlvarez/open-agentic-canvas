package prototyping_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/prototyping"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

// browser answers steps as boards would: answers maps "board step" to what the runtime says.
type browser struct {
	answers map[string]string
	log     []string
	open    int
}

type page struct {
	browser *browser
	board   string
}

func (b *browser) Open(_ context.Context, spec ports.PageSpec) (ports.Page, error) {
	b.open++
	b.log = append(b.log, "open "+strings.TrimPrefix(spec.URL, "http://design/render/"))
	board, _, _ := strings.Cut(strings.TrimPrefix(spec.URL, "http://design/render/"), "?")
	return &page{browser: b, board: strings.TrimSuffix(board, "-dark")}, nil
}

func (p *page) Evaluate(_ context.Context, expression string, result any) error {
	p.browser.log = append(p.browser.log, p.board+" "+expression)
	if result == nil {
		return nil
	}
	answer, ok := p.browser.answers[p.board+" "+expression]
	if !ok {
		answer = `{"failure":"","events":[]}`
	}
	return json.Unmarshal([]byte(answer), result)
}

func (p *page) Resize(context.Context, int, int) error { return nil }
func (p *page) Screenshot(context.Context, ports.Shot) ([]byte, error) {
	return []byte("picture of " + p.board), nil
}
func (p *page) PDF(context.Context) ([]byte, error) { return nil, nil }
func (p *page) Problems() []string                  { return []string{p.board + " complained"} }
func (p *page) Close()                              { p.browser.open-- }

const tapPay = `cart __oac.perform({"tap":"pay"})`

func service(t *testing.T, answers map[string]string) (*prototyping.Service, *browser) {
	t.Helper()
	w, _, err := testdoubles.Open(map[string]string{
		"boards/cart.html":    `<button data-id="pay">Pay</button>`,
		"boards/receipt.html": `<p>Thanks</p>`,
		"boards/help.html":    `<p>Help</p>`,
		"canvas.json":         `{"title":"Shop","pages":[{"id":"main","sections":[{"id":"cart","frames":[{"id":"cart-dark","board":"cart","title":"Cart","size":"phone","theme":""},{"id":"help","board":"help","size":"page"}]}]}]}`,
		"flows/buy.json":      `{"title":"Buy","start":"cart-dark","state":{"qty":2},"steps":[{"note":"Look"},{"tap":"pay"},{"expect":"receipt"}]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	b := &browser{answers: answers}
	return prototyping.New(prototyping.Deps{
		Workspace: w,
		Browser:   b,
		BaseURL:   func() string { return "http://design" },
		PlayerURL: func(id string) string { return "http://design/play/" + id },
	}), b
}

func play(t *testing.T, s *prototyping.Service, in prototyping.PlayInput) prototyping.PlayOutput {
	t.Helper()
	out, err := s.Play(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	var f *fault.Error
	if !errors.As(err, &f) || f.Code != code {
		t.Fatalf("got %v, want %s", err, code)
	}
}

func TestPlayable_describesFlowsFramesAndBoards(t *testing.T) {
	s, _ := service(t, nil)
	buy, err := s.Playable("buy")
	if err != nil {
		t.Fatal(err)
	}
	if buy.Board != "cart" || buy.Size != "390x844" || len(buy.Steps) != 3 || buy.Boards["cart"] != "Cart" || buy.State["qty"] == nil {
		t.Errorf("buy = %+v", buy)
	}
	help, err := s.Playable("help")
	if err != nil || help.Height != 900 || help.Width != 1280 || len(help.Steps) != 0 {
		t.Errorf("help = %+v, %v", help, err)
	}
	_, err = s.Playable("nope")
	requireCode(t, err, "flow.missing")
}

func TestPlay_followsTheBoards(t *testing.T) {
	s, b := service(t, map[string]string{
		tapPay: `{"failure":"","events":[{"type":"app","values":{"paid":true}},{"type":"go","board":"receipt","transition":"push"}]}`,
	})
	out := play(t, s, prototyping.PlayInput{Flow: "buy", Pictures: true})
	if !out.OK || out.Board != "receipt" || len(out.Pictures()) != 2 {
		t.Errorf("out = %+v", out)
	}
	want := []string{
		"open cart-dark?size=390x844&state=%7B%22qty%22%3A2%7D",
		tapPay,
		"open receipt?size=390x844",
		`receipt __oac.setApp({"paid":true})`,
	}
	if !slices.Equal(b.log, want) {
		t.Errorf("log = %q", b.log)
	}
	if b.open != 0 {
		t.Errorf("%d pages left open", b.open)
	}
	if text := out.Text(); !strings.Contains(text, "all 3 steps work, ends on receipt") || !strings.Contains(text, "/play/buy") {
		t.Error(text)
	}
}

func TestPlay_saysWhereItFails(t *testing.T) {
	cases := map[string]struct {
		answers map[string]string
		step    flow.Step
		want    string
	}{
		"the board says no":   {map[string]string{tapPay: `{"failure":"\"pay\" is not visible","events":[]}`}, flow.Step{Tap: "pay"}, "not visible"},
		"goes nowhere":        {map[string]string{tapPay: `{"failure":"","events":[{"type":"go","board":"nope"}]}`}, flow.Step{Tap: "pay"}, `no board "nope"`},
		"an action breaks":    {map[string]string{tapPay: `{"failure":"","events":[{"type":"error","message":"boom"}]}`}, flow.Step{Tap: "pay"}, "boom"},
		"go to nothing":       {nil, flow.Step{Go: "nope"}, `no board "nope"`},
		"the wrong one opens": {nil, flow.Step{Expect: "receipt"}, `"cart" is open`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s, _ := service(t, c.answers)
			out := play(t, s, prototyping.PlayInput{Start: "cart", Steps: []flow.Step{c.step, {Note: "never"}}})
			if out.OK || len(out.Steps) != 1 || !strings.Contains(out.Steps[0].Failure, c.want) {
				t.Errorf("out = %+v", out)
			}
			if !strings.Contains(out.Text(), "step 1 of 2 fails") {
				t.Error(out.Text())
			}
		})
	}
}

func TestPlay_goesBackAndKeepsFewPages(t *testing.T) {
	s, b := service(t, map[string]string{
		`receipt __oac.perform({"press":"Escape"})`: `{"failure":"","events":[{"type":"back"}]}`,
		`help __oac.perform({"press":"Escape"})`:    `{"failure":"","events":[{"type":"back"}]}`,
		`cart __oac.perform({"press":"Escape"})`:    `{"failure":"","events":[{"type":"back"}]}`,
	})
	escape := flow.Step{Press: "Escape"}
	out := play(t, s, prototyping.PlayInput{Start: "cart", Steps: []flow.Step{{Go: "help"}, {Go: "receipt"}, escape, escape, escape}})
	if !out.OK || out.Board != "cart" {
		t.Errorf("out = %+v", out)
	}
	opened := slices.DeleteFunc(slices.Clone(b.log), func(l string) bool { return !strings.HasPrefix(l, "open") })
	if len(opened) != 4 {
		t.Errorf("a screen that was let go must be opened again: %q", opened)
	}
	if want := []string{"cart complained", "help complained", "receipt complained"}; !slices.Equal(out.Problems, want) {
		t.Errorf("problems = %q", out.Problems)
	}
}

func TestPlay_needsSomethingToPlay(t *testing.T) {
	s, _ := service(t, nil)
	_, err := s.Play(t.Context(), prototyping.PlayInput{Start: "cart"})
	requireCode(t, err, "play.nothing")
	_, err = s.Play(t.Context(), prototyping.PlayInput{Flow: "nope"})
	requireCode(t, err, "flow.missing")
}

func TestPlay_refusesStepsThatASavedFlowCouldNotHave(t *testing.T) {
	s, _ := service(t, nil)
	for _, step := range []flow.Step{{Tap: "pay", Expect: "receipt"}, {Wait: -1}, {}} {
		_, err := s.Play(t.Context(), prototyping.PlayInput{Start: "cart", Steps: []flow.Step{step}})
		requireCode(t, err, "flow.step")
	}
	for _, in := range []prototyping.PlayInput{
		{Flow: "buy", Start: "cart"}, {Flow: "buy", Steps: []flow.Step{{Note: "x"}}},
	} {
		_, err := s.Play(t.Context(), in)
		requireCode(t, err, "play.input")
	}
}

func TestPlay_failsASetOfStateThatIsNotDeclared(t *testing.T) {
	s, _ := service(t, nil)
	out := play(t, s, prototyping.PlayInput{Start: "cart", Steps: []flow.Step{{Set: map[string]any{"nope": 1}}}})
	if out.OK || !strings.Contains(out.Steps[0].Failure, "nope") {
		t.Errorf("out = %+v", out)
	}
}

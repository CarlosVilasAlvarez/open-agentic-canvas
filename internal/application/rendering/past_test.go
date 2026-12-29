package rendering_test

import (
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

func (f *fixture) save(t *testing.T, path, text string) {
	t.Helper()
	_, err := f.space.Commit(t.Context(), workspace.Commit{Action: "write", Summary: "saved " + path, Changes: []workspace.Change{{Path: path, Data: []byte(text)}}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLooks_areTheRevisionsThatChangedThePicture(t *testing.T) {
	f := open(t, design)
	f.save(t, "boards/long.html", "<main>Longer</main>")
	f.save(t, "boards/cart.html", "<main>other board</main>")
	f.save(t, "assets/unused.svg", "<svg/>")
	f.disk.Put("boards/long.html", []byte("<main"))
	if err := f.space.CatchUp(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.save(t, "boards/long.html", "<main>Longest</main>")
	_, looks, err := f.service.Looks(t.Context(), "long")
	if err != nil {
		t.Fatal(err)
	}
	var revs []int
	for _, look := range looks {
		revs = append(revs, look.Rev)
	}
	if len(revs) != 3 || revs[0] != 6 || revs[1] != 2 || revs[2] != 1 {
		t.Errorf("looks of revisions %v", revs)
	}
	if looks[1].Summary != "saved boards/long.html" {
		t.Errorf("%+v", looks[1])
	}
	if _, _, err := f.service.Looks(t.Context(), "nope"); err == nil {
		t.Error("a frame that is not there has a history")
	}
}

func TestScreenshot_ofThePast(t *testing.T) {
	f := open(t, design)
	f.save(t, "boards/cart.html", "<main>new</main>")
	out, err := f.service.Screenshot(t.Context(), rendering.ScreenshotInput{Target: "cart/pay", Rev: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Shots[0].Path, "rev1") || !strings.Contains(f.browser.Specs()[0].URL, "/render/at/1/cart?") {
		t.Errorf("%+v %+v", out.Shots, f.browser.Specs())
	}
	if _, err := f.service.Screenshot(t.Context(), rendering.ScreenshotInput{Target: "cart/pay"}); err == nil {
		t.Error("the element is not in the design of now")
	}
	if _, _, err := f.service.ThumbAt(t.Context(), 1, "cart", 200); err != nil {
		t.Error(err)
	}
}

func TestCheck_looksAtAPageOnALargeMonitor(t *testing.T) {
	f := open(t, map[string]string{
		"boards/wide.html": `<main><p data-id="p">a</p></main>`,
		"canvas.json": `{"pages":[{"id":"m","sections":[{"id":"s","frames":[
{"id":"wide","board":"wide","size":"1440xauto"},{"id":"small","board":"wide","size":"390xauto"},{"id":"screen","board":"wide","size":"desktop"}]}]}]}`,
	})
	out, err := f.service.Check(t.Context(), rendering.CheckInput{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range out.Problems {
		if p.Rule == "too-wide" && (len(p.Frames) != 1 || p.Frames[0] != "wide") {
			t.Errorf("%+v", p)
		}
	}
	if !strings.Contains(out.Text(), "too-wide") {
		t.Error(out.Text())
	}
}

func TestCheck_variantsDoNotRepeatTheValuesOfTheirBoard(t *testing.T) {
	const board = `<style>.a{margin:13px}</style><main class="a">a</main>`
	files := map[string]string{
		"tokens.json": design["tokens.json"], "boards/a.html": board, "boards/a-b.html": board, "boards/a-c.html": board,
		"canvas.json": `{"pages":[{"id":"m","sections":[{"id":"s","frames":[{"id":"a","board":"a","size":"phone"}]},
{"id":"v","choose":true,"frames":[{"id":"a-a","board":"a","size":"phone"},{"id":"a-b","board":"a-b","size":"phone"},{"id":"a-c","board":"a-c","size":"phone"}]}]}]}`,
	}
	f := open(t, files)
	f.browser.Answer = nil
	out, err := f.service.Check(t.Context(), rendering.CheckInput{})
	if err != nil || len(out.Problems) != 0 {
		t.Errorf("%+v %v", out.Problems, err)
	}
}

// A section to choose in may hold designs of their own, whose values are as real as any.
func TestCheck_countsTheValuesOfDesignsOfferedThatAreNoCopies(t *testing.T) {
	const board = `<style>.a{margin:13px}</style><main class="a">a</main>`
	f := open(t, map[string]string{
		"tokens.json": design["tokens.json"], "boards/calm.html": board, "boards/bold.html": board, "boards/plain.html": board,
		"canvas.json": `{"pages":[{"id":"m","sections":[{"id":"moods","choose":true,"frames":[
{"id":"calm","board":"calm","size":"phone"},{"id":"bold","board":"bold","size":"phone"},{"id":"plain","board":"plain","size":"phone"}]}]}]}`,
	})
	f.browser.Answer = nil
	out, err := f.service.Check(t.Context(), rendering.CheckInput{})
	if err != nil || !strings.Contains(out.Text(), "13px") {
		t.Errorf("%s %v", out.Text(), err)
	}
}

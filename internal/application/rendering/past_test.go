package rendering_test

import (
	"fmt"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"slices"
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

// atWidths answers a problem of the element p at some widths, and none in the frames themselves.
func atWidths(from, to int) func(ports.PageSpec, string) (any, error) {
	return func(spec ports.PageSpec, expression string) (any, error) {
		switch {
		case expression == "window.oacInspect.breakpoints()":
			return []int{700}, nil
		case strings.HasPrefix(expression, "window.oacInspect.checkResized") && spec.Width >= from && spec.Width <= to:
			return []rendering.Finding{{Rule: "text-clipped", Severity: "error", ID: "a/p", Message: "is cut"}}, nil
		}
		return nil, nil
	}
}

func TestCheck_looksAtTheWidthsBetweenTheFrames(t *testing.T) {
	for _, c := range []struct {
		name, sizes string
		from, to    int
		want        string
	}{
		{"both sides of a breakpoint", `"phone","desktop"`, 701, 1100, "error text-clipped a/p: between 701 and 1024 px wide: is cut"},
		{"in whatever order the frames are", `"desktop","phone"`, 1920, 5000, "error text-clipped a/p: between 1920 and 2560 px wide: is cut"},
		{"next to a sheet of paper", `"a4","phone"`, 0, 320, "error text-clipped a/p: at 320 px wide: is cut"},
		{"a narrow phone", `"phone"`, 0, 320, "error text-clipped a/p: at 320 px wide: is cut"},
		{"no computer for a design of phones", `"phone"`, 481, 5000, "no problems in 1 frame, from 320 to 480 px wide"},
		{"no computer for a design of tablets", `"tablet"`, 1024, 5000, "no problems in 1 frame, from 320 to 1023 px wide"},
		{"a phone that the canvas does not show", `"desktop"`, 0, 400, "warn text-clipped a/p: between 320 and 390 px wide: is cut"},
		{"a large monitor", `"desktop"`, 2000, 5000, "error text-clipped a/p: at 2560 px wide: is cut"},
		{"paper has one width", `"a4"`, 0, 5000, "no problems in 1 frame\n"},
		{"so has a poster", `"1080x1350"`, 0, 5000, "no problems in 1 frame\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var frames []string
			for i, size := range strings.Split(c.sizes, ",") {
				frames = append(frames, fmt.Sprintf(`{"id":"f%d","board":"a","size":%s}`, i, size))
			}
			f := open(t, map[string]string{
				"boards/a.html": `<main><p data-id="p">a</p></main>`,
				"canvas.json":   `{"pages":[{"id":"m","sections":[{"id":"s","frames":[` + strings.Join(frames, ",") + `]}]}]}`,
			})
			f.browser.Answer = atWidths(c.from, c.to)
			out, err := f.service.Check(t.Context(), rendering.CheckInput{})
			if err != nil || !strings.Contains(out.Text(), c.want) {
				t.Errorf("%v\n%s", err, out.Text())
			}
			if f.browser.OpenPages() != 0 {
				t.Error("a page was left open")
			}
		})
	}
}

func TestCheck_looksAtTheStatesThatNoFrameShows(t *testing.T) {
	f := open(t, map[string]string{
		"boards/a.html": `<script type="application/json" data-state>{"status":{"values":["idle","sent","error"],"default":"idle"},"open":false}</script>
<main><p data-id="p" data-if="open || status != 'idle'">a</p></main>`,
		"canvas.json": `{"pages":[{"id":"m","sections":[{"id":"s","frames":[{"id":"a","board":"a","size":"a4"},{"id":"sent","board":"a","size":"a4","state":{"status":"sent"}}]}]}]}`,
	})
	f.browser.Answer = func(spec ports.PageSpec, expression string) (any, error) {
		if strings.Contains(spec.URL, "error") && strings.HasPrefix(expression, "window.oacInspect.checkResized") {
			return []rendering.Finding{{Rule: "contrast", Severity: "error", ID: "a/p", Message: "low"}}, nil
		}
		return nil, nil
	}
	out, err := f.service.Check(t.Context(), rendering.CheckInput{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a with open = true", `a with status = "error"`}; !slices.Equal(out.States, want) {
		t.Errorf("states = %q", out.States)
	}
	if want := "a with status = \"error\", which no frame shows\n  error contrast a/p: low\n"; !strings.Contains(out.Text(), want) {
		t.Error(out.Text())
	}
	if one, err := f.service.Check(t.Context(), rendering.CheckInput{Target: "sent"}); err != nil || len(one.States) != 0 {
		t.Errorf("a single frame: %q %v", one.States, err)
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

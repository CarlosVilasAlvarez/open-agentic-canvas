package editing_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/editing"
)

const page = "<main><p>Hi</p></main>"

func TestWrite_createsABoardWithAFrame(t *testing.T) {
	f := start(t, nil)
	out, err := f.service.Write(ctx, editing.WriteInput{Target: "cart", Content: ptr(page)})
	f.ok(err)
	f.file("boards/cart.html", page+"\n")
	contains(t, f.disk.Text("canvas.json"), `"id": "cart"`, `"board": "cart"`, `"size": "desktop"`)
	has(t, out.Frames, "cart")
	contains(t, out.Text(), "rev 1: boards/cart.html, canvas.json\nnew frames: cart")
	f.committed(1, "write")

	out, err = f.service.Write(ctx, editing.WriteInput{Target: "cart", Content: ptr("<main></main>"), Size: "phone"})
	f.ok(err)
	has(t, out.Frames)
	contains(t, out.Text(), "keeps its frames")
}

func TestWrite_severalFilesInOneRevision(t *testing.T) {
	f := start(t, map[string]string{"canvas.json": canvasWith(cartFrame)})
	out, err := f.service.Write(ctx, editing.WriteInput{Size: "phone", Section: "shop", Title: "Pay", Files: []editing.WriteFile{
		{Target: "pay", Content: `<main><c-tag></c-tag></main>`},
		{Target: "c-tag", Content: `<b>t</b>`},
		{Target: "styles.css", Content: ""},
		{Target: "assets/a.svg", Content: "<svg></svg>"},
	}})
	f.ok(err)
	f.committed(2, "write")
	has(t, out.Frames, "pay")
	f.file("components/tag.html", "<b>t</b>\n")
	f.file("styles.css", "")
	contains(t, f.disk.Text("canvas.json"), `"title": "Pay"`, `"size": "phone"`)
}

func TestWrite_placesOnTheCanvasItWrites(t *testing.T) {
	f := start(t, nil)
	out, err := f.service.Write(ctx, editing.WriteInput{Files: []editing.WriteFile{
		{Target: "canvas.json", Content: canvasWith(cartFrame)},
		{Target: "cart", Content: page}, {Target: "pay", Content: page},
	}})
	f.ok(err)
	has(t, out.Frames, "pay")
	contains(t, f.disk.Text("canvas.json"), `"id": "shop"`, `"id": "pay"`)
}

func TestWrite_withoutAFrame(t *testing.T) {
	f := start(t, nil)
	out, err := f.service.Write(ctx, editing.WriteInput{Target: "cart", Content: ptr(page), Place: ptr(false)})
	f.ok(err)
	has(t, out.Changed, "boards/cart.html")
	out, err = f.service.Write(ctx, editing.WriteInput{Target: "cart", Content: ptr(page), Place: ptr(true)})
	f.ok(err)
	has(t, out.Frames, "cart")
	out, err = f.service.Write(ctx, editing.WriteInput{Target: "app.json", Content: ptr("{}"), Size: "phone"})
	f.ok(err)
	contains(t, out.Text(), "only apply to boards")
}

func TestWrite_faults(t *testing.T) {
	cases := []struct {
		in   editing.WriteInput
		code string
	}{
		{editing.WriteInput{}, "write.input"},
		{editing.WriteInput{Content: ptr("x")}, "write.input"},
		{editing.WriteInput{Target: "a", Files: []editing.WriteFile{{Target: "b"}}}, "write.input"},
		{editing.WriteInput{Files: []editing.WriteFile{{Target: "a", Content: page}, {Target: "boards/a.html", Content: page}}}, "write.input"},
		{editing.WriteInput{Target: "A B", Content: ptr(page)}, "target.name"},
		{editing.WriteInput{Target: "a", Content: ptr("<main>")}, "markup.unclosed"},
		{editing.WriteInput{Target: "a", Content: ptr(page), Size: "huge"}, "canvas.size"},
		{editing.WriteInput{Target: "canvas.json", Content: ptr("{")}, "canvas.syntax"},
		{editing.WriteInput{Files: []editing.WriteFile{{Target: "canvas.json", Content: "{"}, {Target: "a", Content: page}}}, "canvas.syntax"},
	}
	for _, c := range cases {
		f := start(t, nil)
		_, err := f.service.Write(ctx, c.in)
		f.fails(err, c.code, "")
		f.file("boards/a.html", "")
	}
	f := start(t, map[string]string{"canvas.json": "{"})
	_, err := f.service.Write(ctx, editing.WriteInput{Target: "a", Content: ptr(page)})
	f.fails(err, "canvas.syntax", "")
}

func TestWrite_refusesToEmptyAFileByAccident(t *testing.T) {
	files := map[string]string{
		"canvas.json": canvasWith(cartFrame), "tokens.json": `{"color":{"ink":"#000"}}`,
		"styles.css": "a{}", "assets/a.svg": "<svg/>", "boards/cart.html": page,
	}
	f := start(t, files)
	for _, target := range []string{"canvas.json", "tokens.json", "styles.css", "assets/a.svg"} {
		_, err := f.service.Write(ctx, editing.WriteInput{Target: target})
		f.fails(err, "input.required", "content")
		f.file(target, files[target])
	}
	for target, content := range map[string]string{"canvas.json": "{}", "tokens.json": ""} {
		_, err := f.service.Write(ctx, editing.WriteInput{Target: target, Content: ptr(content)})
		f.fails(err, "write.input", target)
		f.file(target, files[target])
	}
	for _, target := range []string{"styles.css", "assets/a.svg"} {
		_, err := f.service.Write(ctx, editing.WriteInput{Target: target, Content: ptr("")})
		f.ok(err)
		f.file(target, "")
	}
}

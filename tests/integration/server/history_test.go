//go:build integration

package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (p *project) file(name, text string) {
	p.t.Helper()
	path := filepath.Join(p.root, "design", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

// operation calls an operation and decodes its answer.
func (p *project) operation(url, name, input string, out any) {
	p.t.Helper()
	got := do(p.t, "POST", url+"/api/"+name+"?pictures=inline", input, p.authorised(asJSON))
	if got.status != 200 {
		p.t.Fatalf("%s %s: %d %s", name, input, got.status, got.body)
	}
	if err := json.Unmarshal([]byte(got.body), out); err != nil {
		p.t.Fatalf("%s: %v %.300s", name, err, got.body)
	}
}

func (p *project) rev(url string) int {
	p.t.Helper()
	var status struct{ Rev int }
	p.operation(url, "status", "{}", &status)
	return status.Rev
}

func (p *project) picture(url, input string) image.Image {
	p.t.Helper()
	var shot struct{ Pictures []struct{ Data []byte } }
	p.operation(url, "screenshot", input, &shot)
	if len(shot.Pictures) != 1 {
		p.t.Fatalf("screenshot %s: %d pictures", input, len(shot.Pictures))
	}
	picture, err := png.Decode(bytes.NewReader(shot.Pictures[0].Data))
	if err != nil {
		p.t.Fatal(err)
	}
	return picture
}

func colourAt(picture image.Image, x, y int) color.RGBA {
	return color.RGBAModel.Convert(picture.At(x, y)).(color.RGBA)
}

var (
	red    = color.RGBA{255, 0, 0, 255}
	green  = color.RGBA{0, 255, 0, 255}
	blue   = color.RGBA{0, 0, 255, 255}
	yellow = color.RGBA{255, 255, 0, 255}
)

func square(colour string) string {
	return `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><rect width="100" height="100" fill="` + colour + `"/></svg>`
}

// Three squares one under the other: the colour of a token, an asset and a component.
const pastBoard = `<style>body{margin:0}div,img{display:block;width:100px;height:100px}.token{background:var(--color-accent)}</style>
<main><div class="token"></div><img src="assets/mark.svg" alt="mark"><c-badge></c-badge><h1>%s</h1></main>`

func TestHistory_showsAnOldRevisionWithItsOwnContentTokensAndAssets(t *testing.T) {
	p := newProject(t)
	p.file("tokens.json", `{"color":{"accent":"#ff0000"}}`)
	p.file("assets/mark.svg", square("#00ff00"))
	p.file("components/badge.html", `<style>.badge{background:#ffff00}</style><div class="badge"></div>`)
	p.file("boards/cart.html", fmt.Sprintf(pastBoard, "Old words"))
	p.file("canvas.json", `{"pages":[{"id":"main","sections":[{"id":"s","frames":[{"id":"cart","board":"cart","size":"phone"}]}]}]}`)
	url := p.url()
	old := p.rev(url)

	p.ok("tokens", "--set", `{"color.accent":"#0000ff"}`)
	p.file("assets/mark.svg", square("#ff0000"))
	p.ok("status")
	p.ok("write", "components/badge.html", `<style>.badge{background:#00ff00}</style><div class="badge"></div>`)
	p.ok("write", "cart", fmt.Sprintf(pastBoard, "New words"))

	// The past survives a restart: it is read from the history, not from memory.
	p.ok("stop")
	url = p.url()

	now := p.picture(url, `{"target":"cart"}`)
	then := p.picture(url, fmt.Sprintf(`{"target":"cart","rev":%d}`, old))
	for _, test := range []struct {
		name string
		y    int
		now  color.RGBA
		then color.RGBA
	}{
		{"token", 50, blue, red},
		{"asset", 150, red, green},
		{"component", 250, green, yellow},
	} {
		if got := colourAt(now, 50, test.y); got != test.now {
			t.Errorf("%s now is %v, want %v", test.name, got, test.now)
		}
		if got := colourAt(then, 50, test.y); got != test.then {
			t.Errorf("%s of revision %d is %v, want %v", test.name, old, got, test.then)
		}
	}

	for path, want := range map[string]string{
		fmt.Sprintf("/render/at/%d/cart", old):            "Old words",
		fmt.Sprintf("/render/at/%d/assets/mark.svg", old): `fill="#00ff00"`,
		"/render/cart":            "New words",
		"/render/assets/mark.svg": `fill="#ff0000"`,
		"/history/cart":           "compare.js",
	} {
		if got := do(t, "GET", url+path, "", nil); got.status != 200 || !strings.Contains(got.body, want) {
			t.Errorf("%s: %d %.300s", path, got.status, got.body)
		}
	}
	checkLooks(t, url, old)
	for path, code := range map[string]string{
		"/render/at/999/cart":                             "history.missing",
		"/render/at/0/cart":                               "history.missing",
		"/view/thumb/cart?w=100&rev=999":                  "history.missing",
		"/view/history/nope":                              `"code"`,
		fmt.Sprintf("/render/at/%d/assets/none.svg", old): `"code"`,
	} {
		if got := do(t, "GET", url+path, "", nil); got.status != 404 || !strings.Contains(got.body, code) {
			t.Errorf("%s: %d %.300s", path, got.status, got.body)
		}
	}
	_, errs, exit := p.run("", "screenshot", "cart", "--rev", "999")
	if exit != 1 || !strings.HasPrefix(errs, "history.missing: ") || !strings.Contains(errs, "\nfix: ") {
		t.Errorf("exit %d: %q", exit, errs)
	}
}

// checkLooks reads what the history page draws: the looks newest first, each with its picture.
func checkLooks(t *testing.T, url string, old int) {
	t.Helper()
	var history struct {
		Looks []struct {
			Rev    int
			Hash   string
			Height int
		}
	}
	got := do(t, "GET", url+"/view/history/cart", "", nil)
	if got.status != 200 || json.Unmarshal([]byte(got.body), &history) != nil {
		t.Fatalf("history: %d %s", got.status, got.body)
	}
	pictures, listed := map[string]bool{}, false
	for i, look := range history.Looks {
		if i > 0 && look.Rev >= history.Looks[i-1].Rev {
			t.Errorf("not newest first: %+v", history.Looks)
		}
		listed = listed || look.Rev == old
		picture := do(t, "GET", fmt.Sprintf("%s/view/thumb/cart?w=100&v=%s&rev=%d", url, look.Hash, look.Rev), "", nil)
		if picture.status != 200 || !strings.HasPrefix(picture.body, "RIFF") || look.Height != 844 {
			t.Errorf("revision %d: %d %.40q height %d", look.Rev, picture.status, picture.body, look.Height)
		}
		pictures[picture.body] = true
	}
	// Now, then the board, the component, the asset and the token each as they were before.
	if len(history.Looks) != 5 || len(pictures) != 5 || !listed {
		t.Errorf("%d looks, %d different pictures, revision %d listed %t: %s", len(history.Looks), len(pictures), old, listed, got.body)
	}
}

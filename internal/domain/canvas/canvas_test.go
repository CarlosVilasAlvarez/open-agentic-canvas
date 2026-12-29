package canvas_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
)

const sample = `{"title":"Shop","pages":[{"id":"checkout","title":"Checkout","sections":[
 {"id":"cart","title":"Cart","note":"Paying.","frames":[
  {"id":"cart","board":"cart","size":"phone"},
  {"id":"cart-error","board":"cart","size":"phone","state":{"status":"error","n":12345678901234567},"title":"Declined"}]},
 {"id":"other","title":"Other","frames":[{"id":"cart-item","board":"cart-item","size":"300xauto"}]}]}]}`

func parse(t *testing.T, data string) *canvas.Canvas {
	t.Helper()
	c, err := canvas.Parse("canvas.json", []byte(data))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func code(err error) string {
	var f *fault.Error
	if errors.As(err, &f) {
		return f.Code
	}
	return ""
}

func changes(t *testing.T, data string) []canvas.Change {
	t.Helper()
	var list []canvas.Change
	if err := json.Unmarshal([]byte(data), &list); err != nil {
		t.Fatal(err)
	}
	return list
}

func ids(c *canvas.Canvas) []string {
	var list []string
	for _, f := range c.Frames() {
		list = append(list, f.ID)
	}
	return list
}

func TestParse_roundTripsAndKeepsBigNumbers(t *testing.T) {
	c := parse(t, sample)
	again := parse(t, string(c.Encode()))
	if string(again.Encode()) != string(c.Encode()) || !strings.Contains(string(c.Encode()), "12345678901234567") {
		t.Errorf("got %s", c.Encode())
	}
	if f, ok := c.Frame("cart-error"); !ok || f.Title != "Declined" {
		t.Errorf("got %+v", f)
	}
	if len(c.FramesOf("cart")) != 2 {
		t.Error("cart has two frames")
	}
	blank := parse(t, "")
	if len(blank.Pages) != 1 || blank.Pages[0].ID != "main" || blank.Pages[0].Title != "Main" {
		t.Errorf("got %+v", blank)
	}
}

func TestParse_refusesWrongFiles(t *testing.T) {
	section := func(frames string) string {
		return `{"pages":[{"id":"p","sections":[{"id":"s","frames":[` + frames + `]}]}]}`
	}
	cases := []struct{ data, code, says string }{
		{`{"pages":`, "canvas.syntax", "line 1"},
		{`{"pages":[{"id":"p","x":1}]}`, "canvas.syntax", `pages[0]: unknown field "x", the fields here are id, title, sections`},
		{`{"pages":{}}`, "canvas.syntax", "pages: expected a list"},
		{`{"title":1}`, "canvas.syntax", "expected text"},
		{`null`, "canvas.syntax", "expected an object"},
		{`{"pages":[{"id":"P"}]}`, "canvas.id", `"P"`},
		{`{"pages":[{"id":"p"},{"id":"p"}]}`, "canvas.duplicate_id", `"p"`},
		{section(`{"id":"a","board":"b","size":"phone"},{"id":"a","board":"b","size":"phone"}`), "canvas.duplicate_id", "frames"},
		{section(`{"id":"a","board":"b","size":"20x20"}`), "canvas.size", `frame "a"`},
		{section(`{"id":"a","board":"B","size":"phone"}`), "canvas.id", "board"},
	}
	for _, c := range cases {
		_, err := canvas.Parse("canvas.json", []byte(c.data))
		if code(err) != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v", c.data, err)
		}
	}
}

func TestParseSize_readsPresetsAndCustomSizes(t *testing.T) {
	cases := []struct {
		in   string
		want canvas.Size
		ok   bool
	}{
		{"phone", canvas.Size{Width: 390, Height: 844}, true},
		{"page", canvas.Size{Width: 1280, Auto: true}, true},
		{"40x40000", canvas.Size{Width: 40, Height: 40000}, true},
		{"500xauto", canvas.Size{Width: 500, Auto: true}, true},
		{"39x100", canvas.Size{}, false},
		{"100x40001", canvas.Size{}, false},
		{"autox100", canvas.Size{}, false},
	}
	for _, c := range cases {
		got, err := canvas.ParseSize(c.in)
		if got != c.want || (err == nil) != c.ok {
			t.Errorf("ParseSize(%q) = %+v, %v", c.in, got, err)
		}
	}
	if !slices.Contains(canvas.Presets(), "a4-flow") {
		t.Error("presets must include a4-flow")
	}
}

func TestApply_addsFramesWithReadableIDs(t *testing.T) {
	c := parse(t, "")
	result, err := c.Apply(changes(t, `[
	 {"op":"add-frame","board":"cart","size":"phone"},
	 {"op":"add-frame","board":"cart","size":"phone","state":{"status":"error"}},
	 {"op":"add-frame","board":"cart","size":"desktop","theme":"dark"},
	 {"op":"add-frame","board":"cart","size":"phone"},
	 {"op":"add-frame","board":"cart","size":"phone","id":"mine","after":"cart"}]`))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cart", "mine", "cart-error", "cart-desktop-dark", "cart-2"}
	if !slices.Equal(ids(c), want) || !slices.Equal(result.Added, want) {
		t.Errorf("got %v, %+v", ids(c), result)
	}
	if s := c.Pages[0].Sections[0]; s.ID != "cart" || s.Title != "Cart" {
		t.Errorf("got %+v", s)
	}
}

func TestApply_matrixGroupsByStateAndSkipsWhatExists(t *testing.T) {
	c := parse(t, "")
	matrix := `[{"op":"matrix","board":"cart","sizes":["phone","desktop"],"states":[{"name":"idle"},{"name":"error","state":{"status":"error"}}]}]`
	if _, err := c.Apply(changes(t, matrix)); err != nil {
		t.Fatal(err)
	}
	want := []string{"cart", "cart-desktop", "cart-error", "cart-error-desktop"}
	if !slices.Equal(ids(c), want) {
		t.Errorf("got %v", ids(c))
	}
	result, err := c.Apply(changes(t, matrix))
	if err != nil || len(result.Added) != 0 || len(c.Frames()) != 4 {
		t.Errorf("got %+v, %v", result, err)
	}
}

func TestApply_editsMovesAndRemoves(t *testing.T) {
	c := parse(t, sample)
	result, err := c.Apply(changes(t, `[
	 {"op":"update-frame","id":"cart-error","title":"","state":{},"size":"laptop"},
	 {"op":"move-frame","id":"cart","after":"cart-item"},
	 {"op":"remove-frame","id":"cart-item"},
	 {"op":"add-page","title":"Second page"},
	 {"op":"add-section","title":"New things","page":"second-page","note":"n"},
	 {"op":"update-section","id":"new-things","title":"Newer","note":""},
	 {"op":"move-section","id":"cart","page":"second-page","first":true},
	 {"op":"move-frame","id":"cart","section":"fresh","page":"third"},
	 {"op":"update-page","id":"third","title":"3"},
	 {"op":"remove-section","id":"new-things"},
	 {"op":"remove-page","id":"checkout"},
	 {"op":"set-title","title":"Store"}]`))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids(c), []string{"cart-error", "cart"}) || c.Title != "Store" || len(c.Pages) != 2 {
		t.Errorf("got %v %s", ids(c), c.Encode())
	}
	if !slices.Equal(result.Removed, []string{"cart-item"}) || !slices.Equal(result.Changed, []string{"cart-error", "cart"}) {
		t.Errorf("got %+v", result)
	}
	if f, _ := c.Frame("cart-error"); f.State != nil || f.Title != "" || f.Size != "laptop" {
		t.Errorf("got %+v", f)
	}
}

func TestApply_changesNothingWhenOneChangeFails(t *testing.T) {
	cases := []struct{ change, code string }{
		{`{"op":"paint"}`, "canvas.change"},
		{`{"op":"remove-frame","id":"cart","title":"x"}`, "canvas.change"},
		{`{"op":"add-frame","board":"cart"}`, "canvas.change"},
		{`{"op":"remove-frame","id":"nope"}`, "canvas.missing"},
		{`{"op":"add-frame","board":"cart","size":"huge"}`, "canvas.size"},
		{`{"op":"add-frame","board":"cart","size":"phone","id":"cart"}`, "canvas.duplicate_id"},
		{`{"op":"add-frame","board":"cart","size":"phone","after":"nope"}`, "canvas.missing"},
		{`{"op":"add-frame","board":"cart","size":"phone","section":"cart","page":"else"}`, "canvas.change"},
		{`{"op":"move-frame","id":"cart"}`, "canvas.change"},
		{`{"op":"move-frame","id":"cart","first":true,"after":"cart-error"}`, "canvas.change"},
		{`{"op":"move-section","id":"cart"}`, "canvas.change"},
		{`{"op":"add-section","title":""}`, "canvas.change"},
		{`{"op":"add-section","title":"A","id":"cart"}`, "canvas.duplicate_id"},
		{`{"op":"matrix","board":"cart","sizes":["phone"],"states":[{"name":"Bad"}]}`, "canvas.change"},
		{`{"op":"remove-page","id":"checkout"}`, "canvas.last_page"},
		{`{"op":"update-page","id":"nope","title":"x"}`, "canvas.missing"},
	}
	for _, tc := range cases {
		c := parse(t, sample)
		before := string(c.Encode())
		_, err := c.Apply(changes(t, `[{"op":"set-title","title":"x"},`+tc.change+`]`))
		if code(err) != tc.code || !strings.HasPrefix(err.Error(), "change 1 (") {
			t.Errorf("%s: got %v", tc.change, err)
		}
		if string(c.Encode()) != before {
			t.Errorf("%s: the canvas changed", tc.change)
		}
	}
}

func TestRenameBoard_renamesItsFramesOnly(t *testing.T) {
	c := parse(t, sample)
	c.RenameBoard("cart", "basket")
	if !slices.Equal(ids(c), []string{"basket", "basket-error", "cart-item"}) || len(c.FramesOf("basket")) != 2 {
		t.Errorf("got %v", ids(c))
	}
}

func TestRemoveBoard_returnsTheRemovedFrames(t *testing.T) {
	c := parse(t, sample)
	clone := c.Clone()
	if got := c.RemoveBoard("cart"); !slices.Equal(got, []string{"cart", "cart-error"}) {
		t.Errorf("got %v", got)
	}
	if len(c.Frames()) != 1 || len(clone.Frames()) != 3 {
		t.Error("the clone must keep its frames")
	}
}

func TestSize_mediumSaysWhereADesignIsSeen(t *testing.T) {
	for size, want := range map[string]canvas.Medium{
		"phone": canvas.Screen, "desktop": canvas.Screen, "page": canvas.Screen, "600xauto": canvas.Screen, "375x812": canvas.Screen,
		"a4": canvas.Paper, "a4-flow": canvas.Paper, "794xauto": canvas.Paper, "letter": canvas.Paper,
		"wide": canvas.Picture, "square": canvas.Picture, "1080x1350": canvas.Picture, "300x250": canvas.Picture,
	} {
		parsed, err := canvas.ParseSize(size)
		if err != nil || parsed.Medium() != want {
			t.Errorf("%s: %v %v", size, parsed.Medium(), err)
		}
	}
}

func TestApply_foldsAccentsInTheIDsItDerives(t *testing.T) {
	c := parse(t, "")
	if _, err := c.Apply(changes(t, `[{"op":"add-page","title":"Añadir más"},{"op":"add-section","title":"Envío","page":"anadir-mas"}]`)); err != nil {
		t.Fatal(err)
	}
	if p := c.Pages[1]; p.ID != "anadir-mas" || p.Sections[0].ID != "envio" {
		t.Errorf("got %s", c.Encode())
	}
}

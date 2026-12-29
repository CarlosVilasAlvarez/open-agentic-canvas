package delivering_test

import (
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
)

func element(oid, color string, x int) map[string]any {
	return map[string]any{"oid": oid, "color": color, "box": map[string]int{"X": x, "Y": 0, "W": 10, "H": 10}}
}

func TestCompare_boxesWhatDiffersAndNamesTheElements(t *testing.T) {
	f := open(t, shop)
	f.answers["oacCapture.elements()"] = []any{element("cart/pay", "red", 0)}
	out, err := f.service.Compare(t.Context(), delivering.CompareInput{Target: "cart", With: "http://other/"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Same >= 100 || len(out.Regions) != 1 || out.Regions[0].Elements[0] != "cart/pay" || len(out.Pictures()) != 1 ||
		!strings.Contains(out.Text(), "1 area(s) differ") {
		t.Fatal(out.Text())
	}
	out, err = f.service.Compare(t.Context(), delivering.CompareInput{Target: "cart", With: "http://other/", Mask: []string{"pay"}})
	if err != nil || out.Same != 100 {
		t.Fatal(out.Text(), err)
	}
}

func TestCompare_takesAFrameOrAPictureOfTheProject(t *testing.T) {
	f := open(t, shop)
	out, err := f.service.Compare(t.Context(), delivering.CompareInput{Target: "cart", With: "done", Size: "400x400"})
	if err != nil || out.Same != 100 || !strings.Contains(out.Text(), "no area differs") {
		t.Fatal(out.Text(), err)
	}
	f.project.files["was.png"] = f.project.files[out.Picture]
	out, err = f.service.Compare(t.Context(), delivering.CompareInput{Target: "cart", With: "was.png"})
	if err != nil || !strings.Contains(out.Text(), "sizes differ") {
		t.Fatal(out.Text(), err)
	}
}

func TestCompare_refusesWhatItCannot(t *testing.T) {
	f := open(t, shop)
	f.project.files["bad.png"] = "no"
	for with, code := range map[string]string{"nothing": "compare.with", "bad.png": "compare.with", "gone.png": "file.missing"} {
		_, err := f.service.Compare(t.Context(), delivering.CompareInput{Target: "cart", With: with})
		wantFault(t, err, code)
	}
	_, err := f.service.Compare(t.Context(), delivering.CompareInput{Target: "cart", With: "done", Mask: []string{"clock"}})
	wantFault(t, err, "compare.with")
}

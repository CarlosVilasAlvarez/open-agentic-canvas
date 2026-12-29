package delivering_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
)

func TestHandoff_describesScreensComponentsAndFlows(t *testing.T) {
	f := open(t, shop)
	out, err := f.service.Handoff(t.Context(), delivering.HandoffInput{Targets: []string{"cart"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"# Handoff: Shop", "color-ink=#102030", "## Screen cart", `Part of "Cart": Pay fast`, `one of ["idle","sent"]`,
		"color=color-ink", "shown if status == 'sent'", "link next → done", "opacity 0 → 1", "From 390 wide to 1440 wide",
		"main: display default → grid", "pay: not there", "### c-tag", `prop label: default "x" (variants ["x","new"])`, "slots: children",
		`1. tap pay (once)  2. set {"status":"idle"}  3. type into pay "1"  4. expect done`,
	} {
		if !strings.Contains(out.Text(), want) {
			t.Errorf("misses %q in\n%s", want, out.Text())
		}
	}
}

func TestHandoff_writesAFolder(t *testing.T) {
	f := open(t, shop)
	out, err := f.service.Handoff(t.Context(), delivering.HandoffInput{Out: "handoff", Format: "html"})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"README.md", "tokens.css", "theme.css", "boards/cart.html", "boards/cart.source.html", "components/tag.html", "assets/dot.svg", "pictures/cart-desktop.png"} {
		if f.project.files["handoff/"+name] == "" {
			t.Errorf("no %s", name)
		}
	}
	if !strings.Contains(out.Text(), "handoff/README.md") || strings.Contains(f.project.files["handoff/README.md"], "useState") {
		t.Error(out.Text())
	}
}

func TestHandoff_leavesBoardsOutOfALongAnswer(t *testing.T) {
	design := maps.Clone(shop)
	design["boards/a.html"], design["boards/b.html"], design["boards/c.html"] = "<p>a</p>", "<p>b</p>", "<p>c</p>"
	f := open(t, design)
	out, err := f.service.Handoff(t.Context(), delivering.HandoffInput{})
	if err != nil || len(out.Boards) != 3 || len(out.More) != 2 || !strings.Contains(out.Text(), "not described") {
		t.Fatal(out.Boards, out.More, err)
	}
	_, err = f.service.Handoff(t.Context(), delivering.HandoffInput{Format: "vue"})
	wantFault(t, err, "handoff.format")
}

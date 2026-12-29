package delivering_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
)

func wantClosings(t *testing.T, text string, styles, scripts int) {
	t.Helper()
	lower := strings.ToLower(text)
	if strings.Count(lower, "</style") != styles || strings.Count(lower, "</script") != scripts {
		t.Errorf("want %d </style and %d </script in\n%s", styles, scripts, text)
	}
}

func TestImport_theStylesOfAPageCannotEndTheirElement(t *testing.T) {
	f := open(t, shop)
	f.answers["oacCapture.page()"] = map[string]any{"html": "<div>x</div>", "css": "a{}</STYLE ><p>out</p>"}
	if _, err := f.service.Import(t.Context(), delivering.ImportInput{From: "http://site.test/", As: "x"}); err != nil {
		t.Fatal(err)
	}
	wantClosings(t, f.file("boards/x.html"), 1, 0)
}

func TestHandoff_theStylesOfTheDesignCannotEndTheirElement(t *testing.T) {
	design := maps.Clone(shop)
	design["styles.css"] = "a{}</STYLE ><p>out</p>"
	f := open(t, design)
	if _, err := f.service.Handoff(t.Context(), delivering.HandoffInput{Targets: []string{"done"}, Out: "h"}); err != nil {
		t.Fatal(err)
	}
	wantClosings(t, f.project.files["h/boards/done.html"], 1, 0)
}

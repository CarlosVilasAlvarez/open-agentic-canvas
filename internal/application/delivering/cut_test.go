package delivering_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/delivering"
)

func TestHandoff_cutsLongValuesBetweenCharacters(t *testing.T) {
	f := open(t, map[string]string{
		"boards/a.html": `<script type="application/json" data-state>{"note":"` + strings.Repeat("€", 60) + `"}</script><main>a</main>`,
	})
	f.layouts["a"] = delivering.Layout{Elements: []delivering.Measured{
		{ID: "a/main", Tag: "main", Styles: map[string]delivering.Style{"font-family": {Value: "a" + strings.Repeat("€", 30)}}},
	}}
	out, err := f.service.Handoff(t.Context(), delivering.HandoffInput{})
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(out.Text()) {
		if !utf8.ValidString(line) {
			t.Errorf("cut inside a character: %q", line)
		}
	}
}

func TestImport_cutsALongAddressBetweenCharacters(t *testing.T) {
	f := open(t, shop)
	f.answers["oacCapture.page()"] = map[string]any{
		"html":   "<div>x</div>",
		"assets": []map[string]string{{"token": "oac-asset-0.", "url": "https://gone.test/" + strings.Repeat("é", 60)}},
	}
	out, err := f.service.Import(t.Context(), delivering.ImportInput{From: "http://site.test/", As: "x"})
	if err != nil || len(out.Notes) != 1 || !utf8.ValidString(out.Notes[0]) {
		t.Errorf("%q %v", out.Notes, err)
	}
}

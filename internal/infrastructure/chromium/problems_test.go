package chromium_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/chromium"
)

func TestLatin_mendsOnlyWhatChromiumGarbled(t *testing.T) {
	for sent, want := range map[string]string{
		"Uncaught Error: a\ufff1o": "Uncaught Error: año",
		"Uncaught Error: año":      "Uncaught Error: año",
		"plain":                    "plain",
		"日本 \uff8a":                "日本 \uff8a",
	} {
		if got := chromium.Latin(sent); got != want {
			t.Errorf("%q became %q, want %q", sent, got, want)
		}
	}
}

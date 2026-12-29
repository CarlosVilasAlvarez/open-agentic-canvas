package stylesheet_test

import (
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/stylesheet"
)

func TestScan_boundsTheNamesOfNestedRules(t *testing.T) {
	for name, css := range map[string]string{
		"ampersands": "a{" + strings.Repeat("&&{", 60) + "x:y" + strings.Repeat("}", 61),
		"nesting":    strings.Repeat("a{", 100_000) + "x:y",
		"at-rules":   strings.Repeat("@media print{", 100_000) + "a{x:y",
	} {
		found := stylesheet.Scan(css)
		if len(found) != 1 || len(found[0].Selector) > 4096 || len(found[0].AtRule) > 4096 {
			t.Errorf("%s: %d declarations", name, len(found))
		}
	}
}

func TestScope_keepsDocumentSelectorsAheadOfTheComponent(t *testing.T) {
	tests := []struct{ css, want string }{
		{`[data-theme="dark"] .c{x:y}`, `[data-theme="dark"] :where(k) .c,[data-theme="dark"] :where(k).c{x:y}`},
		{`:root[data-theme=dark] > body p{x:y}`, `:root[data-theme=dark] > body :where(k) p,:root[data-theme=dark] > body p:where(k){x:y}`},
		{`[data-theme=dark]{x:y}`, `[data-theme=dark] :where(k){x:y}`},
		{`@starting-style{.c{x:y}}`, `@starting-style{:where(k) .c,:where(k).c{x:y}}`},
		{`@scope (.c) to (.d){p{x:y}}`, `@scope (:where(k) .c,:where(k).c) to (.d){p{x:y}}`},
		{`@scope{p{x:y}}`, `@scope (:where(k)){p{x:y}}`},
	}
	for _, tt := range tests {
		got := strings.ReplaceAll(strings.TrimSpace(stylesheet.Scope(tt.css, ":where(k)")), "\n", "")
		if got != tt.want {
			t.Errorf("%s:\n got %s\nwant %s", tt.css, got, tt.want)
		}
	}
}

package tokens_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/tokens"
)

func chain(length int, link, end string) string {
	var parts []string
	for i := range length {
		next := fmt.Sprintf("{g.a%d}", i+1)
		parts = append(parts, fmt.Sprintf(`"a%d":"%s"`, i, strings.ReplaceAll(link, "@", next)))
	}
	parts = append(parts, fmt.Sprintf(`"a%d":%q`, length, end))
	return `{"g":{` + strings.Join(parts, ",") + `}}`
}

func TestParse_refusesFilesThatCannotBecomeCSS(t *testing.T) {
	tests := []struct{ name, source, code string }{
		{"expanding references", chain(40, "@@", "x"), "tokens.value"},
		{"long chain", chain(200, "@", "x"), "tokens.reference"},
		{"long chain written backwards", `{"g":{"z":"x",` + backwards(200) + `}}`, "tokens.reference"},
		{"two paths, one variable", `{"color":{"ink":{"2":"#000"},"ink-2":"#fff"}}`, "tokens.name"},
		{"theme adds a taken variable", `{"color":{"ink":{"2":"#000"}},"themes":{"dark":{"color":{"ink-2":"#fff"}}}}`, "tokens.name"},
		{"text styles", `{"text":{"a":{"size":"1px"},"a-size":{"size":"2px"}}}`, "tokens.name"},
		{"group on a text style", `{"text-a":{"size":"3px"},"text":{"a":{"size":"1px"}}}`, "tokens.name"},
		{"open quote", `{"font":{"ui":"'Archivo, serif"}}`, "tokens.value"},
		{"open comment", `{"space":{"a":"8px /*"}}`, "tokens.value"},
		{"open parenthesis", `{"space":{"a":"calc(1px"}}`, "tokens.value"},
		{"stray parenthesis", `{"space":{"a":"1px)"}}`, "tokens.value"},
		{"trailing backslash", `{"space":{"a":"1px\\"}}`, "tokens.value"},
	}
	for _, tt := range tests {
		_, err := tokens.Parse("tokens.json", []byte(tt.source))
		var f *fault.Error
		if !errors.As(err, &f) || f.Code != tt.code || f.Fix == "" {
			t.Errorf("%s: got %.300v", tt.name, err)
		}
	}
}

func backwards(length int) string {
	parts := []string{`"a0":"{g.z}"`}
	for i := 1; i < length; i++ {
		parts = append(parts, fmt.Sprintf(`"a%d":"{g.a%d}"`, i, i-1))
	}
	return strings.Join(parts, ",")
}

func TestParse_keepsBalancedValues(t *testing.T) {
	source := `{"font":{"ui":"'It\\'s (one', 'Two )', serif"},"space":{"a":"calc(1px + var(--x, 2px)) /* why ) */"},` +
		`"themes":{"dark":{"space":{"a":"2px"}}}}`
	if _, err := tokens.Parse("tokens.json", []byte(source)); err != nil {
		t.Error(err)
	}
}

func TestImportCSS_leavesOutValuesThatWouldBeRefused(t *testing.T) {
	got := tokens.ImportCSS(`:root{--space-a:1px);--space-b:2px}`)
	space, _ := got["space"].(map[string]any)
	if len(space) != 1 || space["b"] != "2px" {
		t.Errorf("got %v", got)
	}
}

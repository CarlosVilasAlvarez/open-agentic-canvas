package tokens_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

func encoded(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestInline_givesEachThemeTheValueAndDropsTheVariables(t *testing.T) {
	flat := tokens.Flatten(tokens.ImportCSS(`
:root{--primary:222 47% 11%;--radius:8px;--brand:#f00;--color-primary:hsl(var(--primary));
--radius-lg:var(--radius);--radius-md:calc(var(--radius) - 2px);--color-ink:#111;--color-alias:var(--color-ink)}
.dark{--primary:210 40% 98%}`))
	flat.Inline()
	want := `{"":{"color.alias":"{color.ink}","color.ink":"#111","color.primary":"hsl(222 47% 11%)",` +
		`"other.brand":"#f00","radius.lg":"8px","radius.md":"calc(8px - 2px)"},"dark":{"color.primary":"hsl(210 40% 98%)"}}`
	if got := encoded(t, flat); got != want {
		t.Errorf("got %s", got)
	}
}

func TestInline_stopsAtVariablesThatLeadBackToThemselves(t *testing.T) {
	flat := tokens.Flatten(tokens.ImportCSS(":root{--a:var(--b) var(--b);--b:var(--a) var(--a);--color-x:var(--a)}"))
	flat.Inline()
	if _, ok := flat[""]["other.a"]; !ok {
		t.Errorf("a variable still referred to was dropped: %s", encoded(t, flat))
	}
	long := ":root{--a0:" + strings.Repeat("x", 100)
	for range 60 {
		long += " var(--b)"
	}
	flat = tokens.Flatten(tokens.ImportCSS(long + ";--b:" + strings.Repeat("y", 100) + ";--color-x:var(--a0)}"))
	flat.Inline()
	if got, _ := flat[""]["color.x"].(string); len(got) > 8<<10 {
		t.Errorf("grew to %d bytes", len(got))
	}
}

func TestNameColors_makesColorsOfTheVariablesThatHoldThem(t *testing.T) {
	flat := tokens.Flatten(tokens.ImportCSS(`
:root{--background:0 0% 100%;--card-foreground:222.2 84% 4.9%;--color-veil:0 0% 0% / 50%;--used:1 2% 3%;--color-x:hsl(var(--used));--gap:4px;--bg:#fff;--color-y:var(--gap)}
.dark{--background:0 0% 0%}`))
	added := flat.NameColors()
	if !slices.Equal(added, []string{"color.background", "color.bg", "color.card-foreground"}) {
		t.Errorf("added %v", added)
	}
	want := `{"":{"color.background":"hsl(0 0% 100%)","color.bg":"#fff","color.card-foreground":"hsl(222.2 84% 4.9%)","color.veil":"hsl(0 0% 0% / 50%)",` +
		`"color.x":"hsl({other.used})","color.y":"{other.gap}","other.gap":"4px","other.used":"1 2% 3%"},"dark":{"color.background":"hsl(0 0% 0%)"}}`
	if got := encoded(t, flat); got != want {
		t.Errorf("got %s", got)
	}
}

func TestFlat_putsChangesBackAsUpdateTakesThem(t *testing.T) {
	changes := map[string]any{
		"color":  map[string]any{"ink": "#000"},
		"text":   map[string]any{"title": map[string]any{"size": "2rem"}},
		"themes": map[string]any{"dark": map[string]any{"color": map[string]any{"ink": "#fff"}}},
	}
	if got := encoded(t, tokens.Flatten(changes).Changes()); got != encoded(t, changes) {
		t.Errorf("got %s", got)
	}
}

func TestIsDTCG_tellsDesignTokensFromOtherJSON(t *testing.T) {
	tests := map[string]bool{
		`{"color":{"a":{"$value":"#000"}}}`: true, `{"color":{"a":"#000"}}`: false, `[1]`: false, `{`: false,
	}
	for data, want := range tests {
		if tokens.IsDTCG([]byte(data)) != want {
			t.Errorf("%s: %v", data, !want)
		}
	}
}

func TestMatch_recognisesAnHSLTokenInWhatABrowserMeasures(t *testing.T) {
	set, err := tokens.Parse("tokens.json", []byte(`{"color":{"ink":"hsl(222 47% 11%)","veil":"hsla(-120deg, 100%, 50%, 0.5)","var":"hsl(var(--x))"}}`))
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string][]string{
		"rgb(15, 23, 41)": {"color-ink"}, "#0f1729": {"color-ink"}, "rgba(0, 0, 255, 0.5)": {"color-veil"},
		"hsl(var(--x))": {"color-var"}, "rgb(1, 2, 3)": nil,
	}
	for value, want := range tests {
		if got := set.Match("color", value); !slices.Equal(got, want) {
			t.Errorf("%s: %v", value, got)
		}
	}
}

// A variable used thousands of times must not be written out thousands of times.
func TestInline_doesNotGrowAValueWithoutEnd(t *testing.T) {
	flat := tokens.Flatten(tokens.ImportCSS(`:root{--a-b:` + strings.Repeat("x", 4000) + `;--color-x:` +
		strings.Repeat("var(--a-b) ", 20_000) + `}`))
	flat.Inline()
	if got, _ := flat[""]["color.x"].(string); len(got) == 0 || len(got) > 1<<20 {
		t.Errorf("a value of %d bytes", len(got))
	}
}

func TestFlat_aNameThatIsAValueAndAGroupAlwaysGivesTheSameChanges(t *testing.T) {
	flat := tokens.Flat{"": {"color.brand": "#111", "color.brand.500": "#222"}}
	first := encoded(t, flat.Changes())
	for range 100 {
		if got := encoded(t, flat.Changes()); got != first {
			t.Fatalf("%s and then %s", first, got)
		}
	}
}

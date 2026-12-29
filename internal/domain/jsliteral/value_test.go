package jsliteral_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsliteral"
)

// show writes a value compactly, "?" for what cannot be read.
func show(v jsliteral.Value) string {
	switch v.Type {
	case jsliteral.Text:
		return "'" + v.Text + "'"
	case jsliteral.Num, jsliteral.Word:
		return v.Text
	case jsliteral.Object:
		parts := make([]string, len(v.Entries))
		for i, e := range v.Entries {
			parts[i] = e.Key + ":" + show(e.Value)
		}
		return "{" + strings.Join(parts, " ") + "}"
	case jsliteral.List:
		parts := make([]string, len(v.Items))
		for i, item := range v.Items {
			parts[i] = show(item)
		}
		return "[" + strings.Join(parts, " ") + "]"
	}
	return "?"
}

func TestParse_readsLiteralsAndMarksWhatWouldHaveToRun(t *testing.T) {
	tests := []struct{ name, source, want string }{
		{"keys, texts, numbers and trailing commas", `{a: 'x', "b-c": "y", 2: -1.5, d: true, e: null,}`, "{a:'x' b-c:'y' 2:-1.5 d:true e:null}"},
		{"comments and templates without holes", "{ // one\n a: /* two */ `x`, b: `y${z}` }", "{a:'x' b:?}"},
		{"nested lists", `[1, ['a', {b: 2}], ]`, "[1 ['a' {b:2}]]"},
		{"type assertions keep the value", `{a: ['x'] as const, b: {c: 1} satisfies Record<string, number>, d: 2}`, "{a:['x'] b:{c:1} d:2}"},
		{"calls, variables, functions and sums", `{a: fn(1, {x: 2}), b: other.value, c: (theme) => ({y: theme}), d: 'a' + b, e: 1}`, "{a:? b:? c:? d:? e:1}"},
		{"spreads, shorthands, methods and computed keys", `{...base, colors, get(a) { return 1 }, [key]: 2, z: 3}`, "{...base:? colors:? get:? [computed]:? z:3}"},
		{"unterminated", `{a: {b: [1, 'x`, "{a:{b:[1 ?]}}"},
		{"stray closers", `{a: 1) ] ; b: 2}`, "{a:1 ]:? b:2}"},
		{"an escaped quote", `{a: 'It\'s'}`, "{a:'It's'}"},
		{"a regular expression with quotes", `{a: /['"}]/g, b: 1}`, "{a:? b:1}"},
	}
	for _, test := range tests {
		got, _ := jsliteral.Parse(jsliteral.Lex(test.source), 0)
		if show(got) != test.want {
			t.Errorf("%s: got %s, want %s", test.name, show(got), test.want)
		}
	}
}

func TestParse_takesHostileInputInLinearTime(t *testing.T) {
	inputs := map[string]string{
		"deep":             strings.Repeat("{a:[", 100_000),
		"unmatched quotes": strings.Repeat(`'\'`, 200_000),
		"open comments":    strings.Repeat("/*", 200_000),
		"slashes":          strings.Repeat("(/\\", 200_000),
		"templates":        strings.Repeat("`\\", 200_000),
	}
	for name, source := range inputs {
		started := time.Now()
		jsliteral.Parse(jsliteral.Lex(source), 0)
		if took := time.Since(started); took > 2*time.Second {
			t.Errorf("%s took %s", name, took)
		}
	}
}

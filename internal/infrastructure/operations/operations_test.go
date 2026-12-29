package operations_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/operations"
	"github.com/nemetoncollective/open-agentic-canvas/internal/testdoubles"
)

type item struct {
	Op   string  `json:"op" required:"true"`
	Size *string `json:"size,omitempty"`
}

type paging struct {
	Limit int `json:"limit,omitempty" doc:"how many"`
}

type input struct {
	paging
	Target  string             `json:"target" required:"true" doc:"what to change"`
	Names   []string           `json:"names,omitempty"`
	Scale   float64            `json:"scale,omitempty"`
	All     bool               `json:"all,omitempty"`
	Changes []item             `json:"changes,omitempty"`
	Values  map[string]*string `json:"values,omitempty"`
	State   map[string]any     `json:"state,omitempty"`
	Extra   any                `json:"extra,omitempty"`
	Area    string             `json:"area,omitempty" enum:"top,bottom"`
	Areas   []string           `json:"areas,omitempty" enum:"top,bottom"`
}

// echo returns what it was given.
func echo() operations.Operation {
	return operations.Define(operations.Operation{Name: "echo"}, func(_ context.Context, in input) (input, error) {
		return in, nil
	})
}

func run(t *testing.T, raw string) (input, *fault.Error) {
	t.Helper()
	result, err := echo().Run(context.Background(), json.RawMessage(raw))
	if err == nil {
		return *result.Value.(*input), nil
	}
	var f *fault.Error
	if !errors.As(err, &f) {
		t.Fatalf("not a fault: %v", err)
	}
	return input{}, f
}

func TestRun_acceptsTheHarmlessSlips(t *testing.T) {
	size := "phone"
	tests := []struct {
		name, raw string
		want      input
	}{
		{"one value for a list", `{"target":"a","names":"x"}`, input{Target: "a", Names: []string{"x"}}},
		{"a list as JSON text", `{"target":"a","names":"[\"x\",\"y\"]"}`, input{Target: "a", Names: []string{"x", "y"}}},
		{"numbers and booleans as text", `{"target":"a","limit":"3","scale":" 1.5","all":"true"}`,
			input{Target: "a", paging: paging{Limit: 3}, Scale: 1.5, All: true}},
		{"an object for a list of objects", `{"target":"a","changes":{"op":"x","size":"phone"}}`,
			input{Target: "a", Changes: []item{{Op: "x", Size: &size}}}},
		{"objects as JSON text", `{"target":"a","changes":["{\"op\":\"x\"}"],"state":"{\"n\":1}"}`,
			input{Target: "a", Changes: []item{{Op: "x"}}, State: map[string]any{"n": float64(1)}}},
		{"null where it means removal", `{"target":"a","values":{"x":null},"names":null,"extra":[null]}`,
			input{Target: "a", Values: map[string]*string{"x": nil}, Extra: []any{nil}}},
	}
	for _, test := range tests {
		got, f := run(t, test.raw)
		if f != nil {
			t.Errorf("%s: %v", test.name, f)
		} else if !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: got %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestRun_saysWhatIsWrongAndWhere(t *testing.T) {
	tests := []struct {
		name, raw, code, message, fix string
	}{
		{"broken JSON", `{"target":`, "input.syntax", "not valid JSON", "one JSON object"},
		{"two values", `{} {}`, "input.syntax", "after the JSON value", ""},
		{"not an object", `[1]`, "input.type", "input must be an object, not a list", ""},
		{"unknown field", `{"target":"a","nams":[]}`, "input.unknown_field", `no field "nams" in input`, `Did you mean "names"? The fields are limit, target`},
		{"far from any field", `{"target":"a","zzzzzzzz":1}`, "input.unknown_field", "zzzzzzzz", "The fields are"},
		{"unknown inside a list", `{"target":"a","changes":[{"op":"x","sise":"a"}]}`, "input.unknown_field", "changes[0]", `"size"`},
		{"missing", `{"names":[]}`, "input.required", "target is required", "what to change"},
		{"null is missing", `{"target":null}`, "input.required", "target is required", ""},
		{"missing inside", `{"target":"a","changes":[{}]}`, "input.required", "changes[0].op is required", "text"},
		{"wrong type", `{"target":12}`, "input.type", "target must be text, not the number 12", "Send target as text"},
		{"not a number", `{"target":"a","limit":"many"}`, "input.type", `limit must be a whole number, not the text "many"`, ""},
		{"a fraction", `{"target":"a","limit":1.5}`, "input.type", "a whole number", ""},
		{"infinite", `{"target":"a","scale":"Inf"}`, "input.type", "scale must be a number", ""},
		{"not a boolean", `{"target":"a","all":"yes"}`, "input.type", "true or false", ""},
		{"not a map", `{"target":"a","state":[1]}`, "input.type", "state must be an object", ""},
		{"wrong item", `{"target":"a","names":[true]}`, "input.type", "names[0] must be text, not true", ""},
		{"null item", `{"target":"a","names":[null]}`, "input.type", "names[0] must be text, not null", ""},
		{"wrong map value", `{"target":"a","values":{"k":{}}}`, "input.type", "values.k must be text, not an object", ""},
		{"long text is cut", `{"target":"a","limit":"` + strings.Repeat("x", 60) + `"}`, "input.type", "...", ""},
		{"not a choice", `{"target":"a","area":"left"}`, "input.value", `area cannot be "left"`, "top, bottom"},
		{"not a choice in a list", `{"target":"a","areas":["left"]}`, "input.value", "areas[0]", ""},
	}
	for _, test := range tests {
		_, f := run(t, test.raw)
		if f == nil {
			t.Errorf("%s: accepted", test.name)
			continue
		}
		if f.Kind != fault.Invalid || f.Code != test.code || !strings.Contains(f.Message, test.message) || !strings.Contains(f.Fix, test.fix) {
			t.Errorf("%s: got %s %q fix %q", test.name, f.Code, f.Message, f.Fix)
		}
	}
}

func TestRun_takesNoInputAsAnEmptyObjectAndPassesErrorsOn(t *testing.T) {
	broken := fault.New(fault.Conflict, "x.y", "no", "")
	o := operations.Define(operations.Operation{Name: "nothing"}, func(context.Context, struct{}) (int, error) { return 0, broken })
	for _, raw := range []string{"", "null", "{}"} {
		if _, err := o.Run(context.Background(), json.RawMessage(raw)); !errors.Is(err, broken) {
			t.Errorf("%q: %v", raw, err)
		}
	}
	_, err := o.Run(context.Background(), json.RawMessage(`{"a":1}`))
	var f *fault.Error
	if !errors.As(err, &f) || f.Fix != "Send no fields" {
		t.Errorf("got %v", err)
	}
}

func TestSchema_describesTheInput(t *testing.T) {
	data, err := json.Marshal(echo().Schema())
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		`"required":["target"]`, `"additionalProperties":false`, `"limit":{"description":"how many","type":"integer"}`,
		`"names":{"items":{"type":"string"},"type":"array"}`, `"extra":{}`, `"area":{"enum":["top","bottom"],"type":"string"}`,
		`"areas":{"items":{"enum":["top","bottom"],"type":"string"},"type":"array"}`,
		`"values":{"additionalProperties":{"type":"string"},"type":"object"}`, `"all":{"type":"boolean"}`,
		`"changes":{"items":{"additionalProperties":false,"properties":{"op":{"type":"string"},"size":{"type":"string"}},"required":["op"],"type":"object"},"type":"array"}`,
	} {
		if !strings.Contains(string(data), part) {
			t.Errorf("missing %s in %s", part, data)
		}
	}
}

type pictured struct{ Name string }

func (pictured) Text() string              { return "short" }
func (p *pictured) Pointer()               {}
func (pictured) Pictures() []ports.Picture { return []ports.Picture{{Name: "a"}} }

func TestResult_usesTheOutputsOwnTextAndPictures(t *testing.T) {
	o := operations.Define(operations.Operation{Name: "p"}, func(context.Context, struct{}) (pictured, error) { return pictured{}, nil })
	result, err := o.Run(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Text() != "short" || len(result.Pictures()) != 1 {
		t.Errorf("got %q %v", result.Text(), result.Pictures())
	}
	plain := operations.Result{Value: map[string]int{"a": 1}}
	if plain.Text() != "{\n  \"a\": 1\n}" || plain.Pictures() != nil {
		t.Errorf("got %q", plain.Text())
	}
	if text := (operations.Result{Value: make(chan int)}).Text(); !strings.Contains(text, "unreadable") {
		t.Errorf("got %q", text)
	}
}

func TestRegistry_keepsTheOrder(t *testing.T) {
	r := operations.NewRegistry(operations.Operation{Name: "b"}, operations.Operation{Name: "a"})
	if got := strings.Join(r.Names(), ","); got != "b,a" || len(r.All()) != 2 {
		t.Errorf("got %s", got)
	}
	if _, ok := r.Get("a"); !ok {
		t.Error("a is missing")
	}
	if _, ok := r.Get("c"); ok {
		t.Error("c is there")
	}
}

type viewers struct{ shown []string }

func (v *viewers) Show(frame string) int { v.shown = append(v.shown, frame); return len(v.shown) - 1 }

func TestShow_findsTheFrameOrTheSectionOfATarget(t *testing.T) {
	design, _, err := testdoubles.Open(map[string]string{
		"boards/cart.html": "<main></main>",
		"canvas.json":      `{"pages":[{"id":"main","sections":[{"id":"s","frames":[{"id":"cart-error","board":"cart","size":"phone"}]}]}]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	v := &viewers{}
	show := operations.Show(design, v)
	for _, target := range []string{"cart-error", "cart", "cart/pay", "s"} {
		if _, err := show.Run(context.Background(), json.RawMessage(`{"target":"`+target+`"}`)); err != nil {
			t.Fatalf("%s: %v", target, err)
		}
	}
	if strings.Join(v.shown, " ") != "cart-error cart-error cart-error s" {
		t.Errorf("shown %v", v.shown)
	}
	result, _ := operations.Show(design, &viewers{}).Run(context.Background(), json.RawMessage(`{"target":"cart"}`))
	if !strings.Contains(result.Text(), "Nobody is watching") {
		t.Errorf("got %q", result.Text())
	}
	result, _ = show.Run(context.Background(), json.RawMessage(`{"target":"cart"}`))
	if !strings.Contains(result.Text(), "4 viewer") {
		t.Errorf("got %q", result.Text())
	}
	_, err = show.Run(context.Background(), json.RawMessage(`{"target":"nope"}`))
	var f *fault.Error
	if !errors.As(err, &f) || f.Code != "board.missing" || !strings.Contains(f.Fix, "cart-error") {
		t.Errorf("got %v", err)
	}
}

func TestFeatures_listTheirOperationsWithoutServices(t *testing.T) {
	all := append(operations.Editing(nil), operations.Prototyping(nil)...)
	all = append(all, operations.Reading(nil)...)
	all = append(all, operations.Rendering(nil)...)
	all = append(all, operations.Adopting(nil)...)
	for _, o := range all {
		if o.Summary == "" || o.Example == "" || o.Schema()["type"] != "object" {
			t.Errorf("%s is not described", o.Name)
		}
		if !json.Valid([]byte(o.Example)) {
			t.Errorf("%s: example is not JSON", o.Name)
		}
	}
}

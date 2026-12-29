package jsonfile_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/jsonfile"
)

func TestDecode_keepsOrderAndReportsWhereItFails(t *testing.T) {
	v, err := jsonfile.Decode([]byte(`{"b":1.50,"a":[true,null,"<x>"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := string(jsonfile.Encode(v)); got != "{\n  \"b\": 1.50,\n  \"a\": [\n    true,\n    null,\n    \"<x>\"\n  ]\n}\n" {
		t.Errorf("got %s", got)
	}
	var syntax *jsonfile.SyntaxError
	if _, err := jsonfile.Decode([]byte("{\n  \"a\": }")); !errors.As(err, &syntax) || syntax.Line != 2 {
		t.Errorf("got %v", err)
	}
}

func TestStrict_locatesWrongShapes(t *testing.T) {
	type item struct {
		N  int  `json:"n"`
		On bool `json:"on"`
	}
	type document struct {
		Items []item         `json:"items"`
		Any   map[string]any `json:"any"`
	}
	cases := map[string]string{
		`{"items":[{"n":1},{"n":1.5}]}`: "items[1].n: expected a whole number",
		`{"items":[{"on":1}]}`:          "items[0].on: expected true or false",
		`{"items":[1]}`:                 "items[0]: expected an object",
		`{"any":[]}`:                    "any: expected an object",
		`{"Items":[]}`:                  `unknown field "Items", the fields here are items, any`,
	}
	for data, want := range cases {
		var d document
		if err := jsonfile.Strict([]byte(data), &d); err == nil || err.Error() != want {
			t.Errorf("%s: got %v", data, err)
		}
	}
}

func TestPlain_keepsOnlyHugeIntegersAsWritten(t *testing.T) {
	got := jsonfile.Plain([]any{json.Number("2"), json.Number("12345678901234567")})
	if want := []any{2.0, json.Number("12345678901234567")}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v", got)
	}
}

func TestStrict_readsAFileWithAByteOrderMark(t *testing.T) {
	var got struct {
		A int `json:"a"`
	}
	if err := jsonfile.Strict([]byte("\xef\xbb\xbf{\"a\":1}"), &got); err != nil || got.A != 1 {
		t.Error(got, err)
	}
}

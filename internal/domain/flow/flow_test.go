package flow_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/flow"
)

const sample = `{"title":"Buy","start":"cart","size":"phone","steps":[
 {"note":"Total."},{"tap":"pay","note":"Pay."},{"expect":"receipt"},{"type":"email","text":"a@b.c"},
 {"press":"Enter"},{"scroll":"summary"},{"wait":600},{"set":{"status":"error"}},
 {"expect":"alert","text":"declined"},{"go":"cart"}]}`

func TestParse_readsEveryStepAndRoundTrips(t *testing.T) {
	f, err := flow.Parse("flows/buy.json", []byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"", ""}, {"tap", "pay"}, {"expect", "receipt"}, {"type", "email"}, {"press", "Enter"},
		{"scroll", "summary"}, {"wait", "600"}, {"set", ""}, {"expect", "alert"}, {"go", "cart"}}
	for i, step := range f.Steps {
		if kind, target := step.Action(); kind != want[i][0] || target != want[i][1] {
			t.Errorf("step %d: %s %s", i, kind, target)
		}
	}
	again, err := flow.Parse("flows/buy.json", f.Encode())
	if err != nil || string(again.Encode()) != string(f.Encode()) {
		t.Errorf("got %s, %v", f.Encode(), err)
	}
}

func TestParse_refusesWrongFlows(t *testing.T) {
	steps := func(list string) string { return `{"start":"cart","steps":[{"note":"a"},{"note":"b"},` + list + `]}` }
	cases := []struct{ data, code, says string }{
		{``, "flow.syntax", "line 1"},
		{`{"start":"a","x":1}`, "flow.syntax", `"x"`},
		{`{"start":"a","size":"huge"}`, "flow.syntax", "size"},
		{`{"steps":[]}`, "flow.start", "start"},
		{steps(`{"click":"a"}`), "flow.step", `step 3: unknown field "click", the fields here are note, tap`},
		{steps(`{"tap":"a","go":"b"}`), "flow.step", "step 3: has more than one action"},
		{steps(`{}`), "flow.step", "step 3: has neither"},
		{steps(`null`), "flow.step", "step 3"},
		{steps(`{"tap":""}`), "flow.step", "tap is empty"},
		{steps(`{"wait":0}`), "flow.step", "wait is empty"},
		{steps(`{"wait":"1"}`), "flow.step", "step 3: wait: expected a whole number"},
		{steps(`{"set":{}}`), "flow.step", "set is empty"},
		{steps(`{"tap":"a","text":"b"}`), "flow.step", "text goes only"},
	}
	for _, c := range cases {
		_, err := flow.Parse("f.json", []byte(c.data))
		var f *fault.Error
		if !errors.As(err, &f) || f.Code != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: got %v", c.data, err)
		}
	}
}

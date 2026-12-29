// Package flow is a flow file: a scripted walkthrough that Play runs.
package flow

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
)

const (
	codeSyntax = "flow.syntax"
	codeStep   = "flow.step"
	codeStart  = "flow.start"
)

// Flow is a walkthrough from a frame or board.
type Flow struct {
	Title string         `json:"title,omitempty"`
	Start string         `json:"start"`
	Size  string         `json:"size,omitempty"`
	Theme string         `json:"theme,omitempty"`
	State map[string]any `json:"state,omitempty"`
	Steps []Step         `json:"steps"`
}

// Step has a note, at most one action, or both. Text goes with type and expect.
type Step struct {
	Note   string         `json:"note,omitempty"`
	Tap    string         `json:"tap,omitempty"`
	Type   string         `json:"type,omitempty"`
	Text   string         `json:"text,omitempty"`
	Press  string         `json:"press,omitempty"`
	Scroll string         `json:"scroll,omitempty"`
	Expect string         `json:"expect,omitempty"`
	Go     string         `json:"go,omitempty"`
	Wait   int            `json:"wait,omitempty"`
	Set    map[string]any `json:"set,omitempty"`
}

var actionKeys = []string{"tap", "type", "press", "scroll", "expect", "go", "wait", "set"}

// Action returns the kind of the step's action and what it acts on: empty kind for a note.
// The target of wait is its milliseconds; set has none.
func (s Step) Action() (kind, target string) {
	named := [][2]string{
		{"tap", s.Tap}, {"type", s.Type}, {"press", s.Press},
		{"scroll", s.Scroll}, {"expect", s.Expect}, {"go", s.Go},
	}
	for _, a := range named {
		if a[1] != "" {
			return a[0], a[1]
		}
	}
	switch {
	case s.Wait > 0:
		return "wait", strconv.Itoa(s.Wait)
	case len(s.Set) > 0:
		return "set", ""
	}
	return "", ""
}

// Parse reads and validates a flow file.
func Parse(path string, data []byte) (*Flow, error) {
	f := &Flow{}
	if err := jsonfile.Strict(data, f); err != nil {
		return nil, shapeFault(path, err)
	}
	if err := checkStart(path, f); err != nil {
		return nil, err
	}
	if err := checkSteps(path, data); err != nil {
		return nil, err
	}
	if f.Steps == nil {
		f.Steps = []Step{}
	}
	f.State, _ = plain(f.State)
	for i := range f.Steps {
		f.Steps[i].Set, _ = plain(f.Steps[i].Set)
	}
	return f, nil
}

func plain(values map[string]any) (map[string]any, bool) {
	if values == nil {
		return nil, false
	}
	m, ok := jsonfile.Plain(values).(map[string]any)
	return m, ok
}

// shapeFault names the step when the wrong part is inside one.
func shapeFault(path string, err error) error {
	var shape *jsonfile.ShapeError
	if errors.As(err, &shape) && len(shape.Path) > 1 && shape.Path[0] == "steps" {
		if i, ok := shape.Path[1].(int); ok {
			inside := &jsonfile.ShapeError{Path: shape.Path[2:], Reason: shape.Reason}
			return stepFault(path, i, inside.Error())
		}
	}
	return fault.New(fault.Invalid, codeSyntax, fmt.Sprintf("%s: %v", path, err), "")
}

func stepFault(path string, index int, reason string) error {
	message := fmt.Sprintf("%s: step %d: %s", path, index+1, reason)
	fix := "A step is a note, one of " + strings.Join(actionKeys, ", ") + ", or both"
	return fault.New(fault.Invalid, codeStep, message, fix)
}

func checkStart(path string, f *Flow) error {
	if !canvas.ValidName(f.Start) {
		message := fmt.Sprintf("%s: start %q is not a frame or board name", path, f.Start)
		return fault.New(fault.Invalid, codeStart, message, "Set start to the frame or board where the flow begins")
	}
	if f.Size == "" {
		return nil
	}
	if _, err := canvas.ParseSize(f.Size); err != nil {
		return fault.New(fault.Invalid, codeSyntax, fmt.Sprintf("%s: size: %v", path, err), "")
	}
	return nil
}

// checkSteps looks at the keys as written, since an empty value is not the same as none.
func checkSteps(path string, data []byte) error {
	tree, err := jsonfile.Decode(data)
	if err != nil {
		return shapeFault(path, err)
	}
	root, ok := tree.(*jsonfile.Object)
	if !ok {
		return nil
	}
	steps, _ := root.Get("steps")
	list, _ := steps.([]any)
	for i, item := range list {
		step, ok := item.(*jsonfile.Object)
		if !ok {
			return stepFault(path, i, "expected an object")
		}
		if reason := wrongStep(step); reason != "" {
			return stepFault(path, i, reason)
		}
	}
	return nil
}

// wrongStep says what is wrong with a step, empty when nothing is.
func wrongStep(step *jsonfile.Object) string {
	var actions []string
	for _, key := range step.Keys() {
		v, _ := step.Get(key)
		if !slices.Contains(actionKeys, key) {
			continue
		}
		if vacant(v) {
			return key + " is empty"
		}
		actions = append(actions, key)
	}
	note, _ := step.Get("note")
	_, hasText := step.Get("text")
	switch {
	case len(actions) > 1:
		return "has more than one action: " + strings.Join(actions, ", ")
	case hasText && !slices.Contains(actions, "type") && !slices.Contains(actions, "expect"):
		return "text goes only with type or expect"
	case len(actions) == 0 && vacant(note):
		return "has neither a note nor an action"
	}
	return ""
}

// vacant says whether a value does nothing: absent, "", a wait of zero or less, or an empty set.
func vacant(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return v == ""
	case *jsonfile.Object:
		return len(v.Keys()) == 0
	}
	n, ok := jsonfile.Plain(v).(float64)
	return ok && n <= 0
}

// Encode writes the flow file.
func (f *Flow) Encode() []byte { return jsonfile.Encode(f) }

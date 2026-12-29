package guide_test

import (
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/flow"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
	"github.com/nemetoncollective/open-agentic-canvas/internal/infrastructure/guide"
)

func read(t *testing.T, topic string) string {
	t.Helper()
	out, err := guide.Read(t.Context(), guide.Input{Topic: topic})
	if err != nil {
		t.Fatal(err)
	}
	return out.Text()
}

func TestRead(t *testing.T) {
	if read(t, "") != read(t, "start") {
		t.Error("start is not the default")
	}
	_, err := guide.Read(t.Context(), guide.Input{Topic: "nope"})
	var f *fault.Error
	if !errors.As(err, &f) || !strings.Contains(f.Fix, "format") {
		t.Errorf("err = %v", err)
	}
}

func TestInput_offersEveryTopic(t *testing.T) {
	schema := guide.Operation().Schema()
	topic := schema["properties"].(map[string]any)["topic"].(map[string]any)
	for _, name := range guide.Topics() {
		if !slices.Contains(topic["enum"].([]string), name) {
			t.Errorf("the schema does not offer %s", name)
		}
	}
}

var fence = regexp.MustCompile("(?s)```(\\w+)\n(.*?)```")

// A matrix with states in the wrong shape is refused, and agents copy the one they read.
func TestGuides_theirChangesOfTheCanvasAreValid(t *testing.T) {
	found := 0
	for _, topic := range guide.Topics() {
		for _, example := range fence.FindAllStringSubmatch(read(t, topic), -1) {
			var in struct{ Changes []canvas.Change }
			if !strings.Contains(example[2], `"op"`) {
				continue
			}
			decoder := json.NewDecoder(strings.NewReader(example[2]))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&in); err != nil {
				t.Errorf("%s: %v in\n%s", topic, err, example[2])
			}
			found += len(in.Changes)
		}
	}
	if found == 0 {
		t.Error("no example has changes")
	}
}

// The examples of the format must work: agents copy them.
func TestFormat_examplesAreValid(t *testing.T) {
	examples := fence.FindAllStringSubmatch(read(t, "format"), -1)
	if len(examples) < 5 {
		t.Fatalf("found %d examples", len(examples))
	}
	for _, example := range examples {
		kind, text := example[1], example[2]
		var err error
		switch {
		case strings.Contains(text, "data-props"):
			_, err = board.ParseComponent("button", "example", text)
		case kind == "html":
			_, err = board.Parse("cart", "example", text)
		case strings.Contains(text, `"steps"`):
			_, err = flow.Parse("example", []byte(text))
		case strings.Contains(text, `"pages"`):
			_, err = canvas.Parse("example", []byte(text))
		case strings.Contains(text, `"color"`):
			_, err = tokens.Parse("example", []byte(text))
		}
		if err != nil {
			t.Errorf("%v in\n%s", err, text)
		}
	}
}

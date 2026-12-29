package canvas_test

import (
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

func TestCanvas_findsSectionsByIDAndByFrame(t *testing.T) {
	c, err := canvas.Parse("canvas.json", []byte(`{"pages":[
		{"id":"one","sections":[{"id":"a","frames":[{"id":"x","board":"x","size":"phone"}]}]},
		{"id":"two","sections":[{"id":"b","choose":true,"frames":[{"id":"y","board":"y","size":"phone"}]}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s, ok := c.Section("b"); !ok || !s.Choose {
		t.Errorf("section b = %+v, %v", s, ok)
	}
	if s, ok := c.SectionOf("y"); !ok || s.ID != "b" {
		t.Errorf("section of y = %+v, %v", s, ok)
	}
	if s, ok := c.Section("x"); ok {
		t.Errorf("a frame id found the section %+v", s)
	}
	if s, ok := c.SectionOf("a"); ok {
		t.Errorf("a section id found the section %+v", s)
	}
}

package markup_test

import (
	"errors"
	"testing"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
)

func TestAttrEdit_touchesOnlyTheAttribute(t *testing.T) {
	tests := []struct{ name, source, attr, value, want string }{
		{"replace in place", `<p  id='a' class="b">x</p>`, "id", `"c"`, `<p  id="&quot;c&quot;" class="b">x</p>`},
		{"replace bare", `<input disabled>`, "disabled", "no", `<input disabled="no">`},
		{"add", `<p class="b">x</p>`, "id", "a", `<p class="b" id="a">x</p>`},
		{"add to empty", `<p>x</p>`, "id", "a", `<p id="a">x</p>`},
		{"add to self closed", `<br />`, "id", "a", `<br id="a" />`},
		{"add to tight self closed", `<br/>`, "id", "a", `<br id="a"/>`},
		{"add after lines", "<p a=\"/\"\n>x</p>", "id", "a", "<p a=\"/\" id=\"a\"\n>x</p>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := parse(t, tt.source)
			got, err := markup.Apply(tt.source, []markup.Edit{markup.AttrEdit(d, d.Children[0], tt.attr, tt.value)})
			if err != nil || got != tt.want {
				t.Errorf("got %q, %v; want %q", got, err, tt.want)
			}
		})
	}
}

func TestRemoveAttrEdit_takesTheSpaceBefore(t *testing.T) {
	d := parse(t, "<p\n  id=\"a\"  hidden>x</p>")
	p := d.Children[0]
	edit, ok := markup.RemoveAttrEdit(d, p, "id")
	got, err := markup.Apply(d.Source, []markup.Edit{edit})
	if !ok || err != nil || got != "<p  hidden>x</p>" {
		t.Errorf("got %q, %v, %v", got, ok, err)
	}
	p.SetAttr("added", "1")
	for _, name := range []string{"missing", "added"} {
		if _, ok := markup.RemoveAttrEdit(d, p, name); ok {
			t.Errorf("%s is not in the source", name)
		}
	}
}

func TestApply(t *testing.T) {
	tests := []struct {
		name  string
		edits []markup.Edit
		want  string
		code  string
	}{
		{"any order", []markup.Edit{{Start: 4, End: 5, Text: "E"}, {Start: 0, End: 1, Text: "A"}}, "AbcdE", ""},
		{"inserts keep order", []markup.Edit{{Start: 1, End: 1, Text: "1"}, {Start: 1, End: 1, Text: "2"}}, "a12bcde", ""},
		{"insert before replacement", []markup.Edit{{Start: 1, End: 2, Text: "B"}, {Start: 1, End: 1, Text: "1"}}, "a1Bcde", ""},
		{"insert after replacement", []markup.Edit{{Start: 2, End: 2, Text: "1"}, {Start: 0, End: 2}}, "1cde", ""},
		{"overlap", []markup.Edit{{Start: 0, End: 3}, {Start: 2, End: 4}}, "", "markup.overlapping_edits"},
		{"insert inside", []markup.Edit{{Start: 0, End: 3}, {Start: 2, End: 2}}, "", "markup.overlapping_edits"},
		{"out of range", []markup.Edit{{Start: 0, End: 9}}, "", "markup.edit_out_of_range"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := markup.Apply("abcde", tt.edits)
			var f *fault.Error
			if errors.As(err, &f) {
				if f.Code != tt.code {
					t.Errorf("code %s", f.Code)
				}
				return
			}
			if tt.code != "" || got != tt.want {
				t.Errorf("got %q, want %q %s", got, tt.want, tt.code)
			}
		})
	}
}

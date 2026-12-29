package editing

import (
	"regexp"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

// A quote as it can be written inside an attribute or a script.
const quote = `(?:'|"|&quot;|&apos;|&#39;)`

// call matches the name that is the first argument of one of the actions.
func call(actions, name string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^\w$])(?:` + actions + `)\(\s*` + quote + `(` + regexp.QuoteMeta(name) + `)` + quote)
}

// linkPatterns match the places where a file navigates to a board.
func linkPatterns(name string) []*regexp.Regexp {
	return []*regexp.Regexp{
		call("go", name),
		regexp.MustCompile(`href\s*=\s*["']board:(` + regexp.QuoteMeta(name) + `)["']`),
	}
}

// renamed lists the edits that write to over the first group of every match.
func renamed(text, to string, patterns ...*regexp.Regexp) []markup.Edit {
	var edits []markup.Edit
	for _, pattern := range patterns {
		for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
			edits = append(edits, markup.Edit{Start: m[2], End: m[3], Text: to})
		}
	}
	return edits
}

// eachFlow saves the flows that rewrite says it changed. Files that are not JSON are left alone.
func (b *batch) eachFlow(rewrite func(flow *jsonfile.Object) bool) {
	for _, path := range b.snapshot.Paths(flowsDir) {
		if !b.has(path) {
			continue
		}
		decoded, err := jsonfile.Decode([]byte(b.text(path)))
		flow, ok := decoded.(*jsonfile.Object)
		if err == nil && ok && rewrite(flow) {
			b.put(path, string(jsonfile.Encode(flow)))
		}
	}
}

func steps(flow *jsonfile.Object) []*jsonfile.Object {
	value, _ := flow.Get("steps")
	list, _ := value.([]any)
	var found []*jsonfile.Object
	for _, item := range list {
		if step, ok := item.(*jsonfile.Object); ok {
			found = append(found, step)
		}
	}
	return found
}

func field(o *jsonfile.Object, key string) string {
	value, _ := o.Get(key)
	text, _ := value.(string)
	return text
}

// replaceFields sets the keys whose value the names translate.
func replaceFields(o *jsonfile.Object, names map[string]string, keys ...string) bool {
	changed := false
	for _, key := range keys {
		if to, ok := names[field(o, key)]; ok {
			o.Set(key, to)
			changed = true
		}
	}
	return changed
}

// boardWalk follows which board a flow is on, step by step.
type boardWalk struct {
	snapshot *workspace.Snapshot
	frames   map[string]string
	board    string
}

// enter moves to a board when the name is one of a board or of a frame.
func (w *boardWalk) enter(name string) {
	if board, ok := w.frames[name]; ok {
		w.board = board
	} else if _, ok := w.snapshot.File(workspace.Boards.Path(name)); ok {
		w.board = name
	}
}

// pass moves where the step leads: by name, or by tapping a link.
func (w *boardWalk) pass(step *jsonfile.Object) {
	if tapped := field(step, "tap"); tapped != "" {
		current, err := w.snapshot.Board(w.board)
		if err != nil {
			return
		}
		for _, link := range current.Links {
			if link.Element == tapped {
				w.board = link.Board
				return
			}
		}
	}
	w.enter(field(step, "go"))
	w.enter(field(step, "expect"))
}

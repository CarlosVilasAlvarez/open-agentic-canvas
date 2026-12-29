package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/editing"

// Editing are the operations that change the design.
func Editing(s *editing.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name: "write", Summary: "Creates or replaces a file; a new board also gets a frame", Writes: true, Edits: true,
			Positional: []string{"target", "content"},
			Details:    "Send target and content, or files for several in one revision. Read guide topic format first. Prefer edit for changes to what exists.",
			Example:    `{"target":"cart","content":"<main data-id=\"page\"><h1>Cart</h1></main>","size":"phone"}`,
		}, s.Write),
		Define(Operation{
			Name: "edit", Summary: "Changes elements or text of one file, all or nothing", Writes: true, Edits: true,
			Positional: []string{"target"},
			Details:    "Each change names an element with at, or uses find and replace on the source. Use outline to learn the names.",
			Example:    `{"target":"cart","changes":[{"at":"pay","text":"Pay now"}]}`,
		}, s.Edit),
		Define(Operation{
			Name: "canvas", Summary: "Adds, arranges and removes frames, sections and pages", Writes: true, Edits: true,
			Details: "matrix shows a board in many states and sizes at once; a state is {name, state}, and {} is the board as it starts.",
			Example: `{"changes":[{"op":"matrix","board":"cart","sizes":["phone","desktop"],"states":[{},{"name":"error","state":{"status":"error"}}]}]}`,
		}, s.Canvas),
		Define(Operation{
			Name: "tokens", Summary: "Reads or changes design tokens", Writes: true, Edits: true,
			Details: "Without fields it lists them. A rename updates every use.",
			Example: `{"set":{"color.accent":"#2456e6"}}`,
		}, s.Tokens),
		Define(Operation{
			Name: "rename", Summary: "Renames a board, component, flow or element and what refers to it", Writes: true, Edits: true,
			Positional: []string{"target", "to"}, Example: `{"target":"cart","to":"basket"}`,
		}, s.Rename),
		Define(Operation{
			Name: "copy", Summary: "Copies a board, component or flow to try a variant", Writes: true, Edits: true,
			Positional: []string{"target", "to"}, Example: `{"target":"cart","to":"cart-b"}`,
		}, s.Copy),
		Define(Operation{
			Name: "variants", Summary: "Copies of a board side by side for the person to choose, and keeping the one that wins", Writes: true, Edits: true,
			Positional: []string{"target", "labels"},
			Details:    "Edit each copy after making them. The choice arrives in notes; then send keep.",
			Example:    `{"target":"cart","labels":["Calm","Bold"]}`,
		}, s.Variants),
		Define(Operation{
			Name: "delete", Summary: "Deletes files, and the frames of a board", Writes: true, Edits: true,
			Positional: []string{"targets"}, Details: "undo brings them back.",
			Example: `{"targets":["cart-b"]}`,
		}, s.Delete),
		Define(Operation{
			Name: "undo", Summary: "Undoes the last change", Writes: true, Edits: true,
			Example: `{}`,
		}, s.Undo),
		Define(Operation{
			Name: "restore", Summary: "Brings the design, or some files, back to a revision", Writes: true, Edits: true,
			Positional: []string{"rev"}, Example: `{"rev":3,"targets":["cart"]}`,
		}, s.Restore),
	}
}

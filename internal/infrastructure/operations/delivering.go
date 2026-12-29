package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/delivering"

// Delivering are the operations that take the design out of the tool and bring others in.
func Delivering(s *delivering.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name: "export", Summary: "HTML that works offline, a prototype in one file that plays, PDF, PNG, WebP, JPEG or ZIP",
			Writes: true, Positional: []string{"format", "targets"},
			Details: "format prototype writes one HTML file for each flow, frame or board named: it opens with a " +
				"double click, offline, with the player. Send it to anyone.",
			Example: `{"format":"png","targets":["cart"],"scale":2}`,
		}, s.Export),
		Define(Operation{
			Name: "handoff", Summary: "What a developer needs to build it: layout, tokens, states, flows, pictures",
			// With out it writes a folder.
			Writes: true, Positional: []string{"targets"},
			Example: `{"targets":["cart"]}`,
		}, s.Handoff),
		Define(Operation{
			Name: "import", Summary: "Turns a web page or an HTML file into a board",
			Writes: true, Edits: true, Positional: []string{"from"},
			Details: "Files are read inside the project folder.",
			Example: `{"from":"http://localhost:3000/cart","as":"cart","width":390}`,
		}, s.Import),
		Define(Operation{
			Name: "compare", Summary: "Where a built page or picture differs from a frame",
			Writes: true, Positional: []string{"target", "with"},
			Example: `{"target":"cart","with":"http://localhost:3000/cart"}`,
		}, s.Compare),
	}
}

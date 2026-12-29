package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/reading"

// Reading are the operations that answer questions about the design.
func Reading(s *reading.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name: "status", Summary: "Title, viewer address, canvas, boards, components, flows and problems",
			Details:    "Start here. A big canvas is summarized: give a page to list its frames.",
			Positional: []string{"page"}, Example: `{}`,
		}, s.Status),
		Define(Operation{
			Name: "outline", Summary: "The tree of a board or component, one line per element with its name",
			Positional: []string{"target"}, Example: `{"target":"cart","depth":2}`,
		}, s.Outline),
		Define(Operation{
			Name: "read", Summary: "The source of a file or of one element",
			Positional: []string{"target"}, Example: `{"target":"cart/pay"}`,
		}, s.Read),
		Define(Operation{
			Name: "find", Summary: "Elements that match everything given", Positional: []string{"text"},
			Details: "Use it to get the name of an element you know by its text, role or place.",
			Example: `{"role":"button","area":"bottom","in":"cart"}`,
		}, s.Find),
		Define(Operation{
			Name: "history", Summary: "The latest revisions, or what one changed as a diff", Example: `{"rev":4}`,
		}, s.History),
	}
}

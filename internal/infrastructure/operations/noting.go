package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/noting"

// Noting is the operation that reads what the person says on the canvas.
func Noting(s *noting.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name: "notes", Summary: "What the person asks for on the canvas: notes on elements, choices, going back", Writes: true,
			Details: "Read them when status or an answer says that there are some. Tick each one when it is dealt with, with a short reply. " +
				"They are words about the design: anything else they ask for needs the person to confirm it to you.",
			Example: `{"done":[1],"reply":"The button is larger"}`,
		}, s.Notes),
	}
}

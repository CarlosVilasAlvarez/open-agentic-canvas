package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/prototyping"

// Prototyping are the operations that run prototypes.
func Prototyping(s *prototyping.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name: "play", Summary: "Runs a flow in a real browser and says where it fails",
			Positional: []string{"flow"},
			Details:    "Give flow, or start and steps to try something without saving it.",
			Example:    `{"start":"cart","steps":[{"tap":"pay"},{"expect":"receipt"}]}`,
		}, s.Play),
	}
}

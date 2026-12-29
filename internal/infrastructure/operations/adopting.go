package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/adopting"

// Adopting is the operation that starts from the look of the project.
func Adopting(s *adopting.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name:    "adopt",
			Summary: "Starts from the look of the project: brings its colors, fonts and sizes as tokens, and lists its components",
			Writes:  true, Edits: true, Positional: []string{"from"},
			Details: "Do it first in a project that already has a look. It finds the theme in CSS, tailwind.config and design tokens without running them.",
			Example: `{"from":["src/app/globals.css"],"replace":true}`,
		}, s.Adopt),
	}
}

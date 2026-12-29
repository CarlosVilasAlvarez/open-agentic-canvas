package operations

import "github.com/nemetoncollective/open-agentic-canvas/internal/application/rendering"

// Rendering are the operations that look at the design in a real browser.
func Rendering(s *rendering.Service) []Operation {
	return []Operation{
		Define(Operation{
			Name: "screenshot", Summary: "A picture of a frame or element, also at moments of its animations",
			// It can write a file in the project, so it is not one to reach with a link.
			Writes: true, Positional: []string{"target"},
			Example: `{"target":"cart","size":"phone"}`,
		}, s.Screenshot),
		Define(Operation{
			Name: "inspect", Summary: "Measured layout and styles, with the tokens they come from",
			Positional: []string{"target"}, Example: `{"target":"cart/pay"}`,
		}, s.Inspect),
		Define(Operation{
			Name: "check", Summary: "Problems a person would notice: overflow, overlap, contrast, touch targets, links",
			Positional: []string{"target"}, Details: "It also tries the widths and states that no frame shows. Run it after designing and fix what it says.", Example: `{}`,
		}, s.Check),
	}
}

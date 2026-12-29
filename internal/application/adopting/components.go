package adopting

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/uikit"
)

// shownComponents keeps the listing short enough to read.
const shownComponents = 40

// listComponents reads the components that fit in the listing, base pieces first, and counts
// the rest.
func (s *Service) listComponents(ctx context.Context, files []string) ([]uikit.Component, int) {
	var paths []string
	for _, name := range files {
		if uikit.IsFile(name) {
			paths = append(paths, name)
		}
	}
	slices.SortFunc(paths, func(a, b string) int {
		return cmp.Or(compare(uikit.Primitive(b), uikit.Primitive(a)), strings.Compare(a, b))
	})
	var components []uikit.Component
	for _, name := range paths[:min(len(paths), shownComponents)] {
		// One that cannot be read is still there to be drawn.
		data, err := s.project.ReadProject(ctx, name)
		if err != nil || len(data) > maxSheetSize {
			data = nil
		}
		components = append(components, uikit.Parse(name, string(data)))
	}
	return components, len(paths) - len(components)
}

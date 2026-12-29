package target

import (
	"cmp"
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/words"
)

func Closest(want string, names []string, count int) []string {
	sorted := slices.Clone(names)
	slices.SortStableFunc(sorted, func(a, b string) int {
		return cmp.Or(cmp.Compare(distance(want, a), distance(want, b)), strings.Compare(a, b))
	})
	return sorted[:min(count, len(sorted))]
}

func distance(want, name string) int {
	if want != "" && (strings.Contains(name, want) || strings.Contains(want, name)) {
		return 1
	}
	return words.Distance(want, name)
}

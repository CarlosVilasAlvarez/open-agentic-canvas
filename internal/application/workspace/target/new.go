package target

import (
	"path"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const nameFix = "Use lowercase letters, digits and -, such as cart or c-button, or a path such as flows/buy.json"

// assetTexts are the assets an agent can write as text.
var assetTexts = []string{".svg", ".css", ".json"}

// ResolveNew reads the target of a file that may not exist yet: "cart" is a board, "c-button" a
// component, and anything else a path.
func ResolveNew(target string) (Target, error) {
	if fixed(target) {
		return Target{Path: target}, nil
	}
	if kind, name, ok := familyOf(target); ok {
		return named(kind, name, ""), nil
	}
	if strings.HasPrefix(target, workspace.AssetsDir) {
		return newAsset(target)
	}
	if name, ok := strings.CutPrefix(target, componentPrefix); ok && canvas.ValidName(name) {
		return named(workspace.Components, name, ""), nil
	}
	if canvas.ValidName(target) && !strings.HasPrefix(target, componentPrefix) {
		return named(workspace.Boards, target, ""), nil
	}
	return Target{}, fault.Newf(fault.Invalid, codeName, "%q cannot name a file of the design", target).
		WithFix(nameFix)
}

func newAsset(target string) (Target, error) {
	hidden := slices.ContainsFunc(strings.Split(target, "/"), func(part string) bool {
		return part == "" || strings.HasPrefix(part, ".")
	})
	if hidden || strings.Contains(target, `\`) || !slices.Contains(assetTexts, path.Ext(target)) {
		return Target{}, fault.Newf(fault.Invalid, codeName, "%q is not a text asset that can be written", target).
			WithFix("Use assets/<name> ending in %s, without . or .. parts", strings.Join(assetTexts, ", "))
	}
	return Target{Path: target}, nil
}

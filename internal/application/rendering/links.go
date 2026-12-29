package rendering

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
)

// assetAttributes are the attributes of each element that load a file.
var assetAttributes = map[string][]string{
	"img": {"src"}, "source": {"src"}, "video": {"src", "poster"}, "audio": {"src"}, "use": {"href"}, "image": {"href"},
}

var scheme = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*:|^//|^#`)

// missingAsset says whether an address a design loads points at no file of the design.
func missingAsset(now *workspace.Snapshot, address string) bool {
	if address == "" || strings.Contains(address, "{{") || scheme.MatchString(address) {
		return false
	}
	path, _, _ := strings.Cut(address, "?")
	path, _, _ = strings.Cut(path, "#")
	for trimmed := ""; trimmed != path; {
		trimmed = path
		path = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(path, "/"), "./"), "../")
	}
	_, ok := now.File(path)
	return !ok || !strings.HasPrefix(path, workspace.AssetsDir)
}

func loaded(s sheet) []string {
	var addresses []string
	for _, node := range s.elements {
		for _, name := range assetAttributes[node.Tag] {
			if value, ok := node.Attr(name); ok {
				addresses = append(addresses, value)
			}
		}
	}
	for _, d := range s.css {
		addresses = append(addresses, stylesheet.URLs(d.Value)...)
	}
	return addresses
}

func brokenAssets(now *workspace.Snapshot, sheets []sheet) []Finding {
	var found []Finding
	for _, s := range sheets {
		for _, address := range loaded(s) {
			if missingAsset(now, address) {
				found = append(found, Finding{
					Rule: "broken-asset", Severity: SeverityError, File: s.path,
					Message: fmt.Sprintf("%s is not a file of the design", address),
					Fix:     "Point at a file under design/assets, such as assets/logo.svg",
				})
			}
		}
	}
	return found
}

var sizing = []string{"width", "height", "aspect-ratio", "inline-size", "block-size", "flex", "flex-basis", "max-width", "max-height"}

// sizedInCSS says whether some rule that may reach the image gives it a size.
func sizedInCSS(node *markup.Node, sheets []sheet) bool {
	classes, _ := node.Attr("class")
	names := []string{"img"}
	for _, class := range strings.Fields(classes) {
		names = append(names, "."+class)
	}
	for _, s := range sheets {
		for _, d := range s.css {
			reaches := slices.ContainsFunc(names, func(name string) bool { return strings.Contains(d.Selector, name) })
			if reaches && slices.Contains(sizing, d.Property) {
				return true
			}
		}
	}
	return false
}

func hasSize(node *markup.Node) bool {
	_, width := node.Attr("width")
	_, height := node.Attr("height")
	declared := slices.ContainsFunc(inline(node), func(d stylesheet.Declaration) bool {
		return slices.Contains(sizing, d.Property)
	})
	return width || height || declared
}

func unsizedImages(sheets []sheet) []Finding {
	var found []Finding
	for _, s := range sheets {
		for _, node := range s.elements {
			if node.Tag != "img" || hasSize(node) || sizedInCSS(node, sheets) {
				continue
			}
			src, _ := node.Attr("src")
			found = append(found, Finding{
				Rule: "image-size", Severity: SeverityWarning, File: s.path,
				Message: fmt.Sprintf("image %s has no size: the layout jumps when it loads", src),
				Fix:     "Add width and height attributes",
			})
		}
	}
	return found
}

// brokenLinks looks at the built tree, so that links passed to components count too.
func brokenLinks(now *workspace.Snapshot, sheets []sheet) ([]Finding, error) {
	kit, err := now.Kit()
	if err != nil {
		return nil, err
	}
	boards := now.Names(workspace.Boards)
	var found []Finding
	for _, s := range sheets {
		if s.board == nil {
			continue
		}
		built, err := s.board.Expand(kit)
		if err != nil {
			continue // The frame reports it.
		}
		for _, root := range built.Content {
			for _, f := range deadEnds(boards, root) {
				f.File = s.path
				found = append(found, f)
			}
		}
	}
	return found, nil
}

// deadEnds lists the places under a root that go to a board that does not exist.
func deadEnds(boards []string, root *markup.Node) []Finding {
	var found []Finding
	for node := range root.Elements() {
		names, _ := board.Destinations(node)
		for _, name := range names {
			if strings.Contains(name, "{{") || slices.Contains(boards, name) {
				continue
			}
			found = append(found, Finding{
				Rule: "broken-link", Severity: SeverityError, ID: addressOf(node),
				Message: fmt.Sprintf("goes to %q, which is not a board", name),
				Fix:     fmt.Sprintf("Write boards/%s.html, or go to one of: %s", name, strings.Join(boards, ", ")),
			})
		}
	}
	return found
}

var hole = regexp.MustCompile(`\{\{.*?\}\}`)

// code is every part of the sheets that can read state.
func code(sheets []sheet) string {
	var b strings.Builder
	for _, s := range sheets {
		b.WriteString(s.scripts)
		for _, node := range s.elements {
			b.WriteString(expressions(node))
		}
	}
	return b.String()
}

// computed joins the expressions of the computed values of a state declaration.
func computed(state map[string]any) string {
	var b strings.Builder
	for _, declared := range state {
		if value, ok := declared.(map[string]any); ok {
			source, _ := value["is"].(string)
			b.WriteString(source + "\n")
		}
	}
	return b.String()
}

func expressions(node *markup.Node) string {
	var b strings.Builder
	for _, attr := range node.Attrs {
		switch {
		case attr.Name == "data-if", attr.Name == "data-each", attr.Name == "data-model", strings.HasPrefix(attr.Name, "data-on-"):
			b.WriteString(attr.Value + "\n")
		default:
			b.WriteString(strings.Join(hole.FindAllString(attr.Value, -1), "\n"))
		}
	}
	for _, child := range node.Children {
		if child.Kind == markup.Text {
			b.WriteString(strings.Join(hole.FindAllString(child.Text, -1), "\n"))
		}
	}
	return b.String()
}

func unusedState(sheets []sheet) []Finding {
	components := slices.DeleteFunc(slices.Clone(sheets), func(s sheet) bool { return s.component == nil })
	var found []Finding
	for _, s := range sheets {
		if s.board == nil {
			continue
		}
		read := code(append([]sheet{s}, components...)) + computed(s.board.State)
		for _, name := range slices.Sorted(maps.Keys(s.board.State)) {
			if regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(read) {
				continue
			}
			found = append(found, Finding{
				Rule: "unused-state", Severity: SeverityWarning, File: s.path,
				Message: fmt.Sprintf("state %q is declared and never used", name),
				Fix:     "Use it or remove it from <script data-state>",
			})
		}
	}
	return found
}

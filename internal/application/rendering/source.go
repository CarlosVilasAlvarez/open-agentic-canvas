package rendering

import (
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/markup"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/stylesheet"
)

type sheet struct {
	path     string
	css      []stylesheet.Declaration
	elements []*markup.Node
	scripts  string
	// board and component are both nil for the style sheet.
	board     *board.Board
	component *board.Component
}

// nil for a file that cannot be read, which is reported as a file problem.
func readSheet(now *workspace.Snapshot, path string) *sheet {
	name := strings.TrimSuffix(path[strings.Index(path, "/")+1:], ".html")
	switch path {
	case workspace.StylesFile:
		if file, ok := now.File(path); ok {
			return &sheet{path: path, css: stylesheet.Scan(string(file.Data))}
		}
	case workspace.Boards.Path(name):
		if b, err := now.Board(name); err == nil {
			return (&sheet{path: path, board: b}).with(b.Doc)
		}
	default:
		if c, err := now.Component(name); err == nil {
			return (&sheet{path: path, component: c}).with(c.Doc)
		}
	}
	return nil
}

func (s *sheet) with(doc *markup.Document) *sheet {
	for node := range doc.Elements() {
		s.add(node)
	}
	return s
}

func content(node *markup.Node) string {
	var b strings.Builder
	for _, child := range node.Children {
		b.WriteString(child.Text)
	}
	return b.String()
}

// The {{ }} holes of a style attribute would be read as the braces of a rule.
func inline(node *markup.Node) []stylesheet.Declaration {
	style, _ := node.Attr("style")
	return stylesheet.ScanInline(hole.ReplaceAllString(style, "0"))
}

func (s *sheet) add(node *markup.Node) {
	switch node.Tag {
	case "style":
		s.css = append(s.css, stylesheet.Scan(content(node))...)
	case "script":
		if _, data := node.Attr("data-state"); data {
			return
		}
		if _, data := node.Attr("data-props"); data {
			return
		}
		s.scripts += content(node) + "\n"
	default:
		s.elements = append(s.elements, node)
		s.css = append(s.css, inline(node)...)
	}
}

func sheetsFor(now *workspace.Snapshot, files []string) []sheet {
	var sheets []sheet
	queue := slices.Clone(files)
	for i := 0; i < len(queue); i++ {
		read := readSheet(now, queue[i])
		if read == nil {
			continue
		}
		sheets = append(sheets, *read)
		for _, used := range componentsOf(now, read.board) {
			if path := workspace.Components.Path(used); !slices.Contains(queue, path) {
				queue = append(queue, path)
			}
		}
	}
	return sheets
}

func componentsOf(now *workspace.Snapshot, b *board.Board) []string {
	if b == nil {
		return nil
	}
	kit, err := now.Kit()
	if err != nil {
		return nil
	}
	built, err := b.Expand(kit)
	if err != nil {
		return nil
	}
	return built.Components
}

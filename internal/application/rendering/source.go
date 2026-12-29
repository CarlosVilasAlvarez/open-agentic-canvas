package rendering

import (
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
)

type sheet struct {
	path     string
	css      []stylesheet.Declaration
	elements []*markup.Node
	scripts  string
	// board and component are both nil for the style sheet.
	name      string
	board     *board.Board
	component *board.Component
}

type parsedSheet struct {
	sheet sheet
	doc   *markup.Document
}

// nil for a file that cannot be read, which is reported as a file problem.
func parse(now *workspace.Snapshot, path string) *parsedSheet {
	name := strings.TrimSuffix(path[strings.Index(path, "/")+1:], ".html")
	read := sheet{path: path, name: name}
	if path == workspace.Boards.Path(name) {
		b, err := now.Board(name)
		if err != nil {
			return nil
		}
		read.board = b
		return &parsedSheet{read, b.Doc}
	}
	c, err := now.Component(name)
	if err != nil {
		return nil
	}
	read.component = c
	return &parsedSheet{read, c.Doc}
}

func readSheet(now *workspace.Snapshot, path string) *sheet {
	if path == workspace.StylesFile {
		file, ok := now.File(path)
		if !ok {
			return nil
		}
		return &sheet{path: path, css: stylesheet.Scan(string(file.Data))}
	}
	parsed := parse(now, path)
	if parsed == nil {
		return nil
	}
	read := parsed.sheet
	for node := range parsed.doc.Elements() {
		read.add(node)
	}
	return &read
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

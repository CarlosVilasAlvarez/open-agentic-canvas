package rendering

import (
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
)

// sheet is one source file as the static checks read it.
type sheet struct {
	path string
	// css are the declarations of its style elements and attributes.
	css      []stylesheet.Declaration
	elements []*markup.Node
	// scripts is the text of its scripts, the state declaration left out.
	scripts string
	// name and board or component are set for those that could be parsed.
	name      string
	board     *board.Board
	component *board.Component
}

// parsedSheet is a sheet and the document it is read from.
type parsedSheet struct {
	sheet sheet
	doc   *markup.Document
}

// parse reads a board or component, nil for what cannot be read: told as a file problem.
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

// readSheet returns nil for a file that is not there or cannot be read.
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

// inline reads a style attribute. Its holes would pass for the braces of a rule.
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

// sheetsFor reads the files of a scope, and the components that its boards use.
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

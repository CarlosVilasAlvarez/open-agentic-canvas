package board

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
)

// Kit is what every board of a project shares.
type Kit struct {
	// TokensCSS and Styles are tokens.json as CSS and styles.css.
	TokensCSS, Styles string
	Components        map[string]*Component
	// App is the declaration of the state that boards share.
	App map[string]any
}

// View is how a frame shows a board.
type View struct {
	// Frame is the frame's id, or the board's name when it is shown without one.
	Frame string
	Theme string
	State map[string]any
	Size  canvas.Size
}

// Built is a board ready to show.
type Built struct {
	HTML string
	// Content is the expanded tree, where every element carries its address.
	Content []*markup.Node
	// Components are the components it uses, in order.
	Components []string
}

// RuntimePath is where the document loads the board runtime from.
const RuntimePath = "/_oac/board.js"

// Browsers end a style element at this tag in any case.
var endOfStyle = regexp.MustCompile(`(?i)<(/style)`)

// The defaults are in a layer of their own, the first one, so that any style of a design wins,
// layered or not.
const baseCSS = `@layer oac{*,*::before,*::after{box-sizing:border-box}body{margin:0}}html[data-oac-loading] body{visibility:hidden}`

// Expand turns the instances of a board into the elements of their components.
func (b *Board) Expand(kit Kit) (*Built, error) {
	x := &expander{components: kit.Components}
	content, err := x.nodes(b.Content, &scope{src: &b.source, prefix: b.Name})
	if err != nil {
		return nil, err
	}
	return &Built{Content: content, Components: x.used}, nil
}

// Build returns the document that shows a board in a view. The same input gives the same text.
func (b *Board) Build(kit Kit, view View) (*Built, error) {
	built, err := b.Expand(kit)
	if err != nil {
		return nil, err
	}
	boot, err := json.Marshal(map[string]any{
		"board": b.Name, "frame": view.Frame,
		"state": orEmpty(b.State), "set": orEmpty(view.State), "app": orEmpty(kit.App),
	})
	if err != nil {
		return nil, fmt.Errorf("encode the state of %s: %w", b.Name, err)
	}
	var doc strings.Builder
	fmt.Fprintf(&doc, "<!doctype html>\n<html data-theme=\"%s\" data-oac-loading>\n<head>\n<meta charset=\"utf-8\">\n", markup.EscapeAttr(view.Theme))
	fmt.Fprintf(&doc, "<meta name=\"viewport\" content=\"width=device-width\">\n<link rel=\"icon\" href=\"data:,\">\n<title>%s</title>\n", markup.EscapeText(b.Name))
	fmt.Fprintf(&doc, "<script src=\"%s\"></script>\n", RuntimePath)
	fmt.Fprintf(&doc, "<script type=\"application/json\" id=\"oac-boot\">%s</script>\n", boot)
	for _, css := range []string{baseCSS + pageCSS(view.Size), kit.TokensCSS, kit.Styles, componentsCSS(kit, built.Components), b.CSS} {
		fmt.Fprintf(&doc, "<style>%s</style>\n", endOfStyle.ReplaceAllString(css, `<\$1`))
	}
	doc.WriteString("</head>\n<body>\n")
	doc.WriteString(markup.Render(built.Content))
	doc.WriteString("\n<script>oacBoot()</script>\n")
	for _, script := range b.scripts {
		design := script.Clone()
		design.SetAttr("data-design", "")
		doc.WriteString(markup.Render([]*markup.Node{design}) + "\n")
	}
	doc.WriteString("</body>\n</html>\n")
	built.HTML = doc.String()
	return built, nil
}

func orEmpty(values map[string]any) map[string]any {
	if values == nil {
		return map[string]any{}
	}
	return values
}

// pageCSS sets the paper for printing. The pages of a flowing size have the A4 or Letter shape.
func pageCSS(size canvas.Size) string {
	height := size.Height
	if size.Auto {
		papers := map[int]int{794: 1123, 816: 1056}
		if height = papers[size.Width]; height == 0 {
			return ""
		}
	}
	if height == 0 {
		return ""
	}
	return fmt.Sprintf("@page{size:%dpx %dpx;margin:0}", size.Width, height)
}

// componentsCSS keeps the styles of each component inside the elements it is the root of.
func componentsCSS(kit Kit, used []string) string {
	var css strings.Builder
	for _, name := range used {
		root := fmt.Sprintf(":where([%s~=%q])", componentAttr, name)
		css.WriteString(stylesheet.Scope(kit.Components[name].CSS, root))
	}
	return css.String()
}

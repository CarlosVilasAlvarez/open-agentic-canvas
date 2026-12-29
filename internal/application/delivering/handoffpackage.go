package delivering

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

// Tailwind makes its classes from these namespaces.
var themeNames = map[string]string{"space": "spacing", "spacing": "spacing", "radius": "radius", "color": "color", "font": "font", "shadow": "shadow"}

func theme(set *tokens.Set) string {
	var b strings.Builder
	b.WriteString("@import \"tailwindcss\";\n@theme {\n")
	themeTokens(&b, set.All())
	for _, t := range set.TextStyles() {
		fmt.Fprintf(&b, "  --text-%s: %s;\n", t.Name, t.Size)
		for _, extra := range [][2]string{{"line-height", t.Line}, {"letter-spacing", t.Spacing}, {"font-weight", t.Weight}} {
			if extra[1] != "" {
				fmt.Fprintf(&b, "  --text-%s--%s: %s;\n", t.Name, extra[0], extra[1])
			}
		}
	}
	b.WriteString("}\n")
	for _, name := range set.Themes() {
		fmt.Fprintf(&b, ":root[data-theme=%q] {\n", name)
		themeTokens(&b, set.ThemeTokens(name))
		b.WriteString("}\n")
	}
	return b.String()
}

func themeTokens(b *strings.Builder, all []tokens.Token) {
	for _, t := range all {
		group, rest, _ := strings.Cut(t.Path, ".")
		namespace, known := themeNames[group]
		if !known {
			namespace = group
		}
		name := strings.Trim(namespace+"-"+strings.ReplaceAll(rest, ".", "-"), "-")
		fmt.Fprintf(b, "  --%s: %s;\n", name, t.Resolved)
	}
}

type Packager struct {
	service *Service
	now     *workspace.Snapshot
	files   []Content
}

func (p *Packager) add(name, text string) {
	if !slices.ContainsFunc(p.files, func(c Content) bool { return c.name == name }) {
		p.files = append(p.files, Content{name, []byte(text)})
	}
}

var oidAttr = regexp.MustCompile(` data-oid="[^"]*"`)

func (p *Packager) board(sc Screen) error {
	doc, err := p.now.Build(sc.frames[0])
	if err != nil {
		return err
	}
	source, err := p.now.Board(sc.board)
	if err != nil {
		return err
	}
	css := source.CSS
	for _, name := range doc.Components {
		component, err := p.now.Component(name)
		if err != nil {
			return err
		}
		css = stylesheet.Scope(component.CSS, fmt.Sprintf(":where([data-c~=%q])", name)) + "\n" + css
		p.add("components/"+name+".html", component.Doc.Source)
	}
	styles, _ := p.now.File(workspace.StylesFile)
	html := oidAttr.ReplaceAllString(markup.Render(doc.Content), "")
	page := "<!doctype html>\n<meta charset=\"utf-8\">\n<link rel=\"stylesheet\" href=\"../tokens.css\">\n" +
		"<style>\n*,*::before,*::after{box-sizing:border-box}body{margin:0}\n" + endOfStyle.ReplaceAllString(string(styles.Data)+css, `<\/$1`) + "</style>\n" +
		strings.ReplaceAll(html, "assets/", "../assets/") + "\n"
	p.add("boards/"+sc.board+".html", page)
	p.add("boards/"+sc.board+".source.html", boardText(p.now, sc.board))
	return nil
}

func (p *Packager) assets(ctx context.Context) error {
	var wanted []string
	for _, file := range p.files {
		wanted = append(wanted, assetRef.FindAllString(string(file.data), -1)...)
	}
	slices.Sort(wanted)
	for _, ref := range slices.Compact(wanted) {
		asset, ok, err := p.service.deps.Workspace.ReadFile(ctx, ref)
		if err != nil {
			return fmt.Errorf("read %s: %w", ref, err)
		}
		if ok {
			p.files = append(p.files, Content{ref, asset.Data})
		}
	}
	return nil
}

func (p *Packager) pictures(ctx context.Context, screens []Screen) error {
	var frames []Screen
	for _, sc := range screens {
		for _, frame := range sc.frames {
			frames = append(frames, Screen{board: frame.ID, frames: []canvas.Frame{frame}})
		}
	}
	shots := make([]Content, len(frames))
	failed := parallel(len(frames), func(i int) error {
		view, err := p.service.openFrame(ctx, frames[i].frames[0], 1)
		if err != nil {
			return err
		}
		defer view.page.Close()
		data, err := view.screenshot(ctx, "png", 1)
		shots[i] = Content{"pictures/" + frames[i].board + ".png", data}
		return err
	})
	p.files = append(p.files, shots...)
	return errors.Join(failed...)
}

// HandoffOutput.Text relies on the spec being the first file.
func (s *Service) writePackage(ctx context.Context, doc Document, in HandoffInput) ([]Exported, error) {
	p := &Packager{service: s, now: s.deps.Workspace.Snapshot()}
	if err := p.fill(ctx, doc); err != nil {
		return nil, err
	}
	for i := range p.files {
		p.files[i].name = path.Join(in.Out, p.files[i].name)
	}
	return s.publish(ctx, p.files, in.Overwrite)
}

func (p *Packager) fill(ctx context.Context, doc Document) error {
	set, err := p.now.Tokens()
	if err != nil {
		return err
	}
	p.add("README.md", doc.Spec)
	p.add("tokens.css", set.CSS())
	p.add("theme.css", theme(set))
	for _, sc := range doc.Screens {
		if err := p.board(sc); err != nil {
			return err
		}
	}
	if err := p.assets(ctx); err != nil {
		return err
	}
	return p.pictures(ctx, doc.Screens)
}

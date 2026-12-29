package reading

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/stylesheet"
)

// searchable is what find compares of one element. It is worked out once per version of its file,
// so that a search only compares.
type searchable struct {
	address, role, tag string
	// roots are the components the element is an instance or the root of.
	roots    []string
	instance bool
	// own is what the element itself says, whole all the text in it; folded for comparing.
	own, whole             string
	foldedOwn, foldedWhole string
	// variables and textStyles are the tokens that style it.
	variables, textStyles []string
	// parent is the index of the element around it, -1 for a root.
	parent int
}

// boardFacts reads a board with its components expanded, so that text given to one is found. A
// board that cannot be read or built has nothing to find: status says why.
func boardFacts(now *workspace.Snapshot, name string) []searchable {
	// What a board expands to also changes with its components.
	var key strings.Builder
	key.WriteString("reading.find")
	for _, component := range now.Names(workspace.Components) {
		file, _ := now.File(workspace.Components.Path(component))
		key.WriteString(" " + file.Hash)
	}
	facts, err := workspace.Remember(now, key.String(), workspace.Boards.Path(name), func() ([]searchable, error) {
		source, err := now.Board(name)
		if err != nil {
			return nil, err
		}
		kit, err := now.Kit()
		if err != nil {
			return nil, err
		}
		built, err := source.Expand(kit)
		if err != nil {
			return nil, err
		}
		reader := reader{css: rules(source.CSS, ""), address: func(n *markup.Node) string {
			address, _ := n.Attr(board.AddressAttr)
			return address
		}}
		for _, used := range built.Components {
			reader.css = append(reader.css, rules(kit.Components[used].CSS, used)...)
		}
		reader.read(built.Content, -1)
		return reader.facts, nil
	})
	if err != nil {
		return nil
	}
	return facts
}

// componentFacts reads the source of a component, whose elements have only names.
func componentFacts(now *workspace.Snapshot, name string) []searchable {
	facts, err := workspace.Remember(now, "reading.find", workspace.Components.Path(name), func() ([]searchable, error) {
		c, err := now.Component(name)
		if err != nil {
			return nil, err
		}
		reader := reader{css: rules(c.CSS, ""), address: func(n *markup.Node) string { return "c-" + name + "/" + c.NameOf(n) }}
		reader.read(c.Content, -1)
		return reader.facts, nil
	})
	if err != nil {
		return nil
	}
	return facts
}

// reader collects the facts of a tree.
type reader struct {
	css     []rule
	address func(*markup.Node) string
	facts   []searchable
}

func (r *reader) read(nodes []*markup.Node, parent int) {
	for _, node := range elements(nodes) {
		at := len(r.facts)
		fact := describeElement(node)
		fact.address, fact.parent = r.address(node), parent
		fact.variables = variablesOf(node, r.css)
		r.facts = append(r.facts, fact)
		r.read(node.Children, at)
	}
}

func describeElement(node *markup.Node) searchable {
	component, _ := node.Attr("data-c")
	instance, isInstance := board.IsComponent(node)
	roots := strings.Fields(component)
	if isInstance {
		roots = append(roots, instance)
	}
	own, whole := withLabels(node, ownText(node)), withLabels(node, node.InnerText())
	return searchable{
		role: roleOf(node), tag: node.Tag, roots: roots, instance: isInstance,
		own: own, whole: whole, foldedOwn: fold(own), foldedWhole: fold(whole),
		textStyles: textStyles(node),
	}
}

// withLabels adds to a text what the attributes label the element with.
func withLabels(node *markup.Node, text string) string {
	for _, name := range append(slices.Clone(saying), "value") {
		if value, _ := node.Attr(name); value != "" {
			text = strings.TrimSpace(text + " " + value)
		}
	}
	return text
}

var accents = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c")

// fold makes texts comparable whatever their case and accents.
func fold(text string) string {
	return accents.Replace(strings.Join(strings.Fields(strings.Map(unicode.ToLower, text)), " "))
}

var tagRoles = map[string]string{
	"article": "article", "aside": "complementary", "button": "button", "dialog": "dialog", "footer": "contentinfo",
	"form": "form", "header": "banner", "h1": "heading", "h2": "heading", "h3": "heading", "h4": "heading",
	"h5": "heading", "h6": "heading", "img": "img", "li": "listitem", "main": "main", "nav": "navigation",
	"ol": "list", "select": "combobox", "summary": "button", "table": "table", "textarea": "textbox", "ul": "list",
}

var inputRoles = map[string]string{
	"button": "button", "checkbox": "checkbox", "image": "button", "radio": "radio", "range": "slider",
	"reset": "button", "search": "searchbox", "submit": "button", "hidden": "",
}

// roleOf is the explicit role, or the one the tag implies.
func roleOf(node *markup.Node) string {
	if role, ok := node.Attr("role"); ok {
		first, _, _ := strings.Cut(role, " ")
		return first
	}
	switch node.Tag {
	case "a":
		if _, ok := node.Attr("href"); ok {
			return "link"
		}
		return ""
	case "input":
		kind, _ := node.Attr("type")
		if role, ok := inputRoles[strings.ToLower(kind)]; ok {
			return role
		}
		return "textbox"
	}
	return tagRoles[node.Tag]
}

func textStyles(node *markup.Node) []string {
	class, _ := node.Attr("class")
	var found []string
	for _, name := range strings.Fields(class) {
		if style, ok := strings.CutPrefix(name, "text-"); ok {
			found = append(found, style)
		}
	}
	return found
}

// rule is one declaration and the component it is scoped to.
type rule struct {
	declaration stylesheet.Declaration
	component   string
}

func rules(css, component string) []rule {
	var found []rule
	for _, d := range stylesheet.Scan(css) {
		if len(stylesheet.Variables(d.Value)) > 0 {
			found = append(found, rule{d, component})
		}
	}
	return found
}

// variablesOf lists the variables that style an element: by its style attribute or a rule that
// reaches it.
func variablesOf(node *markup.Node, css []rule) []string {
	style, _ := node.Attr("style")
	declarations := stylesheet.ScanInline(style)
	for _, r := range css {
		if within(node, r.component) && reaches(r.declaration.Selector, node) {
			declarations = append(declarations, r.declaration)
		}
	}
	var found []string
	for _, d := range declarations {
		found = append(found, stylesheet.Variables(d.Value)...)
	}
	return found
}

// within says whether an element belongs to an instance of the component.
func within(node *markup.Node, component string) bool {
	if component == "" {
		return true
	}
	for at := node; at != nil; at = at.Parent {
		roots, _ := at.Attr("data-c")
		if slices.Contains(strings.Fields(roots), component) {
			return true
		}
	}
	return false
}

var simple = regexp.MustCompile(`[.#]?[A-Za-z0-9_-]+`)

// reaches compares the last part of each selector with the element's tag, classes and id. What the
// selector says about ancestors is not looked at.
func reaches(selectors string, node *markup.Node) bool {
	class, _ := node.Attr("class")
	id, _ := node.Attr("id")
	has := func(part string) bool {
		switch part[0] {
		case '.':
			return slices.Contains(strings.Fields(class), part[1:])
		case '#':
			return id == part[1:]
		}
		return node.Tag == part
	}
	return slices.ContainsFunc(strings.Split(selectors, ","), func(selector string) bool {
		words := strings.Fields(selector)
		if len(words) == 0 {
			return false
		}
		last, _, _ := strings.Cut(words[len(words)-1], ":")
		parts := simple.FindAllString(last, -1)
		return len(parts) > 0 && !slices.ContainsFunc(parts, func(part string) bool { return !has(part) })
	})
}

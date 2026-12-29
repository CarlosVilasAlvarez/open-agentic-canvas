package editing

import (
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
)

var (
	variableUse   = regexp.MustCompile(`var\(\s*--([A-Za-z0-9_-]+)`)
	classSelector = regexp.MustCompile(`\.(text-[\w-]+)`)
	// A class that only contains the name of a text class is another one.
	classWord = regexp.MustCompile(`(?:^|[^\w-])(text-[\w-]+)`)
)

// translated lists the edits that replace the first group of each match that the names translate.
func translated(text string, offset int, pattern *regexp.Regexp, names map[string]string) []markup.Edit {
	var edits []markup.Edit
	for _, m := range pattern.FindAllStringSubmatchIndex(text, -1) {
		if to, ok := names[text[m[2]:m[3]]]; ok {
			edits = append(edits, markup.Edit{Start: offset + m[2], End: offset + m[3], Text: to})
		}
	}
	return edits
}

// classEdits renames the text classes in the class attributes of a file.
func classEdits(doc *markup.Document, names map[string]string) []markup.Edit {
	var edits []markup.Edit
	for node := range doc.Elements() {
		if at := slices.IndexFunc(node.Attrs, func(a markup.Attr) bool { return a.Name == "class" }); at >= 0 {
			attr := node.Attrs[at]
			edits = append(edits, translated(doc.Source[attr.Start:attr.End], attr.Start, classWord, names)...)
		}
	}
	return edits
}

// retoken rewrites the uses of renamed tokens in a file with styles.
func retoken(b *batch, path string, names map[string]string) error {
	text := b.text(path)
	edits := translated(text, 0, variableUse, names)
	edits = append(edits, translated(text, 0, classSelector, names)...)
	if doc, err := markup.Parse(path, text); err == nil && isMarkup(path) {
		edits = append(edits, classEdits(doc, names)...)
	}
	return b.edit(path, edits)
}

// themed lists the paths that themes give values to.
func themed(set *tokens.Set) []string {
	var paths []string
	for _, theme := range set.Themes() {
		for _, token := range set.ThemeTokens(theme) {
			paths = append(paths, token.Path)
		}
	}
	return paths
}

// grouped writes one line per first segment of the paths, in the order of the file.
func grouped(list []tokens.Token) []string {
	var lines []string
	group := ""
	for _, token := range list {
		head, rest, nested := strings.Cut(token.Path, ".")
		if !nested {
			head, rest = "", token.Path
		}
		entry := rest + "=" + token.Value
		if len(lines) > 0 && head == group {
			lines[len(lines)-1] += ", " + entry
			continue
		}
		group = head
		if head != "" {
			entry = head + ": " + entry
		}
		lines = append(lines, entry)
	}
	return lines
}

// listing is the compact text of the tokens.
func listing(set *tokens.Set) string {
	lines := grouped(set.All())
	var styles []string
	for _, style := range set.TextStyles() {
		parts := []string{style.Weight, style.Size, style.Line, style.Spacing, style.Font}
		styles = append(styles, style.Name+"="+strings.Join(strings.Fields(strings.Join(parts, " ")), " "))
	}
	if len(styles) > 0 {
		lines = append(lines, "text (class text-<name>): "+strings.Join(styles, "; "))
	}
	for _, theme := range set.Themes() {
		lines = append(lines, "theme "+theme+": "+strings.Join(grouped(set.ThemeTokens(theme)), "; "))
	}
	if len(lines) == 0 {
		return `there are no tokens: send {"set":{"color.ink":"#111111"}} or import`
	}
	return strings.Join(lines, "\n")
}

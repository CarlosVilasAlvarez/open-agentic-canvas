package markup

import (
	"slices"
	"strings"
)

// rewrite is what a browser would do to a nesting, and how to write it instead.
type rewrite struct{ problem, fix string }

// nestingRewrite says why a browser would rewrite <tag> opened inside the open elements, so that
// the tree would not be the page's DOM. It returns nil when the nesting is kept.
func nestingRewrite(open []*Node, tag string) *rewrite {
	if tag == "image" {
		return &rewrite{"browsers read <image> as <img>", "Write <img>"}
	}
	if len(open) == 0 {
		return nil
	}
	parent := open[len(open)-1].Tag
	if r := tableRewrite(parent, tag); r != nil {
		return r
	}
	if blockElements[tag] && insideParagraph(open) {
		return &rewrite{"<p> cannot contain <" + tag + ">: browsers close the <p> first",
			"Close the <p> before <" + tag + ">, or use a <div> instead of the <p>"}
	}
	if (tag == "a" || tag == "button" || tag == "form") && isOpen(open, tag) {
		return &rewrite{"<" + tag + "> cannot contain <" + tag + ">: browsers close or drop one of them",
			"Close the first <" + tag + "> before opening another"}
	}
	return closedByNext(open, parent, tag)
}

// standsIn are the elements that only the listed parents keep.
var standsIn = map[string]map[string]bool{
	"caption": set("table"), "colgroup": set("table"), "thead": set("table"), "tbody": set("table"),
	"tfoot": set("table"), "col": set("colgroup"), "tr": set("thead tbody tfoot"),
	"td": set("tr"), "th": set("tr"),
}

// holds are the only children that the parts of a table keep.
var holds = map[string]map[string]bool{
	"table":    set("caption colgroup thead tbody tfoot script style template"),
	"thead":    set("tr script style template"),
	"tbody":    set("tr script style template"),
	"tfoot":    set("tr script style template"),
	"tr":       set("td th script style template"),
	"colgroup": set("col template"),
}

// IsTablePart tells whether only the elements of a table can stand inside the element.
func IsTablePart(tag string) bool { return holds[tag] != nil }

// standsForOthers reports the elements that are replaced before a browser sees them, or that keep
// their content apart, so what stands in or around them is not judged.
func standsForOthers(tag string) bool {
	return tag == "slot" || tag == "template" || strings.HasPrefix(tag, "c-") ||
		strings.HasPrefix(tag, "sc-") || strings.HasPrefix(tag, "dc-")
}

var missingWrappers = map[string]string{
	"tr":  "Wrap the rows in <tbody>",
	"td":  "Put the cell inside a row, <tr>, or use a <div>",
	"th":  "Put the cell inside a row, <tr>, or use a <div>",
	"col": "Wrap the columns in <colgroup>",
}

func tableRewrite(parent, tag string) *rewrite {
	if standsForOthers(parent) || standsForOthers(tag) {
		return nil
	}
	lost := IsTablePart(parent) && !holds[parent][tag]
	misplaced := standsIn[tag] != nil && !standsIn[tag][parent]
	if !lost && !misplaced {
		return nil
	}
	fix, ok := missingWrappers[tag]
	switch {
	case parent == "table" && (tag == "td" || tag == "th"):
		fix = "Wrap the cells in <tbody><tr>"
	case !ok && standsIn[tag] != nil:
		fix = "Put <" + tag + "> directly inside a <table>"
	case !ok:
		fix = "Move it into a <td>, or out of the table"
	}
	return &rewrite{"<" + parent + "> cannot contain <" + tag + "> directly: browsers move, drop or wrap it", fix}
}

// itemEnds are the items whose start tag closes an open one of the same group.
var itemEnds = map[string][]string{"li": {"li"}, "dt": {"dt", "dd"}, "dd": {"dt", "dd"}}

// itemBarriers keep an outer item open: the special elements of HTML other than address, div
// and p.
var itemBarriers = set("applet article aside blockquote body button caption center details dir dl " +
	"fieldset figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup main marquee menu nav " +
	"object ol pre section summary table tbody td template tfoot th thead tr ul")

var headings = set("h1 h2 h3 h4 h5 h6")

// closedByNext covers the elements whose end tag is optional, which the start of another ends.
func closedByNext(open []*Node, parent, tag string) *rewrite {
	closed := ""
	switch {
	case headings[tag] && headings[parent], tag == parent && (tag == "option" || tag == "optgroup"):
		closed = parent
	case tag == "optgroup" && parent == "option":
		closed = parent
	default:
		closed = openItem(open, itemEnds[tag])
	}
	if closed == "" {
		return nil
	}
	return &rewrite{"<" + closed + "> cannot contain <" + tag + ">: browsers close the <" + closed + "> first",
		"Write </" + closed + "> before <" + tag + ">, or nest it inside a list of its own"}
}

func openItem(open []*Node, group []string) string {
	if group == nil {
		return ""
	}
	for _, n := range slices.Backward(open) {
		switch {
		case slices.Contains(group, n.Tag):
			return n.Tag
		case itemBarriers[n.Tag] || standsForOthers(n.Tag):
			return ""
		}
	}
	return ""
}

// breaksOut are the HTML elements that end SVG and MathML content where they stand.
var breaksOut = set("b big blockquote br center code dd div dl dt em embed h1 h2 h3 h4 h5 h6 hr i " +
	"img li listing menu meta nobr ol p pre ruby s small span strong strike sub sup table tt u ul var")

// takesHTML are the SVG and MathML elements whose content may be HTML.
var takesHTML = set("title desc mi mo mn ms mtext annotation-xml")

func foreignRewrite(parent, tag string) *rewrite {
	if !breaksOut[tag] || takesHTML[parent] {
		return nil
	}
	return &rewrite{"<" + tag + "> cannot stand in SVG or MathML: browsers move it out",
		"Wrap HTML in <foreignObject>, or use SVG elements"}
}

func insideParagraph(open []*Node) bool {
	for _, n := range slices.Backward(open) {
		if n.Tag == "p" {
			return true
		}
		if paragraphBarriers[n.Tag] {
			return false
		}
	}
	return false
}

func isOpen(open []*Node, tag string) bool {
	return slices.ContainsFunc(open, func(n *Node) bool { return n.Tag == tag })
}

// textRewrite says why a browser would move text out of the element it is written in.
func textRewrite(open []*Node, text string) *rewrite {
	if len(open) == 0 || !IsTablePart(open[len(open)-1].Tag) || strings.TrimSpace(text) == "" {
		return nil
	}
	parent := open[len(open)-1].Tag
	return &rewrite{"<" + parent + "> cannot contain text: browsers move it out of the table",
		"Put the text inside a <td>"}
}

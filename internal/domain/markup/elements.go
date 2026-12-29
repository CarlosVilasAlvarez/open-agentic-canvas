package markup

import "strings"

func set(names string) map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Fields(names) {
		m[name] = true
	}
	return m
}

var (
	voidElements = set("area base br col embed hr img input link meta source track wbr")

	// blockElements are the ones whose start tag makes a browser close an open <p>.
	blockElements = set("address article aside blockquote center details dialog dd div dl dt fieldset " +
		"figcaption figure footer form h1 h2 h3 h4 h5 h6 header hgroup hr li main menu nav ol p pre " +
		"search section summary table ul")

	// paragraphBarriers hide an outer <p> from a block element inside them.
	paragraphBarriers = set("button caption marquee math object svg table td template th")

	documentElements = set("html head body")
)

func isRawText(tag string) bool { return tag == "script" || tag == "style" }

// isEscapableRawText reports the elements whose content is text with entities.
func isEscapableRawText(tag string) bool { return tag == "textarea" || tag == "title" }

// contentIsForeign reports whether the children of the element follow the SVG and MathML rules.
func contentIsForeign(tag string, foreign bool) bool {
	if tag == "svg" || tag == "math" {
		return true
	}
	return foreign && tag != "foreignObject"
}

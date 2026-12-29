package reading

import (
	"slices"
	"strings"
)

// query is a find made ready to test elements.
type query struct {
	in    FindInput
	text  string
	role  string
	token string
	// under is the address that results must be inside, empty for anywhere.
	under string
}

var roleNames = map[string]string{"image": "img", "input": "textbox", "text field": "textbox"}

// namedByContent are the roles whose name is all the text inside.
var namedByContent = []string{"button", "link", "heading", "tab", "menuitem", "option", "switch"}

func newQuery(in FindInput, under string) query {
	role := strings.ToLower(in.Role)
	if known, ok := roleNames[role]; ok {
		role = known
	}
	in.Tag, in.Component = strings.ToLower(in.Tag), strings.TrimPrefix(in.Component, "c-")
	token := strings.TrimSuffix(strings.TrimPrefix(in.Token, "var("), ")")
	return query{
		in: in, text: fold(in.Text), role: role, under: strings.TrimPrefix(under, "c-"),
		token: strings.TrimPrefix(strings.TrimPrefix(token, "--"), "."),
	}
}

// wording is the text an element is known by for this query, and the same folded.
func (q query) wording(f *searchable) (text, folded string) {
	if f.instance || q.in.Component != "" || slices.Contains(namedByContent, f.role) {
		return f.whole, f.foldedWhole
	}
	return f.own, f.foldedOwn
}

func (q query) hasTag(f *searchable) bool {
	return q.in.Tag == "" || f.tag == q.in.Tag || slices.Contains(f.roots, strings.TrimPrefix(q.in.Tag, "c-"))
}

func (q query) styles(f *searchable) bool {
	if q.token == "" {
		return true
	}
	named := func(variable string) bool { return variable == q.token || strings.HasSuffix(variable, "-"+q.token) }
	hasStyle := func(style string) bool { return style == q.token || "text-"+style == q.token }
	return slices.ContainsFunc(f.textStyles, hasStyle) || slices.ContainsFunc(f.variables, named)
}

func (q query) matches(f *searchable) bool {
	_, folded := q.wording(f)
	return (q.text == "" || strings.Contains(folded, q.text)) &&
		(q.role == "" || f.role == q.role) &&
		(q.in.Component == "" || slices.Contains(f.roots, q.in.Component)) &&
		q.hasTag(f) && q.styles(f)
}

// wants says whether a match is asked for. A control that matches by its text hides the spans
// inside that only match because of the same words: said says one above already did.
func (q query) wants(address string, said bool) bool {
	repeats := said && q.text != "" && q.role == "" && q.in.Tag == "" && q.in.Token == ""
	inside := q.under == "" || strings.HasPrefix(strings.TrimPrefix(address, "c-")+"/", q.under+"/")
	return inside && !repeats
}

// all says which of the elements match.
func (q query) all(facts []searchable) []bool {
	matched := make([]bool, len(facts))
	for i := range facts {
		matched[i] = q.matches(&facts[i])
	}
	return matched
}

// search goes through the elements of a file, parents before what they hold.
func (q query) search(facts []searchable) []Match {
	var found []Match
	matched := q.all(facts)
	said := make([]bool, len(facts))
	for i := range facts {
		f := &facts[i]
		above := f.parent >= 0 && said[f.parent]
		said[i] = above || matched[i] && slices.Contains(namedByContent, f.role)
		if matched[i] && q.wants(f.address, above) {
			text, _ := q.wording(f)
			found = append(found, Match{Address: f.address, Role: f.role, Tag: f.tag, Text: short(text, textShown)})
		}
	}
	return found
}

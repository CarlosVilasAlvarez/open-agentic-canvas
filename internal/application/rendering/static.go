package rendering

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/stylesheet"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/tokens"
)

type sources struct {
	now     *workspace.Snapshot
	covered scope
}

func (s *sources) findings() ([]Finding, error) {
	now, covered := s.now, s.covered
	found := fileProblems(now, covered.paths())
	set, err := now.Tokens()
	if err != nil {
		return found, nil // Told as a file problem, and nothing can be compared with it.
	}
	sheets, project := sheetsFor(now, covered.files), sheetsFor(now, projectFiles(now))
	found = append(found, usesIn(set, project).findings(usesIn(set, sheets), offered(now))...)
	found = append(found, unknownTokens(definedVariables(set, project), sheets)...)
	found = append(found, brokenAssets(now, sheets)...)
	found = append(found, unsizedImages(sheets)...)
	links, err := brokenLinks(now, sheets)
	if err != nil {
		return nil, err
	}
	found = append(found, links...)
	found = append(found, unusedState(sheets)...)
	found = append(found, undeclaredShared(now, sheets)...)
	found = append(found, refusedStates(now, covered.frames)...)
	return append(found, flowTargets(now, covered.flows)...), nil
}

func projectFiles(now *workspace.Snapshot) []string {
	return slices.Concat(now.Paths("boards/"), now.Paths("components/"), []string{workspace.StylesFile})
}

func (s scope) paths() []string {
	paths := slices.Clone(s.files)
	for _, name := range s.flows {
		paths = append(paths, workspace.Flows.Path(name))
	}
	return append(paths, workspace.TokensFile, workspace.CanvasFile, workspace.AppFile)
}

func fileProblems(now *workspace.Snapshot, paths []string) []Finding {
	var found []Finding
	for _, p := range now.Problems() {
		if slices.Contains(paths, p.Path) {
			found = append(found, Finding{Rule: p.Code, Severity: SeverityError, File: p.Path, Message: p.Message, Fix: p.Fix})
		}
	}
	return found
}

type rawKind struct {
	rule, what string
	properties *regexp.Regexp
	literals   func(string) []string
	// A value that matches no token is reported only if the project has one of these groups.
	groups []string
}

var rawKinds = []rawKind{
	{"raw-color", "color", regexp.MustCompile(`color|^(background|fill|stroke|outline|border|border-(top|right|bottom|left))$`), stylesheet.Colors, []string{"color", "colors"}},
	{"raw-size", "spacing", regexp.MustCompile(`^((padding|margin)(-.+)?|((row|column)-)?gap)$`), stylesheet.Lengths, []string{"space", "spacing"}},
	{"raw-size", "radius", regexp.MustCompile(`radius`), stylesheet.Lengths, []string{"radius", "radii"}},
	{"raw-size", "font size", regexp.MustCompile(`^font-size$`), stylesheet.Lengths, []string{"text", "size", "sizes"}},
}

// In px. Lengths up to this are lines, not steps of a scale.
const hairline = 2

func isHairline(literal string) bool {
	number, ok := strings.CutSuffix(literal, "px")
	n, err := strconv.ParseFloat(number, 64)
	return ok && err == nil && n >= -hairline && n <= hairline
}

func hasGroup(set *tokens.Set, groups []string) bool {
	if slices.Contains(groups, "text") && len(set.TextStyles()) > 0 {
		return true
	}
	return slices.ContainsFunc(set.All(), func(t tokens.Token) bool {
		group, _, _ := strings.Cut(t.Path, ".")
		return slices.Contains(groups, group)
	})
}

type use struct {
	rule, what        string
	literal, variable string
}

// How many times a value without a token is written before a step of a scale seems to be missing.
const often = 3

// Numbers inside calc, min, max and clamp belong to no scale.
var computations = regexp.MustCompile(`(?i)\b(calc|min|max|clamp)\(([^()]|\((?:[^()]|\([^()]*\))*\))*\)`)

type candidate struct {
	kind    rawKind
	literal string
}

func candidates(property, value string) []candidate {
	var found []candidate
	for _, kind := range rawKinds {
		if !kind.properties.MatchString(property) {
			continue
		}
		written := value
		if kind.rule == "raw-size" {
			written = computations.ReplaceAllString(value, "")
		}
		for _, literal := range kind.literals(written) {
			if kind.rule != "raw-size" || !isHairline(literal) {
				found = append(found, candidate{kind, literal})
			}
		}
	}
	return found
}

func rawUses(set *tokens.Set, d stylesheet.Declaration) []use {
	property := strings.ToLower(d.Property)
	if strings.HasPrefix(property, "--") {
		return nil
	}
	var found []use
	for _, c := range candidates(property, d.Value) {
		u := use{rule: c.kind.rule, what: c.kind.what, literal: strings.ToLower(c.literal)}
		matches := set.Match(property, c.literal)
		if len(matches) > 0 {
			u.variable = matches[0]
		}
		if len(matches) > 0 || hasGroup(set, c.kind.groups) {
			found = append(found, u)
		}
	}
	return found
}

type tally map[use]map[string]int

func usesIn(set *tokens.Set, sheets []sheet) tally {
	places := tally{}
	for _, s := range sheets {
		for _, d := range s.css {
			for _, found := range rawUses(set, d) {
				if places[found] == nil {
					places[found] = map[string]int{}
				}
				places[found][s.path]++
			}
		}
	}
	return places
}

// Variants offered to choose from repeat the values of their board, so they do not count.
func offered(now *workspace.Snapshot) map[string]bool {
	c, err := now.Canvas()
	if err != nil {
		return nil // Told as a file problem.
	}
	copies := map[string]bool{}
	for _, page := range c.Pages {
		for _, section := range page.Sections {
			for _, frame := range section.Frames {
				path := workspace.Boards.Path(frame.Board)
				before, known := copies[path]
				copies[path] = section.Choose && isCopy(frame.Board, section) && (before || !known)
			}
		}
	}
	return copies
}

func isCopy(board string, section canvas.Section) bool {
	if of, variants := strings.CutSuffix(section.ID, canvas.VariantsSuffix); variants {
		return board != of
	}
	return slices.ContainsFunc(section.Frames, func(f canvas.Frame) bool { return strings.HasPrefix(board, f.Board+"-") })
}

// t counts the whole project, scoped only what is checked.
func (t tally) findings(scoped tally, copies map[string]bool) []Finding {
	var found []Finding
	for _, u := range slices.SortedFunc(maps.Keys(scoped), compareUses) {
		if f, ok := u.finding(t[u], copies); ok {
			found = append(found, f)
		}
	}
	return found
}

func compareUses(a, b use) int {
	return cmp.Or(strings.Compare(a.rule, b.rule), strings.Compare(a.literal, b.literal),
		strings.Compare(a.what, b.what), strings.Compare(a.variable, b.variable))
}

func (u use) finding(places map[string]int, copies map[string]bool) (Finding, bool) {
	files := slices.Sorted(maps.Keys(places))
	total, original := 0, 0
	for path, n := range places {
		total += n
		if !copies[path] {
			original += n
		}
	}
	f := Finding{Rule: u.rule, Severity: SeverityWarning, File: strings.Join(files, ", ")}
	times := count(total, "time")
	if u.variable != "" {
		f.Message = fmt.Sprintf("%s written %s is the token %s", u.literal, times, u.variable)
		f.Fix = fmt.Sprintf("Write var(--%s)", u.variable)
		return f, true
	}
	f.Message = fmt.Sprintf("%s %s written %s matches no token", u.what, u.literal, times)
	f.Fix = "Use a token, or add one to tokens.json"
	return f, original >= often
}

var fallback = regexp.MustCompile(`var\(\s*--([\w-]+)\s*,`)

type definitions struct {
	names, themed map[string]bool
	scripts       string
}

func (d definitions) has(name string) bool {
	return d.names[name] || strings.Contains(d.scripts, "--"+name)
}

// A property that only a theme sets is undefined outside that theme.
func definedVariables(set *tokens.Set, project []sheet) definitions {
	defined, themed := map[string]bool{}, map[string]bool{}
	declare := func(declarations []stylesheet.Declaration) {
		for _, d := range declarations {
			name, ok := strings.CutPrefix(d.Property, "--")
			switch {
			case !ok:
			case strings.Contains(d.Selector, "[data-theme="):
				themed[name] = true
			default:
				defined[name] = true
			}
		}
	}
	declare(stylesheet.Scan(set.CSS()))
	var scripts strings.Builder
	for _, s := range project {
		declare(s.css)
		scripts.WriteString(s.scripts)
	}
	return definitions{defined, themed, scripts.String()}
}

func (d definitions) missing(name string) (why, fix string) {
	if d.themed[name] {
		return "is defined only in a theme", "Give it a value outside the themes in tokens.json"
	}
	return "is not defined anywhere", "Add it to tokens.json, or use one of its names"
}

func unknownTokens(defined definitions, sheets []sheet) []Finding {
	var found []Finding
	for _, s := range sheets {
		for _, d := range s.css {
			for _, name := range required(d.Value) {
				if defined.has(name) {
					continue
				}
				why, fix := defined.missing(name)
				found = append(found, Finding{
					Rule: "unknown-token", Severity: SeverityError, File: s.path,
					Message: fmt.Sprintf("var(--%s) in %s %s", name, d.Property, why), Fix: fix,
				})
			}
		}
	}
	return found
}

func required(value string) []string {
	optional := fallback.FindAllStringSubmatch(value, -1)
	return slices.DeleteFunc(stylesheet.Variables(value), func(name string) bool {
		return slices.ContainsFunc(optional, func(m []string) bool { return m[1] == name })
	})
}

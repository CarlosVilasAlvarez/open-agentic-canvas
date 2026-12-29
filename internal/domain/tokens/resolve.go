package tokens

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

var reference = regexp.MustCompile(`\{([a-zA-Z0-9.-]+)\}`)

// Far beyond any design: they only stop a file that would exhaust the memory when expanded.
const (
	maxResolved   = 64 << 10
	maxReferences = 64
)

// scope is what a {reference} can see.
type scope struct {
	file   string
	values map[string]string
	// done keeps each target resolved once: references that repeat would otherwise double the
	// work at every step.
	done map[string]resolution
}

// resolution is a followed value and the longest chain of references under it.
type resolution struct {
	value string
	depth int
}

func newScope(file string, leaves []leaf) *scope {
	s := &scope{file: file, values: map[string]string{}, done: map[string]resolution{}}
	for _, l := range leaves {
		s.values[l.path] = l.value
	}
	return s
}

// with returns the scope as a theme sees it.
func (s *scope) with(overrides []leaf) *scope {
	themed := &scope{file: s.file, values: maps.Clone(s.values), done: map[string]resolution{}}
	maps.Copy(themed.values, newScope(s.file, overrides).values)
	return themed
}

func (s *scope) resolveAll(leaves []leaf) ([]Token, error) {
	list := make([]Token, 0, len(leaves))
	for _, l := range leaves {
		resolved, err := s.resolve(l.path, l.value, []string{l.path})
		if err != nil {
			return nil, err
		}
		list = append(list, Token{Path: l.path, Name: cssName(l.path), Value: l.value, Resolved: resolved.value})
	}
	return list, nil
}

func cssName(path string) string { return strings.ReplaceAll(path, ".", "-") }

// resolve follows the references of a value written at from. seen holds the chain so far.
func (s *scope) resolve(from, value string, seen []string) (resolution, error) {
	if err := s.checkWritten(from, value); err != nil {
		return resolution{}, err
	}
	var failure error
	depth, length := 0, len(value)
	resolved := reference.ReplaceAllStringFunc(value, func(match string) string {
		if failure != nil {
			return ""
		}
		out, err := s.follow(from, match[1:len(match)-1], seen)
		depth, length = max(depth, out.depth+1), length+len(out.value)-len(match)
		failure = cmp.Or(err, s.checkLength(from, length))
		return out.value
	})
	return resolution{resolved, depth}, failure
}

func (s *scope) follow(from, target string, seen []string) (resolution, error) {
	value, ok := s.values[target]
	if !ok {
		message := fmt.Sprintf("%s: %s refers to {%s}, which does not exist", s.file, from, target)
		return resolution{}, fault.New(fault.Invalid, codeReference, message, "Refer to a token of this file as {group.name}")
	}
	if slices.Contains(seen, target) {
		message := fmt.Sprintf("%s: circular reference: %s refers to {%s}, which leads back to it", s.file, from, target)
		return resolution{}, fault.New(fault.Invalid, codeReference, message, "Give one of them a literal value")
	}
	found, known := s.done[target]
	if len(seen)+found.depth > maxReferences {
		message := fmt.Sprintf("%s: %s leads through more than %d references", s.file, seen[0], maxReferences)
		return resolution{}, fault.New(fault.Invalid, codeReference, message, "Refer to a token closer to the literal value")
	}
	if known {
		return found, nil
	}
	found, err := s.resolve(target, value, append(slices.Clip(seen), target))
	if err == nil {
		s.done[target] = found
	}
	return found, err
}

// checkWritten refuses a value that would end or swallow the CSS declaration it is written in.
func (s *scope) checkWritten(from, value string) error {
	// A reference brings its own braces.
	if rest := reference.ReplaceAllString(value, ""); strings.ContainsAny(rest, ";{}<") {
		return badValue(s.file, []string{from}, "cannot contain ; { } or <")
	}
	if !closes(value) {
		return s.refuse(from, "leaves a quote, a comment or a parenthesis open", "Close it, or remove it")
	}
	return nil
}

func (s *scope) checkLength(from string, length int) error {
	if length <= maxResolved {
		return nil
	}
	reason := fmt.Sprintf("is longer than %d bytes once its references are followed", maxResolved)
	return s.refuse(from, reason, "Repeat fewer references in the values it leads to")
}

func (s *scope) refuse(from, reason, fix string) error {
	return fault.New(fault.Invalid, codeValue, fmt.Sprintf("%s: %s %s", s.file, from, reason), fix)
}

// opaque is what CSS reads as one thing whatever it holds: an escape, a string or a comment.
var opaque = regexp.MustCompile(`(?s)\\.|"(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*'|/\*.*?\*/`)

// closes tells whether a value ends every quote, comment and parenthesis it opens.
func closes(value string) bool {
	rest := opaque.ReplaceAllString(value, " ")
	if strings.ContainsAny(rest, `"'\`) || strings.Contains(rest, "/*") {
		return false
	}
	depth := 0
	for _, c := range rest {
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		}
		if depth < 0 {
			return false
		}
	}
	return depth == 0
}

package adopting

import (
	"context"
	"fmt"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/tokens"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/uikit"
)

const codeNothing = "adopt.nothing"

// Input says what to adopt.
type Input struct {
	From    []string `json:"from,omitempty" doc:"the CSS, tailwind.config or design tokens files to read; without it they are found"`
	Replace bool     `json:"replace,omitempty" doc:"drops the tokens there are now, such as those of oac init; default merges over them"`
}

// adoption is what was worked out before saving it.
type adoption struct {
	look       look
	components []uikit.Component
	more       int
}

// Adopt brings the look of the project into tokens.json, as one revision, and lists its
// components.
func (s *Service) Adopt(ctx context.Context, in Input) (Output, error) {
	files, truncated, err := s.project.Files(ctx)
	if err != nil {
		return Output{}, fmt.Errorf("list the project: %w", err)
	}
	found, err := s.sources(ctx, files, in.From)
	if err != nil {
		return Output{}, err
	}
	a := adoption{look: translate(found)}
	a.components, a.more = s.listComponents(ctx, files)
	if err := a.check(in.From); err != nil {
		return Output{}, err
	}
	if truncated {
		a.look.note("the project has too many files to see them all: name the theme files in from if one is missing")
	}
	return s.save(ctx, in.Replace, a)
}

// check refuses an adoption that found nothing to give.
func (a adoption) check(from []string) error {
	if len(a.look.paths) > 0 || len(from) == 0 && len(a.components) > 0 {
		return nil
	}
	looked := "CSS with @theme, @tailwind or variables under :root, tailwind.config.{js,cjs,mjs,ts}, design tokens JSON (*.tokens.json)"
	message := "found no theme: looked for " + looked + " and components under components/ or ui/"
	if len(from) > 0 {
		message = "there are no tokens in " + strings.Join(from, ", ")
	}
	if len(a.look.notes) > 0 {
		message += " (" + strings.Join(a.look.notes, "; ") + ")"
	}
	return fault.New(fault.NotFound, codeNothing, message,
		`Name the theme files in from, or use tokens with {"import":{"path":"src/theme.css"}} or {"import":{"css":":root{--color-ink:#111}"}}`)
}

// current returns the tokens that the adopted ones go over.
func (s *Service) current(replace bool) (*tokens.Set, error) {
	if replace {
		// Replacing also mends a tokens.json that cannot be read.
		return tokens.Parse(workspace.TokensFile, nil)
	}
	return s.workspace.Snapshot().Tokens()
}

// write saves the tokens as one revision, when there are any to add.
func (s *Service) write(ctx context.Context, set *tokens.Set, l *look) (*tokens.Set, workspace.Result, error) {
	rev := workspace.Result{Rev: s.workspace.Snapshot().Rev, Changed: []string{}}
	if len(l.paths) == 0 {
		l.note("no theme variables were found, so the tokens stay as they were")
		return set, rev, nil
	}
	next, err := set.Update(l.changes)
	if err != nil {
		return nil, rev, err
	}
	if stay := kept(set, l.paths); stay > 0 {
		l.note(fmt.Sprintf("tokens that were there and stay: %d (replace:true drops them)", stay))
	}
	rev, err = s.workspace.Commit(ctx, workspace.Commit{
		Action: "adopt", Summary: "adopt the look of " + strings.Join(l.read, ", "),
		Changes: []workspace.Change{{Path: workspace.TokensFile, Data: next.Encode()}},
	})
	return next, rev, err
}

func (s *Service) save(ctx context.Context, replace bool, a adoption) (Output, error) {
	current, err := s.current(replace && len(a.look.paths) > 0)
	if err != nil {
		return Output{}, err
	}
	next, result, err := s.write(ctx, current, &a.look)
	if err != nil {
		return Output{}, err
	}
	return a.output(next, result), nil
}

func (a adoption) output(set *tokens.Set, result workspace.Result) Output {
	return Output{
		Rev: result.Rev, Changed: result.Changed, Problems: result.Problems,
		Read: a.look.read, Notes: a.look.notes, Tokens: a.look.counts(),
		Components: a.components, More: a.more,
		Themes: themes(set), Next: nextStep(set, len(a.components) > 0),
	}
}

// kept counts the tokens of the set that the adoption does not write.
func kept(set *tokens.Set, adopted map[string]bool) int {
	n := 0
	for _, t := range set.All() {
		if !adopted[t.Path] {
			n++
		}
	}
	return n
}

func themes(set *tokens.Set) []Theme {
	var found []Theme
	for _, name := range set.Themes() {
		found = append(found, Theme{Name: name, Values: len(set.ThemeTokens(name))})
	}
	return found
}

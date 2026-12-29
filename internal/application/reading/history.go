package reading

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/textdiff"
)

const (
	listed     = 10
	diffLines  = 200
	allHistory = 1 << 30
)

// HistoryInput says which revisions.
type HistoryInput struct {
	Rev    int    `json:"rev,omitempty" doc:"Show what this revision changed, as a diff"`
	Target string `json:"target,omitempty" doc:"Only revisions that changed this board, component, flow or file"`
	Limit  int    `json:"limit,omitempty" doc:"How many revisions to list (default 10)"`
}

// Entry is one revision in short.
type Entry struct {
	Rev     int       `json:"rev"`
	Time    time.Time `json:"time"`
	Action  string    `json:"action"`
	Summary string    `json:"summary"`
}

// HistoryOutput is a list of revisions, or the diff of one.
type HistoryOutput struct {
	Revisions []Entry `json:"revisions,omitempty"`
	Diff      string  `json:"diff,omitempty"`
}

// Text lists newest first, or is the diff.
func (o HistoryOutput) Text() string {
	if o.Diff != "" {
		return o.Diff
	}
	if len(o.Revisions) == 0 {
		return "no revisions\n"
	}
	var b strings.Builder
	for _, e := range o.Revisions {
		fmt.Fprintf(&b, "%d  %s  %s: %s\n", e.Rev, e.Time.Local().Format("01-02 15:04"), e.Action, e.Summary)
	}
	return b.String()
}

// History lists the latest revisions or shows what one changed.
func (s *Service) History(ctx context.Context, in HistoryInput) (HistoryOutput, error) {
	path, err := s.historyPath(in.Target)
	if err != nil {
		return HistoryOutput{}, err
	}
	if in.Rev != 0 {
		return s.changesOf(ctx, in.Rev, path)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = listed
	}
	var out HistoryOutput
	for _, r := range s.deps.Workspace.Revisions(allHistory) {
		if path != "" && !touches(r, path) {
			continue
		}
		out.Revisions = append(out.Revisions, Entry{r.Rev, r.Time, r.Action, r.Summary})
		if len(out.Revisions) == limit {
			break
		}
	}
	return out, nil
}

// historyPath is the file a target names, which may be gone by now.
func (s *Service) historyPath(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	found, err := target.Resolve(s.deps.Workspace.Snapshot(), name)
	if err == nil {
		return found.Path, nil
	}
	if deleted, newErr := target.ResolveNew(name); newErr == nil &&
		slices.ContainsFunc(s.deps.Workspace.Revisions(allHistory), func(r workspace.Revision) bool { return touches(r, deleted.Path) }) {
		return deleted.Path, nil
	}
	return "", err
}

func touches(r workspace.Revision, path string) bool {
	return slices.ContainsFunc(r.Files, func(f workspace.FileChange) bool { return f.Path == path })
}

func (s *Service) changesOf(ctx context.Context, rev int, path string) (HistoryOutput, error) {
	revision, err := s.deps.Workspace.Revision(rev)
	if err != nil {
		return HistoryOutput{}, err
	}
	if path != "" && !touches(revision, path) {
		return HistoryOutput{}, fault.Newf(fault.NotFound, "history.unchanged", "revision %d did not change %s", rev, path).
			WithFix("history target=%s lists the revisions that did", path)
	}
	var diff strings.Builder
	for _, change := range revision.Files {
		if path != "" && change.Path != path {
			continue
		}
		text, err := s.diff(ctx, change)
		if err != nil {
			return HistoryOutput{}, err
		}
		diff.WriteString(text)
	}
	return HistoryOutput{Diff: capLines(diff.String(), diffLines)}, nil
}

func (s *Service) diff(ctx context.Context, change workspace.FileChange) (string, error) {
	before, err := s.deps.Workspace.Content(ctx, change.Before)
	if err != nil {
		return "", fmt.Errorf("read the earlier %s: %w", change.Path, err)
	}
	after, err := s.deps.Workspace.Content(ctx, change.After)
	if err != nil {
		return "", fmt.Errorf("read the later %s: %w", change.Path, err)
	}
	if !utf8.Valid(before) || !utf8.Valid(after) {
		return "binary file " + change.Path + " changed\n", nil
	}
	return textdiff.Unified(change.Path, string(before), string(after)), nil
}

func capLines(text string, limit int) string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) <= limit {
		return text
	}
	return strings.Join(lines[:limit], "") + fmt.Sprintf("… %d more lines: pass target to see one file\n", len(lines)-limit)
}

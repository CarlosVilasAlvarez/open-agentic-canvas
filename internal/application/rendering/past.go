package rendering

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

const (
	// looksListed is how many looks of a frame are told, and revisionsRead how far back they are
	// searched for.
	looksListed   = 40
	revisionsRead = 1000
)

// Look is how a frame was from one revision until the next look.
type Look struct {
	Rev     int
	Time    time.Time
	Summary string
	Doc     *workspace.Document
}

// Looks lists the different looks a frame has had, newest first. A revision that did not change how
// it looks has none of its own.
func (s *Service) Looks(ctx context.Context, frameID string) (canvas.Frame, []Look, error) {
	frame, err := s.deps.Workspace.Snapshot().Frame(frameID)
	if err != nil {
		return frame, nil, err
	}
	var looks []Look
	last := ""
	for _, revision := range s.deps.Workspace.Revisions(revisionsRead) {
		if !concerns(revision, frame.Board) {
			continue
		}
		doc := s.pictureAt(ctx, revision.Rev, frameID)
		if doc == nil {
			continue
		}
		look := Look{Rev: revision.Rev, Time: revision.Time, Summary: cmp.Or(revision.Summary, revision.Action), Doc: doc.Document}
		if len(looks) > 0 && doc.picture == last {
			looks[len(looks)-1] = look
			continue
		}
		if len(looks) == looksListed {
			break
		}
		looks, last = append(looks, look), doc.picture
	}
	return frame, looks, nil
}

// concerns says whether a revision may have changed how a board looks.
func concerns(revision workspace.Revision, board string) bool {
	return slices.ContainsFunc(revision.Files, func(f workspace.FileChange) bool {
		isBoard := strings.HasPrefix(f.Path, "boards/")
		return !isBoard && !strings.HasPrefix(f.Path, "flows/") || f.Path == workspace.Boards.Path(board)
	})
}

// seen is a document and what tells its picture apart from others.
type seen struct {
	*workspace.Document
	picture string
}

// pictureAt builds the frame of a revision, nil when it was not there or could not be shown.
func (s *Service) pictureAt(ctx context.Context, rev int, frameID string) *seen {
	then, err := s.deps.Workspace.At(ctx, rev)
	if err != nil {
		return nil
	}
	frame, err := then.Frame(frameID)
	if err != nil {
		return nil
	}
	doc, err := then.Build(frame)
	if err != nil {
		return nil
	}
	// The hash of a document counts every asset of the design: a new one that the frame does not
	// use is not a new look.
	picture := strings.Builder{}
	picture.WriteString(doc.HTML + frame.Size)
	for _, path := range then.Paths(workspace.AssetsDir) {
		if strings.Contains(doc.HTML, path) {
			file, _ := then.File(path)
			picture.WriteString(file.Hash)
		}
	}
	return &seen{doc, workspace.Hash([]byte(picture.String()))}
}

// ThumbAt is Thumb for the design as it was after a revision.
func (s *Service) ThumbAt(ctx context.Context, rev int, frameID string, width int) ([]byte, string, error) {
	defer s.demand.begin()()
	v, err := s.viewAt(ctx, rev, frameID, overrides{})
	if err != nil {
		return nil, "", err
	}
	picture, err := s.picture(ctx, v, min(max(width, minThumb), maxThumb))
	return picture, v.doc.Hash, err
}

// viewAt is view for the design as it was after a revision, or as it is now for 0.
func (s *Service) viewAt(ctx context.Context, rev int, name string, o overrides) (view, error) {
	if rev == 0 {
		return s.view(s.deps.Workspace.Snapshot(), name, o)
	}
	then, err := s.deps.Workspace.At(ctx, rev)
	if err != nil {
		return view{}, err
	}
	v, err := s.view(then, name, o)
	v.rev = rev
	return v, err
}

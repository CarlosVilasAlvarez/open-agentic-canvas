package rendering

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

const (
	looksListed   = 40
	revisionsRead = 1000
)

// Rev is the oldest revision with this look.
type Look struct {
	Rev     int
	Time    time.Time
	Summary string
	Doc     *workspace.Document
}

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

func concerns(revision workspace.Revision, board string) bool {
	return slices.ContainsFunc(revision.Files, func(f workspace.FileChange) bool {
		isBoard := strings.HasPrefix(f.Path, "boards/")
		return !isBoard && !strings.HasPrefix(f.Path, "flows/") || f.Path == workspace.Boards.Path(board)
	})
}

type seen struct {
	*workspace.Document
	picture string
}

// nil when the frame was not there or could not be built.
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
	// doc.Hash counts every asset of the design, so it cannot tell looks apart.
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

func (s *Service) ThumbAt(ctx context.Context, rev int, frameID string, width int) ([]byte, string, error) {
	defer s.demand.begin()()
	v, err := s.viewAt(ctx, rev, frameID, overrides{})
	if err != nil {
		return nil, "", err
	}
	picture, err := s.picture(ctx, v, min(max(width, minThumb), maxThumb))
	return picture, v.doc.Hash, err
}

// Revision 0 is the design as it is now.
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

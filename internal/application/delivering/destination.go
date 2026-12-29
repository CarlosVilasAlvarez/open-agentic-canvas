package delivering

import (
	"context"
	"fmt"
	"path"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	codeOut    = "deliver.out"
	codeExists = "deliver.exists"
)

// designDir is where the sources are: what is delivered never goes over them.
const designDir = "design"

// outside refuses a destination inside the design folder.
func outside(out string) error {
	first, _, _ := strings.Cut(path.Clean(out), "/")
	// Some filesystems take Design for design.
	if !strings.EqualFold(first, designDir) {
		return nil
	}
	return fault.Newf(fault.Invalid, codeOut, "out %q is inside %s/, which holds the sources of the design", out, designDir).
		WithFix("Send a folder or file outside it, such as exports")
}

// publish writes files of the project at their names. It writes none when one of them cannot go
// where it is named, or would replace a file without being told to.
func (s *Service) publish(ctx context.Context, files []Content, overwrite bool) ([]Exported, error) {
	for _, file := range files {
		if err := s.free(ctx, file.name, overwrite); err != nil {
			return nil, err
		}
	}
	var written []Exported
	for _, file := range files {
		if err := s.deps.Project.SaveProject(ctx, file.name, file.data); err != nil {
			return nil, fmt.Errorf("save %s: %w", file.name, err)
		}
		written = append(written, Exported{file.name, len(file.data)})
	}
	return written, nil
}

func (s *Service) free(ctx context.Context, at string, overwrite bool) error {
	for parent := path.Dir(at); parent != "." && parent != "/"; parent = path.Dir(parent) {
		if s.isFile(ctx, parent) {
			return fault.Newf(fault.Conflict, codeOut, "%s is a file, so nothing can be written under it", parent).
				WithFix("Send as out a folder, or a new name")
		}
	}
	if !overwrite && s.isFile(ctx, at) {
		return fault.Newf(fault.Conflict, codeExists, "%s already exists", at).
			WithFix(`Send another out, or "overwrite": true (--overwrite) to replace what is there`)
	}
	return nil
}

// isFile says whether a file can be read there. When the read fails for another reason, the
// write that follows reports it.
func (s *Service) isFile(ctx context.Context, at string) bool {
	_, err := s.deps.Project.ReadProject(ctx, at)
	return err == nil
}

package delivering

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// The paper of documents that flow: their width decides between A4 and Letter.
const letterWidth = 816

// paper is the page rule of a frame: its own size, or sheets for a document that flows.
func paper(width, height int, auto bool) string {
	switch {
	case !auto:
		return fmt.Sprintf("@page{size:%dpx %dpx;margin:0}html,body{height:%dpx;overflow:hidden}", width, height, height)
	case width == letterWidth:
		return fmt.Sprintf("@page{size:%dpx 1056px;margin:0}", width)
	default:
		return fmt.Sprintf("@page{size:%dpx %spx;margin:0}", width, strconv.Itoa(width*1123/794))
	}
}

func (s *Service) printFrame(ctx context.Context, frame canvas.Frame) ([]byte, error) {
	size, err := canvas.ParseSize(frame.Size)
	if err != nil {
		return nil, err
	}
	view, err := s.openFrame(ctx, frame, 1)
	if err != nil {
		return nil, err
	}
	defer view.page.Close()
	rule := paper(view.width, view.height, size.Auto)
	add := "document.head.appendChild(Object.assign(document.createElement('style'),{textContent:" + quoteJS(rule) + "}));void 0"
	if err := view.page.Evaluate(ctx, add, nil); err != nil {
		return nil, fmt.Errorf("set the paper of %s: %w", frame.ID, err)
	}
	data, err := view.page.PDF(ctx)
	if err != nil {
		return nil, fmt.Errorf("print %s: %w", frame.ID, err)
	}
	return data, nil
}

// pdf prints each frame, and joins them when out names one .pdf.
func (s *Service) pdf(ctx context.Context, job Job) (Produced, error) {
	frames, out := job.Frames, job.In.Out
	files := make([]Content, len(frames))
	failed := parallel(len(frames), func(i int) error {
		data, err := s.printFrame(ctx, frames[i])
		files[i] = Content{frames[i].ID + ".pdf", data}
		return err
	})
	if err := errors.Join(failed...); err != nil {
		return Produced{}, err
	}
	if len(files) < 2 || !strings.EqualFold(path.Ext(out), ".pdf") {
		return Produced{Files: files}, nil
	}
	parts := make([][]byte, len(files))
	for i, file := range files {
		parts[i] = file.data
	}
	joined, err := mergePDF(parts)
	if err != nil {
		return Produced{files, []string{"the frames could not be joined into one PDF (" + err.Error() + "): one file per frame"}}, nil
	}
	return Produced{Files: []Content{{path.Base(out), joined}}}, nil
}

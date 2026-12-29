package delivering

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codeFormat = "export.format"

// ExportInput says what to export and how.
type ExportInput struct {
	Format  string   `json:"format" required:"true" enum:"html,prototype,pdf,png,webp,jpeg,zip" doc:"html (one offline file per board), prototype (one file that plays), pdf, png, webp, jpeg or zip"`
	Targets []string `json:"targets" doc:"Frames, boards or pages; default everything on the canvas. For prototype: flows, frames or boards; default every flow"`
	Out     string   `json:"out" doc:"Project path: a folder, or the file for a single result (a .pdf joins several frames). Default exports/, never inside design/"`
	Scale   float64  `json:"scale" doc:"Picture pixels per CSS pixel for png, webp and jpeg (default 1)"`
	// Overwrite is the same word, with the same meaning, in handoff and import.
	Overwrite bool `json:"overwrite,omitempty" doc:"replace files that are already there; without it the export is refused"`
}

// Exported is one file written.
type Exported struct {
	Path  string `json:"path"`
	Bytes int    `json:"bytes"`
}

// ExportOutput lists what was written.
type ExportOutput struct {
	Files []Exported `json:"files"`
	Notes []string   `json:"notes,omitempty"`
}

// Text is the short form.
func (o ExportOutput) Text() string {
	var b strings.Builder
	for i, file := range o.Files {
		if i == 40 {
			fmt.Fprintf(&b, "... and %d more\n", len(o.Files)-i)
			break
		}
		fmt.Fprintf(&b, "%s (%d KB)\n", file.Path, (file.Bytes+1023)/1024)
	}
	for _, note := range o.Notes {
		fmt.Fprintf(&b, "note: %s\n", note)
	}
	return b.String()
}

// Content is a file that is about to be written.
type Content struct {
	name string
	data []byte
}

// defaultFolder is where exports go when no place is named.
const defaultFolder = "exports"

// Job is one export: what to write and how.
type Job struct {
	Frames []canvas.Frame
	In     ExportInput
}

// Produced are the files of an export before they are saved.
type Produced struct {
	Files []Content
	Notes []string
}

// producers make the files of each format.
var producers = map[string]func(*Service, context.Context, Job) (Produced, error){
	"html":          (*Service).html,
	formatPrototype: (*Service).prototypes,
	"pdf":           (*Service).pdf,
	"png":           (*Service).images,
	"webp":          (*Service).images,
	"jpeg":          (*Service).images,
	"zip":           (*Service).zip,
}

// Export writes frames as files of the project.
func (s *Service) Export(ctx context.Context, in ExportInput) (ExportOutput, error) {
	frames, err := s.framesOfExport(in)
	if err != nil {
		return ExportOutput{}, err
	}
	produce, ok := producers[in.Format]
	if !ok {
		return ExportOutput{}, fault.Newf(fault.Invalid, codeFormat, "there is no format %q", in.Format).
			WithFix("Use html, prototype, pdf, png, webp, jpeg or zip")
	}
	if in.Scale < 0 || in.Scale > 4 {
		return ExportOutput{}, fault.New(fault.Invalid, codeFormat, "scale must be between 0 and 4", "Send scale: 2")
	}
	if err := outside(in.Out); err != nil {
		return ExportOutput{}, err
	}
	produced, err := produce(s, ctx, Job{frames, in})
	if err != nil {
		return ExportOutput{}, err
	}
	return s.save(ctx, produced, in)
}

// framesOfExport are the frames to write. The targets of a prototype may be flows, which are not
// on the canvas, so they are resolved when it is made.
func (s *Service) framesOfExport(in ExportInput) ([]canvas.Frame, error) {
	if in.Format == formatPrototype {
		return nil, nil
	}
	return framesFor(s.deps.Workspace.Snapshot(), in.Targets)
}

// place says where a file goes: out itself when it is named for it, else inside out.
func place(out, name string) string {
	if strings.EqualFold(path.Ext(out), path.Ext(name)) {
		return out
	}
	return path.Join(cmp.Or(out, defaultFolder), name)
}

func (s *Service) save(ctx context.Context, produced Produced, in ExportInput) (ExportOutput, error) {
	files := make([]Content, len(produced.Files))
	for i, file := range produced.Files {
		at := path.Join(cmp.Or(in.Out, defaultFolder), file.name)
		if len(produced.Files) == 1 {
			at = place(in.Out, file.name)
		}
		files[i] = Content{at, file.data}
	}
	written, err := s.publish(ctx, files, in.Overwrite)
	return ExportOutput{Files: written, Notes: produced.Notes}, err
}

// images photographs each frame.
func (s *Service) images(ctx context.Context, job Job) (Produced, error) {
	format, scale := job.In.Format, cmp.Or(job.In.Scale, 1)
	files := make([]Content, len(job.Frames))
	extension := strings.Replace(format, "jpeg", "jpg", 1)
	failed := parallel(len(job.Frames), func(i int) error {
		view, err := s.openFrame(ctx, job.Frames[i], scale)
		if err != nil {
			return err
		}
		defer view.page.Close()
		data, err := view.screenshot(ctx, format, 1)
		if err != nil {
			return fmt.Errorf("photograph %s: %w", job.Frames[i].ID, err)
		}
		files[i] = Content{job.Frames[i].ID + "." + extension, data}
		return nil
	})
	return Produced{Files: files}, errors.Join(failed...)
}

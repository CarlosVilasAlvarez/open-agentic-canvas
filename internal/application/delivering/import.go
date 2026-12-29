package delivering

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const (
	defaultWidth     = 1280
	codeImportExists = "import.exists"
)

// ImportInput says what to bring in.
type ImportInput struct {
	From      string `json:"from" required:"true" doc:"An http or https page, or an HTML file or fragment of the project"`
	As        string `json:"as" doc:"Name of the new board"`
	Width     int    `json:"width" doc:"Width to load the page at (default 1280)"`
	Size      string `json:"size" doc:"Frame size, such as phone or 1280xauto"`
	Title     string `json:"title" doc:"Frame title"`
	Section   string `json:"section" doc:"Section of the canvas for the frame"`
	Page      string `json:"page" doc:"Page of the canvas for the frame"`
	Overwrite bool   `json:"overwrite,omitempty" doc:"replace boards of the same name; without it the import is refused"`
}

// ImportOutput says what came in.
type ImportOutput struct {
	Boards []string `json:"boards"`
	Assets int      `json:"assets,omitempty"`
	Notes  []string `json:"notes,omitempty"`
}

const listed = 30

// Text is the short form.
func (o ImportOutput) Text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "imported %s", strings.Join(o.Boards, ", "))
	if o.Assets > 0 {
		fmt.Fprintf(&b, ", %d asset(s)", o.Assets)
	}
	b.WriteByte('\n')
	for _, note := range o.Notes[:min(len(o.Notes), listed)] {
		fmt.Fprintf(&b, "note: %s\n", note)
	}
	return b.String()
}

func (in ImportInput) isAddress() bool { return strings.Contains(in.From, "://") }

// Import brings a web page or an HTML file into the design.
func (s *Service) Import(ctx context.Context, in ImportInput) (ImportOutput, error) {
	if in.From == "" {
		return ImportOutput{}, fault.New(fault.Invalid, codeImport, "from is missing",
			`Send {"from":"http://...","as":"name"} or {"from":"design.html","as":"name"}`)
	}
	return s.importPage(ctx, in)
}

func (in ImportInput) size() (frame string, width int, err error) {
	width = cmp.Or(in.Width, defaultWidth)
	frame = cmp.Or(in.Size, strconv.Itoa(width)+"xauto")
	parsed, err := canvas.ParseSize(frame)
	if err != nil {
		return "", 0, err
	}
	if in.Width == 0 {
		width = parsed.Width
	}
	return frame, width, nil
}

func (s *Service) checkName(in ImportInput) error {
	if !canvas.ValidName(in.As) {
		return fault.Newf(fault.Invalid, codeImport, "as=%q is not a board name", in.As).
			WithFix("Send as: lowercase letters, digits and -, such as %q", cmp.Or(nameSlug(path.Base(in.As)), "home"))
	}
	if in.isAddress() && !strings.HasPrefix(in.From, "http://") && !strings.HasPrefix(in.From, "https://") {
		return fault.Newf(fault.Invalid, codeImport, "%q is not http or https", in.From).
			WithFix("Send an http(s) address, or the path of a file of the project")
	}
	return nil
}

// replaceable refuses to import over a board that is there, unless told to.
func (s *Service) replaceable(in ImportInput, board string) error {
	if _, taken := s.deps.Workspace.Snapshot().File(workspace.Boards.Path(board)); !taken || in.Overwrite {
		return nil
	}
	return fault.Newf(fault.Conflict, codeImportExists, "there is already a board %q", board).
		WithFix(`Send another name, or "overwrite": true to replace it`)
}

// Imported is one board on its way into the design.
type Imported struct {
	// Size is the frame it gets, Text the file of the board.
	Size, Text, Title string
	Files             map[string][]byte
	Notes             []string
}

// importPage turns a web page or an HTML file into one board.
func (s *Service) importPage(ctx context.Context, in ImportInput) (ImportOutput, error) {
	if err := s.checkName(in); err != nil {
		return ImportOutput{}, err
	}
	if err := s.replaceable(in, in.As); err != nil {
		return ImportOutput{}, err
	}
	frame, width, err := in.size()
	if err != nil {
		return ImportOutput{}, err
	}
	from, err := s.origin(ctx, in)
	if err != nil {
		return ImportOutput{}, err
	}
	// A file that is a board already is taken as it is.
	if from.html != "" && isBoard(in.As, from.html) {
		return s.commitBoard(ctx, in, Imported{Size: frame, Text: from.html})
	}
	page, err := s.capture(ctx, from, width)
	if err != nil {
		return ImportOutput{}, err
	}
	brought := s.boardOf(ctx, Assets{service: s, from: from, board: in.As, files: map[string][]byte{}}, page)
	brought.Size = frame
	return s.commitBoard(ctx, in, brought)
}

// origin reads the file to import, when it is one.
func (s *Service) origin(ctx context.Context, in ImportInput) (Origin, error) {
	if in.isAddress() {
		return Origin{url: in.From}, nil
	}
	data, err := s.deps.Project.ReadProject(ctx, in.From)
	if err != nil {
		return Origin{}, fmt.Errorf("read %s: %w", in.From, err)
	}
	return Origin{file: in.From, html: string(data)}, nil
}

// boardOf writes the board of a captured page, with its files.
func (s *Service) boardOf(ctx context.Context, brought Assets, page *Captured) Imported {
	html, css := brought.resolve(ctx, page)
	for _, sheet := range slices.Backward(page.Imports) {
		css = importRule(sheet) + css
	}
	text := "<style>\n" + strings.ReplaceAll(css, "</style", `<\/style`) + "\n</style>\n" + html + "\n"
	return Imported{Text: text, Title: page.Title, Files: brought.files, Notes: brought.notes}
}

// isBoard tells whether a file already is a board as it is.
func isBoard(name, text string) bool {
	_, err := board.Parse(name, workspace.Boards.Path(name), text)
	return err == nil
}

func importRule(address string) string {
	return `@import url("` + strings.ReplaceAll(address, `"`, "%22") + `");` + "\n"
}

// commitBoard saves one imported board, its files and its frame.
func (s *Service) commitBoard(ctx context.Context, in ImportInput, brought Imported) (ImportOutput, error) {
	changes := []workspace.Change{{Path: workspace.Boards.Path(in.As), Data: []byte(brought.Text)}}
	for _, name := range slices.Sorted(maps.Keys(brought.Files)) {
		changes = append(changes, workspace.Change{Path: name, Data: brought.Files[name]})
	}
	in.Title = cmp.Or(in.Title, brought.Title)
	placed, err := s.newFrame(in, brought.Size)
	if err != nil {
		return ImportOutput{}, err
	}
	commit := workspace.Commit{Action: "import", Summary: "imported " + in.As, Changes: append(changes, placed...)}
	if _, err := s.deps.Workspace.Commit(ctx, commit); err != nil {
		return ImportOutput{}, fmt.Errorf("import %s: %w", in.As, err)
	}
	return ImportOutput{Boards: []string{in.As}, Assets: len(brought.Files), Notes: brought.Notes}, nil
}

// newFrame adds the frame of a board that has none.
func (s *Service) newFrame(in ImportInput, size string) ([]workspace.Change, error) {
	c, err := s.deps.Workspace.Snapshot().Canvas()
	if err != nil || len(c.FramesOf(in.As)) > 0 {
		return nil, err
	}
	next := c.Clone()
	change := canvas.Change{Op: "add-frame", Board: in.As, Size: &size, Section: in.Section, Page: in.Page}
	if in.Title != "" {
		change.Title = &in.Title
	}
	if _, err := next.Apply([]canvas.Change{change}); err != nil {
		return nil, err
	}
	return []workspace.Change{{Path: workspace.CanvasFile, Data: next.Encode()}}, nil
}

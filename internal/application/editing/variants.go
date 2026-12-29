package editing

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

const codeVariants = "variants.input"

const letters = "abcdefghijklmnopqrstuvwxyz"

// copied is the name of a variant: that of its board, which may have been renamed since, and a letter.
var copied = regexp.MustCompile(`-[a-z]$`)

// VariantsInput makes variants of a board, or ends the choice between them.
type VariantsInput struct {
	Target string   `json:"target,omitempty" doc:"board to try in other ways, such as cart"`
	Labels []string `json:"labels,omitempty" doc:"what sets each new variant apart, in a word or two: one copy of the board is made for each"`
	Keep   string   `json:"keep,omitempty" doc:"the variant that wins, such as cart-b: it becomes the board, and the others are deleted"`
}

// VariantsOutput says which boards there are now.
type VariantsOutput = Output

// Variants puts copies of a board next to it for the person to choose, or keeps the chosen one.
func (s *Service) Variants(ctx context.Context, in VariantsInput) (VariantsOutput, error) {
	switch {
	case in.Keep != "" && len(in.Labels) == 0:
		return s.keepVariant(ctx, in.kept())
	case in.Keep == "" && in.Target != "" && len(in.Labels) > 0:
		return s.makeVariants(ctx, in)
	}
	return Output{}, fault.New(fault.Invalid, codeVariants, "send target and labels to make variants, or keep to end the choice",
		`Send {"target":"cart","labels":["Calm","Bold"]}, or {"keep":"cart-b"}`)
}

// kept is the full name of the variant that wins: next to its board, the letter alone is enough.
func (in VariantsInput) kept() string {
	if in.Target == "" || strings.HasPrefix(in.Keep, in.Target) {
		return in.Keep
	}
	return in.Target + "-" + strings.ToLower(in.Keep)
}

func boardToVary(s *workspace.Snapshot, sent string) (string, error) {
	found, err := copyable(s, sent)
	if err == nil && found.Kind != workspace.Boards {
		err = fault.Newf(fault.Invalid, codeVariants, "%s is not a board", sent).WithFix("Use copy for components and flows")
	}
	return found.Name, err
}

func (s *Service) makeVariants(ctx context.Context, in VariantsInput) (Output, error) {
	snapshot := s.workspace.Snapshot()
	board, err := boardToVary(snapshot, in.Target)
	if err != nil {
		return Output{}, err
	}
	current, err := snapshot.Canvas()
	if err != nil {
		return Output{}, err
	}
	b := newBatch(snapshot)
	changes, err := offer(b, current, board, in.Labels)
	if err != nil {
		return Output{}, err
	}
	applied, err := b.arrange(current.Clone(), changes...)
	if err != nil {
		return Output{}, err
	}
	out, err := s.commit(ctx, "variants", count(len(in.Labels), "variant")+" of "+board, b.changes())
	out.Frames = applied.Added
	out.Notes = append(out.Notes, "edit each one, then show "+board+canvas.VariantsSuffix+". What the person chooses arrives in notes")
	return out, err
}

// offer lists the changes of the canvas that show a board and its new copies side by side.
func offer(b *batch, c *canvas.Canvas, board string, labels []string) ([]canvas.Change, error) {
	section, choose := board+canvas.VariantsSuffix, true
	like := canvas.Frame{Size: defaultSize}
	if frames := c.FramesOf(board); len(frames) > 0 {
		like = frames[0]
	}
	frame := func(id, board, title string) canvas.Change {
		return canvas.Change{Op: "add-frame", ID: id, Board: board, Title: &title, Section: section, Size: &like.Size, State: like.State, Theme: &like.Theme}
	}
	var changes []canvas.Change
	used := 1
	if there := sectionWith(c, section); there != nil {
		used = max(1, len(there.Frames))
	} else {
		title := "Variants of " + cmp.Or(like.Title, board)
		changes = append(changes,
			canvas.Change{Op: "add-section", ID: section, Title: &title, Choose: &choose, After: sectionOf(c, like.ID)},
			frame(board+"-a", board, "A · As it was"))
	}
	for _, label := range labels {
		letter, err := nextLetter(b, board, &used)
		if err != nil {
			return nil, err
		}
		name := board + "-" + letter
		b.put(workspace.Boards.Path(name), b.text(workspace.Boards.Path(board)))
		changes = append(changes, frame(name, name, strings.ToUpper(letter)+" · "+label))
	}
	return changes, nil
}

// nextLetter is the first one, after those used, whose board does not exist.
func nextLetter(b *batch, board string, used *int) (string, error) {
	for ; *used < len(letters); *used++ {
		letter := letters[*used : *used+1]
		if !b.has(workspace.Boards.Path(board + "-" + letter)) {
			return letter, nil
		}
	}
	return "", fault.Newf(fault.Conflict, codeVariants, "%s has too many variants", board).WithFix("Keep or delete some first")
}

func sectionWith(c *canvas.Canvas, id string) *canvas.Section {
	for _, page := range c.Pages {
		for i := range page.Sections {
			if page.Sections[i].ID == id {
				return &page.Sections[i]
			}
		}
	}
	return nil
}

// arrange applies changes to the canvas and puts it in the batch.
func (b *batch) arrange(c *canvas.Canvas, changes ...canvas.Change) (canvas.Result, error) {
	applied, err := c.Apply(changes)
	if err == nil {
		b.put(workspace.CanvasFile, string(c.Encode()))
	}
	return applied, err
}

// choice is a board, the section that shows its variants and the one that wins.
type choice struct {
	board, winner string
	section       canvas.Section
}

// choiceOf finds what a variant, given by its frame or its board, is a variant of.
func choiceOf(c *canvas.Canvas, chosen string) (choice, error) {
	for _, page := range c.Pages {
		for _, section := range page.Sections {
			board, ok := strings.CutSuffix(section.ID, canvas.VariantsSuffix)
			at := slices.IndexFunc(section.Frames, func(f canvas.Frame) bool {
				return f.ID == chosen || f.Board == chosen && chosen != board
			})
			if ok && at >= 0 {
				return choice{board, section.Frames[at].Board, section}, nil
			}
		}
	}
	return choice{}, fault.Newf(fault.NotFound, codeVariants, "%s is not one of the variants of a board", chosen).
		WithFix("status lists the sections that end in %s, with their frames", canvas.VariantsSuffix)
}

// copies are the boards that were made to choose from. Another one may be shown among them, and stays.
func (c choice) copies() []string {
	var names []string
	for _, frame := range c.section.Frames {
		if frame.Board != c.board && copied.MatchString(frame.Board) && !slices.Contains(names, frame.Board) {
			names = append(names, frame.Board)
		}
	}
	return names
}

// keepVariant gives the board the content of the chosen variant, under the name that flows and
// links already use, and takes the others away.
func (s *Service) keepVariant(ctx context.Context, chosen string) (Output, error) {
	snapshot := s.workspace.Snapshot()
	current, err := snapshot.Canvas()
	if err != nil {
		return Output{}, err
	}
	made, err := choiceOf(current, chosen)
	if err != nil {
		return Output{}, err
	}
	d := &deletion{batch: newBatch(snapshot)}
	if !d.has(workspace.Boards.Path(made.board)) {
		return Output{}, fault.Newf(fault.NotFound, codeVariants, "there is no board %s for %s to become", made.board, chosen).
			WithFix("Move its frame to another section with canvas, and delete the boards that lose")
	}
	d.put(workspace.Boards.Path(made.board), d.text(workspace.Boards.Path(made.winner)))
	next := current.Clone()
	for _, name := range made.copies() {
		if err := d.take(name); err != nil {
			return Output{}, err
		}
		d.frames = append(d.frames, next.RemoveBoard(name)...)
	}
	gone, err := d.arrange(next, canvas.Change{Op: "remove-section", ID: made.section.ID})
	if err != nil {
		return Output{}, err
	}
	dangling := append(d.danglingLinks(), d.danglingFlows()...)
	out, err := s.commit(ctx, "variants", "kept "+chosen+" as "+made.board, d.changes())
	out.RemovedFrames = append(d.frames, gone.Removed...)
	out.Problems = append(out.Problems, dangling...)
	return out, err
}

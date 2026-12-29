package editing

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/jsonfile"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/markup"
)

const (
	codeDelete = "delete.target"
	codeInUse  = "component.in_use"

	codeDanglingFlow = "flow.dangling"
	codeDanglingLink = "board.dangling_link"
)

// DeleteInput deletes files.
type DeleteInput struct {
	Targets []string `json:"targets" required:"true" doc:"boards (cart), components (c-button) or paths; a board's frames go with it"`
	Force   bool     `json:"force,omitempty" doc:"delete a component that is still used"`
}

// DeleteOutput lists what was deleted and what now leads nowhere.
type DeleteOutput = Output

// deletion is what a delete takes away.
type deletion struct {
	*batch
	gone []target.Target
	// frames are the ids of the frames that went with their boards.
	frames []string
}

// names lists the deleted files of a family.
func (d *deletion) names(kind workspace.Kind) []string {
	var names []string
	for _, found := range d.gone {
		if found.Kind == kind {
			names = append(names, found.Name)
		}
	}
	return names
}

// Delete deletes files, and the frames of a board.
func (s *Service) Delete(ctx context.Context, in DeleteInput) (DeleteOutput, error) {
	if len(in.Targets) == 0 {
		return Output{}, fault.New(fault.Invalid, codeDelete, "there is nothing to delete", `Send {"targets":["cart"]}`)
	}
	d := &deletion{batch: newBatch(s.workspace.Snapshot())}
	for _, sent := range in.Targets {
		if err := d.take(sent); err != nil {
			return Output{}, err
		}
	}
	if !in.Force {
		if err := d.inUse(); err != nil {
			return Output{}, err
		}
	}
	if err := d.clearCanvas(); err != nil {
		return Output{}, err
	}
	dangling := append(d.danglingLinks(), d.danglingFlows()...)
	out, err := s.commit(ctx, "delete", strings.Join(in.Targets, ", "), d.changes())
	out.RemovedFrames = d.frames
	out.Problems = append(out.Problems, dangling...)
	return out, err
}

func (d *deletion) take(sent string) error {
	found, err := target.Resolve(d.snapshot, sent)
	if err != nil {
		return err
	}
	if err := deletable(sent, found); err != nil {
		return err
	}
	if !d.has(found.Path) {
		return fault.Newf(fault.NotFound, "file.missing", "there is no file %s", found.Path)
	}
	d.remove(found.Path)
	d.gone = append(d.gone, found)
	return nil
}

// deletable refuses targets that are not a file of their own.
func deletable(sent string, found target.Target) error {
	refuse := func(message, fix string) error { return fault.New(fault.Invalid, codeDelete, message, fix) }
	switch {
	case found.Element != "":
		return refuse(sent+" is an element", `Use edit with {"at":"`+found.Element+`","remove":true}`)
	case found.Path == workspace.CanvasFile:
		return refuse("the canvas cannot be deleted", "Use canvas to remove frames, or restore")
	case found.Frame != nil && sent != found.Name && sent != found.Path:
		return refuse(sent+" is a frame of the board "+found.Name,
			`Use canvas with {"op":"remove-frame","id":"`+sent+`"}, or delete `+found.Name)
	}
	return nil
}

// inUse refuses to delete a component that stays in use.
func (d *deletion) inUse() error {
	for _, name := range d.names(workspace.Components) {
		if users := d.users("c-" + name); len(users) > 0 {
			return fault.Newf(fault.Conflict, codeInUse, "c-%s is still used in %s", name, strings.Join(users, ", ")).
				WithFix(`Remove those uses, delete those files too, or send "force": true`)
		}
	}
	return nil
}

// users lists the files that stay and have an instance of the tag.
func (d *deletion) users(tag string) []string {
	return slices.DeleteFunc(d.sources(), func(path string) bool { return !uses(path, d.text(path), tag) })
}

func uses(path, text, tag string) bool {
	doc, err := markup.Parse(path, text)
	if err != nil {
		return false
	}
	for node := range doc.Elements() {
		if node.Tag == tag {
			return true
		}
	}
	return false
}

// clearCanvas removes the frames of the deleted boards.
func (d *deletion) clearCanvas() error {
	boards := d.names(workspace.Boards)
	if len(boards) == 0 {
		return nil
	}
	current, err := d.snapshot.Canvas()
	if err != nil {
		return err
	}
	next := current.Clone()
	for _, board := range boards {
		d.frames = append(d.frames, next.RemoveBoard(board)...)
	}
	if len(d.frames) > 0 {
		d.put(workspace.CanvasFile, string(next.Encode()))
	}
	return nil
}

func (d *deletion) danglingLinks() []workspace.Problem {
	var problems []workspace.Problem
	for _, path := range d.sources() {
		for _, board := range d.names(workspace.Boards) {
			if len(renamed(d.text(path), "", linkPatterns(board)...)) > 0 {
				problems = append(problems, workspace.Problem{Path: path, Code: codeDanglingLink,
					Message: path + " still goes to " + board, Fix: "Point the link to another board, or undo"})
			}
		}
	}
	return problems
}

func (d *deletion) danglingFlows() []workspace.Problem {
	// A flow can name a deleted board or one of the frames it had.
	gone := map[string]bool{}
	for _, name := range slices.Concat(d.names(workspace.Boards), d.frames) {
		gone[name] = true
	}
	var problems []workspace.Problem
	for _, path := range d.snapshot.Paths(flowsDir) {
		if !d.has(path) {
			continue
		}
		decoded, err := jsonfile.Decode([]byte(d.text(path)))
		flow, ok := decoded.(*jsonfile.Object)
		if err != nil || !ok {
			continue
		}
		where := lostSteps(flow, gone)
		if len(where) > 0 {
			problems = append(problems, workspace.Problem{Path: path, Code: codeDanglingFlow,
				Message: path + " still uses what was deleted in " + strings.Join(where, ", "),
				Fix:     "Edit the flow or delete it"})
		}
	}
	return problems
}

// lostSteps says which parts of a flow name something that is gone.
func lostSteps(flow *jsonfile.Object, gone map[string]bool) []string {
	var where []string
	if gone[field(flow, "start")] {
		where = append(where, "start")
	}
	for i, step := range steps(flow) {
		if slices.ContainsFunc([]string{"go", "expect"}, func(key string) bool { return gone[field(step, key)] }) {
			where = append(where, "step "+strconv.Itoa(i+1))
		}
	}
	return where
}

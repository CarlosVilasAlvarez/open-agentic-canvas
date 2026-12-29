// Package trial says where else to look at a design: people open it at widths and in states that no
// frame of the canvas shows.
package trial

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/board"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// Trial is a board in one state, to look at in every width of its reach.
type Trial struct {
	Frame canvas.Frame
	Reach Reach
	// Unseen names the state when no frame shows it.
	Unseen string
}

// Plan lists the trials of the boards that some frames show: each state of those frames once and,
// unless a single frame was asked for, the states that the board declares and no frame shows.
func Plan(now *workspace.Snapshot, frames []canvas.Frame, isOneFrame bool) []Trial {
	var plan []Trial
	for _, asked := range byBoard(frames) {
		all := onCanvas(now, asked)
		reach := reachOf(all)
		plan = append(plan, shown(asked, reach)...)
		if isOneFrame {
			continue
		}
		for _, state := range unseen(now, all) {
			frame := all[0]
			frame.State = state
			plan = append(plan, Trial{Frame: frame, Reach: reach, Unseen: nameOf(state)})
		}
	}
	return plan
}

// byBoard groups the frames by the board they show, in the order they come.
func byBoard(frames []canvas.Frame) [][]canvas.Frame {
	var groups [][]canvas.Frame
	at := map[string]int{}
	for _, frame := range frames {
		i, known := at[frame.Board]
		if !known {
			i = len(groups)
			at[frame.Board] = i
			groups = append(groups, nil)
		}
		groups[i] = append(groups[i], frame)
	}
	return groups
}

// onCanvas are all the frames of the board that some frames show.
func onCanvas(now *workspace.Snapshot, asked []canvas.Frame) []canvas.Frame {
	c, err := now.Canvas()
	if err != nil {
		return asked // Told as a file problem.
	}
	if all := c.FramesOf(asked[0].Board); len(all) > 0 {
		return all
	}
	return asked
}

// shown are the states of the frames. A picture or a sheet of paper has nothing more to show.
func shown(frames []canvas.Frame, reach Reach) []Trial {
	if reach.IsFixed() {
		return nil
	}
	var list []Trial
	seen := map[string]bool{}
	for _, frame := range frames {
		if name := nameOf(frame.State); !seen[name] {
			seen[name] = true
			list = append(list, Trial{Frame: frame, Reach: reach})
		}
	}
	return list
}

// unseen are the states that the board of the frames declares and none of them shows.
func unseen(now *workspace.Snapshot, frames []canvas.Frame) []map[string]any {
	b, err := now.Board(frames[0].Board)
	if err != nil {
		return nil // Told by its frames.
	}
	app, _ := now.App() // An app.json that cannot be read is told as a file problem.
	var states []map[string]any
	for _, set := range b.Settings(app) {
		if !slices.ContainsFunc(frames, func(f canvas.Frame) bool { return b.Shows(f.State, app, set) }) {
			states = append(states, map[string]any{set.Name: set.Value})
		}
	}
	return states
}

// nameOf writes a state the way a person says it: status = "error".
func nameOf(state map[string]any) string {
	var parts []string
	for name, value := range state {
		data, _ := json.Marshal(value) // It was read from JSON.
		parts = append(parts, name+" = "+string(data))
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

// Name is how the report calls what is tried.
func (t Trial) Name() string { return t.Frame.Board + " with " + t.Unseen }

// Owner is whose problems these are: the frame that shows them, or the board when none does.
func (t Trial) Owner() string {
	if t.Unseen != "" {
		return t.Frame.Board
	}
	return t.Frame.ID
}

// Place identifies where in the board a problem is, in whatever frame it shows.
func Place(rule, address string) string { return rule + "\x00" + board.Bare(address) }

// Package trial says where else to look at a design: people open it at widths and in states that no
// frame of the canvas shows.
package trial

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/workspace"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/board"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/canvas"
)

type Trial struct {
	Frame canvas.Frame
	Reach Reach
	// Unseen names the state when no frame shows it.
	Unseen string
}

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

// A picture or a sheet of paper has nothing more to show.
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

func nameOf(state map[string]any) string {
	var parts []string
	for name, value := range state {
		data, _ := json.Marshal(value) // It was read from JSON.
		parts = append(parts, name+" = "+string(data))
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

func (t Trial) Name() string { return t.Frame.Board + " with " + t.Unseen }

func (t Trial) Owner() string {
	if t.Unseen != "" {
		return t.Frame.Board
	}
	return t.Frame.ID
}

func Place(rule, address string) string { return rule + "\x00" + board.Bare(address) }

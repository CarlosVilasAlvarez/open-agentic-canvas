package rendering

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/canvas"
)

// refusedStates says which of the frames set state that their board does not take.
func refusedStates(now *workspace.Snapshot, frames []canvas.Frame) []Finding {
	// An app.json that cannot be read is told as a file problem.
	app, _ := now.App()
	var found []Finding
	for _, frame := range frames {
		b, err := now.Board(frame.Board)
		if err != nil {
			continue // Told by the frame.
		}
		for _, refused := range b.Refused(frame.State, app) {
			found = append(found, Finding{
				Rule: "frame-state", Severity: SeverityError, File: workspace.CanvasFile,
				Message: "frame " + frame.ID + ": " + refused.Message, Fix: refused.Fix,
			})
		}
	}
	return found
}

var (
	quoted = regexp.MustCompile(`'[^']*'|"[^"]*"`)
	// sharedRead is a use of a value of the state that boards share.
	sharedRead = regexp.MustCompile(`(?:^|[^\w.$])app\.([A-Za-z_]\w*)`)
	// repeatsApp is a repeat that gives the name app a meaning of its own.
	repeatsApp = regexp.MustCompile(`(?:^|,)\s*app\s*(?:,[^,]*)?\sin\s`)
)

// undeclaredShared reports the values of app that expressions read and app.json does not declare.
func undeclaredShared(now *workspace.Snapshot, sheets []sheet) []Finding {
	app, err := now.App()
	if err != nil {
		return nil // Told as a file problem.
	}
	var found []Finding
	for _, s := range sheets {
		for _, name := range slices.Sorted(maps.Keys(s.sharedReads())) {
			if _, declared := app[name]; declared {
				continue
			}
			found = append(found, Finding{
				Rule: "unknown-state", Severity: SeverityError, File: s.path,
				Message: fmt.Sprintf("app.%s is used and app.json does not declare it", name),
				Fix:     "Declare " + name + " in app.json, or use a state of the board",
			})
		}
	}
	return found
}

func (s sheet) sharedReads() map[string]bool {
	var expressionsOfSheet string
	for _, node := range s.elements {
		if each, ok := node.Attr("data-each"); ok && repeatsApp.MatchString(each) {
			return nil
		}
		expressionsOfSheet += expressions(node) + "\n"
	}
	if s.board != nil {
		expressionsOfSheet += computed(s.board.State)
	}
	read := map[string]bool{}
	for _, m := range sharedRead.FindAllStringSubmatch(quoted.ReplaceAllString(expressionsOfSheet, "''"), -1) {
		read[m[1]] = true
	}
	return read
}

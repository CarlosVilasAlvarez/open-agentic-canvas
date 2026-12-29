package reading

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace/target"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
)

// ReadInput says what to read.
type ReadInput struct {
	Target string `json:"target" required:"true" doc:"File or element: cart, cart/pay, c-button, tokens.json, flows/buy.json"`
}

// ReadOutput is a source and where it is.
type ReadOutput struct {
	Path string `json:"path"`
	// Hash identifies the content of the whole file.
	Hash   string `json:"hash,omitempty"`
	From   int    `json:"from"`
	To     int    `json:"to"`
	Source string `json:"source"`
}

// Text is exactly the source.
func (o ReadOutput) Text() string { return o.Source }

// Read returns the source of a file or of one element.
func (s *Service) Read(ctx context.Context, in ReadInput) (ReadOutput, error) {
	now := s.deps.Workspace.Snapshot()
	found, err := target.Resolve(now, in.Target)
	if err != nil {
		return ReadOutput{}, err
	}
	if found.Element != "" {
		return element(now, found)
	}
	// Assets are not in memory, and the files with a fixed place read as empty before they exist.
	read, _, err := s.deps.Workspace.ReadFile(ctx, found.Path)
	if err != nil {
		return ReadOutput{}, fmt.Errorf("read %s: %w", found.Path, err)
	}
	if !utf8.Valid(read.Data) {
		return ReadOutput{}, fault.Newf(fault.Invalid, "read.binary", "%s is not text (%d bytes)", found.Path, len(read.Data)).
			WithFix("Use it from a board by its path")
	}
	text := string(read.Data)
	return ReadOutput{Path: found.Path, Hash: read.Hash, From: 1, To: lastLine(text), Source: text}, nil
}

func lastLine(text string) int {
	line := 1
	for i, c := range text {
		if c == '\n' && i < len(text)-1 {
			line++
		}
	}
	return line
}

func element(now *workspace.Snapshot, found target.Target) (ReadOutput, error) {
	doc, node, err := found.Node(now)
	if err != nil {
		return ReadOutput{}, err
	}
	from, _ := doc.Position(node.Start)
	to, _ := doc.Position(node.End - 1)
	file, _ := now.File(found.Path)
	return ReadOutput{Path: found.Path, Hash: file.Hash, From: from, To: to, Source: doc.Source[node.Start:node.End]}, nil
}

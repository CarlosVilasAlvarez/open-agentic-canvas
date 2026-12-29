// Package guide holds what an agent reads to use the tool well.
package guide

import (
	"context"
	"embed"
	"io/fs"
	"strings"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/domain/fault"
	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/infrastructure/operations"
)

//go:embed *.md
var files embed.FS

type Input struct {
	Topic string `json:"topic" doc:"start (default), format, design, prototypes, review or handoff" enum:"start,format,design,prototypes,review,handoff"`
}

type Output struct {
	Topic string `json:"topic"`
	Guide string `json:"guide"`
}

func (o Output) Text() string { return o.Guide }

func Topics() []string {
	entries, _ := fs.Glob(files, "*.md")
	topics := make([]string, len(entries))
	for i, name := range entries {
		topics[i] = strings.TrimSuffix(name, ".md")
	}
	return topics
}

func Read(_ context.Context, in Input) (Output, error) {
	if in.Topic == "" {
		in.Topic = "start"
	}
	data, err := files.ReadFile(in.Topic + ".md")
	if err != nil {
		return Output{}, fault.Newf(fault.NotFound, "guide.missing", "there is no guide %q", in.Topic).
			WithFix("Read one of: %s", strings.Join(Topics(), ", "))
	}
	return Output{Topic: in.Topic, Guide: string(data)}, nil
}

func Operation() operations.Operation {
	return operations.Define(operations.Operation{
		Name: "guide", Summary: "How to work here: start, format, design, prototypes, review, handoff",
		Positional: []string{"topic"}, Example: `{"topic":"format"}`,
		Details: "Read start first, and format before writing a board.",
	}, Read)
}

// Package operations is the registry of what an agent can do. Each operation is defined once here
// and is reachable through HTTP, the command line and MCP with the same input and output.
package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
)

// Operation is one thing an agent can do.
type Operation struct {
	Name, Summary, Details string
	// Writes is false for operations that only read, which may also be called with GET.
	Writes bool
	// Edits says that it changes the design, so it waits its turn behind a Gate.
	Edits bool
	// Positional names the fields the command line takes without a flag, in order.
	Positional []string
	Example    string

	input reflect.Type
	run   func(ctx context.Context, raw json.RawMessage) (Result, error)
}

// Define binds the description of an operation to the function that does it. In is a struct whose
// tags (json, doc, required, enum) make its schema.
func Define[In, Out any](meta Operation, run func(ctx context.Context, in In) (Out, error)) Operation {
	meta.input = reflect.TypeFor[In]()
	meta.run = func(ctx context.Context, raw json.RawMessage) (Result, error) {
		var in In
		if err := decode(raw, &in); err != nil {
			return Result{}, err
		}
		out, err := run(ctx, in)
		if err != nil {
			return Result{}, err
		}
		return resultOf(&out), nil
	}
	return meta
}

// Run decodes the input, strictly, and does the operation.
func (o Operation) Run(ctx context.Context, raw json.RawMessage) (Result, error) {
	return o.run(ctx, raw)
}

// Schema is the JSON Schema of the input.
func (o Operation) Schema() map[string]any { return schemaOf(o.input) }

// Registry holds the operations in the order they were given.
type Registry struct{ operations []Operation }

// NewRegistry lists operations.
func NewRegistry(ops ...Operation) *Registry { return &Registry{operations: ops} }

// Gate lets one change of the design happen at a time: it returns the context to make it with and
// what gives the turn away.
type Gate func(ctx context.Context) (context.Context, func(), error)

// Guard returns the registry with every operation that changes the design behind the gate.
func (r *Registry) Guard(enter Gate) *Registry {
	guarded := r.All()
	for i := range guarded {
		if guarded[i].Edits {
			guarded[i].run = behind(enter, guarded[i].run)
		}
	}
	return NewRegistry(guarded...)
}

type running = func(ctx context.Context, raw json.RawMessage) (Result, error)

func behind(enter Gate, run running) running {
	return func(ctx context.Context, raw json.RawMessage) (Result, error) {
		ctx, done, err := enter(ctx)
		if err != nil {
			return Result{}, err
		}
		defer done()
		return run(ctx, raw)
	}
}

// All returns every operation in order.
func (r *Registry) All() []Operation { return slices.Clone(r.operations) }

// Names lists the operations in order.
func (r *Registry) Names() []string {
	names := make([]string, len(r.operations))
	for i, o := range r.operations {
		names[i] = o.Name
	}
	return names
}

// Get finds an operation.
func (r *Registry) Get(name string) (Operation, bool) {
	for _, o := range r.operations {
		if o.Name == name {
			return o, true
		}
	}
	return Operation{}, false
}

type texter interface{ Text() string }

type pictured interface{ Pictures() []ports.Picture }

// Result is what an operation returned.
type Result struct{ Value any }

// resultOf keeps the pointer when only the pointer has the optional methods.
func resultOf[Out any](out *Out) Result {
	var value any = *out
	_, text := value.(texter)
	_, pictures := value.(pictured)
	if text || pictures {
		return Result{Value: value}
	}
	return Result{Value: out}
}

// Text is the compact form for an agent: the output's own, else indented JSON.
func (r Result) Text() string {
	if t, ok := r.Value.(texter); ok {
		return t.Text()
	}
	data, err := json.MarshalIndent(r.Value, "", "  ")
	if err != nil {
		return fmt.Sprintf("unreadable result: %v", err)
	}
	return string(data)
}

// Pictures returns the images of the result.
func (r Result) Pictures() []ports.Picture {
	if p, ok := r.Value.(pictured); ok {
		return p.Pictures()
	}
	return nil
}

// Package operations defines each thing an agent can do once, for HTTP, the command line and MCP.
package operations

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"

	"github.com/carlosvilasalvarez/open-agentic-canvas/internal/application/ports"
)

type Operation struct {
	Name, Summary, Details string
	// Operations that do not write may also be called with GET.
	Writes bool
	// Edits change the design, so they wait their turn behind a Gate.
	Edits      bool
	Positional []string
	Example    string

	input reflect.Type
	run   func(ctx context.Context, raw json.RawMessage) (Result, error)
}

// In must be a struct; its json, doc, required and enum tags make the schema.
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

func (o Operation) Run(ctx context.Context, raw json.RawMessage) (Result, error) {
	return o.run(ctx, raw)
}

func (o Operation) Schema() map[string]any { return schemaOf(o.input) }

type Registry struct{ operations []Operation }

func NewRegistry(ops ...Operation) *Registry { return &Registry{operations: ops} }

// Gate takes the one turn to change the design: it returns the context to use and what releases it.
type Gate func(ctx context.Context) (context.Context, func(), error)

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

func (r *Registry) All() []Operation { return slices.Clone(r.operations) }

func (r *Registry) Names() []string {
	names := make([]string, len(r.operations))
	for i, o := range r.operations {
		names[i] = o.Name
	}
	return names
}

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

type Result struct{ Value any }

// Keeps the pointer when only the pointer has the optional methods.
func resultOf[Out any](out *Out) Result {
	var value any = *out
	_, text := value.(texter)
	_, pictures := value.(pictured)
	if text || pictures {
		return Result{Value: value}
	}
	return Result{Value: out}
}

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

func (r Result) Pictures() []ports.Picture {
	if p, ok := r.Value.(pictured); ok {
		return p.Pictures()
	}
	return nil
}

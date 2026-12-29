package testdoubles

import (
	"context"
	"encoding/json"
	"slices"
	"sync"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/ports"
)

// Browser opens pages that answer what the test says, and records what is asked of them.
type Browser struct {
	// Answer gives the value of an expression; nil answers nothing to all.
	Answer func(spec ports.PageSpec, expression string) (any, error)
	// Errors are the problems every page reports.
	Errors []string
	// Failure makes Open fail.
	Failure error

	mutex       sync.Mutex
	specs       []ports.PageSpec
	expressions []string
	shots       []ports.Shot
	open        int
}

// Open implements ports.Browser.
func (b *Browser) Open(_ context.Context, spec ports.PageSpec) (ports.Page, error) {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	if b.Failure != nil {
		return nil, b.Failure
	}
	b.specs = append(b.specs, spec)
	b.open++
	return &page{browser: b, spec: spec}, nil
}

// Specs lists the pages that were asked for.
func (b *Browser) Specs() []ports.PageSpec {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return slices.Clone(b.specs)
}

// Expressions lists what was evaluated, in order.
func (b *Browser) Expressions() []string {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return slices.Clone(b.expressions)
}

// Shots lists the pictures that were taken.
func (b *Browser) Shots() []ports.Shot {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return slices.Clone(b.shots)
}

// OpenPages counts the pages not closed yet.
func (b *Browser) OpenPages() int {
	b.mutex.Lock()
	defer b.mutex.Unlock()
	return b.open
}

type page struct {
	browser *Browser
	spec    ports.PageSpec
}

// Evaluate implements ports.Page.
func (p *page) Evaluate(_ context.Context, expression string, result any) error {
	b := p.browser
	b.mutex.Lock()
	b.expressions = append(b.expressions, expression)
	answer := b.Answer
	b.mutex.Unlock()
	if answer == nil {
		return nil
	}
	value, err := answer(p.spec, expression)
	if err != nil || result == nil || value == nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, result)
}

// Resize implements ports.Page.
func (p *page) Resize(_ context.Context, width, height int) error {
	p.spec.Width, p.spec.Height = width, height
	return nil
}

// Screenshot implements ports.Page.
func (p *page) Screenshot(_ context.Context, shot ports.Shot) ([]byte, error) {
	p.browser.mutex.Lock()
	defer p.browser.mutex.Unlock()
	p.browser.shots = append(p.browser.shots, shot)
	return []byte("picture"), nil
}

// PDF implements ports.Page.
func (p *page) PDF(context.Context) ([]byte, error) { return []byte("pdf"), nil }

// Problems implements ports.Page.
func (p *page) Problems() []string { return p.browser.Errors }

// Close implements ports.Page.
func (p *page) Close() {
	p.browser.mutex.Lock()
	defer p.browser.mutex.Unlock()
	p.browser.open--
}

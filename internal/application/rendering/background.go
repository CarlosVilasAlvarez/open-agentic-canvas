package rendering

import (
	"context"
	"errors"
	"fmt"
	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/fault"
	"slices"
	"sync"
	"time"

	"github.com/nemetoncollective/open-agentic-canvas/internal/application/workspace"
)

// quietTime is how long nobody must have asked for anything before pictures are prepared.
const quietTime = 500 * time.Millisecond

// pending is the frames with work left in the background, the latest changes on top.
type pending struct {
	mutex sync.Mutex
	stack []string
	wake  chan struct{}
}

func newPending() *pending { return &pending{wake: make(chan struct{}, 1)} }

func (p *pending) push(frames []string) {
	p.mutex.Lock()
	p.stack = append(slices.DeleteFunc(p.stack, func(id string) bool { return slices.Contains(frames, id) }), frames...)
	p.mutex.Unlock()
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *pending) pop() (string, bool) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if len(p.stack) == 0 {
		return "", false
	}
	id := p.stack[len(p.stack)-1]
	p.stack = p.stack[:len(p.stack)-1]
	return id, true
}

// each does the work of every frame, as they come, until the context ends.
func (p *pending) each(ctx context.Context, work func(ctx context.Context, frameID string)) {
	for ctx.Err() == nil {
		if id, ok := p.pop(); ok {
			work(ctx, id)
			continue
		}
		select {
		case <-ctx.Done():
		case <-p.wake:
		}
	}
}

// demand knows whether someone is waiting for the browser.
type demand struct {
	mutex  sync.Mutex
	active int
	last   time.Time
}

// begin counts one who waits, until the returned function is called.
func (d *demand) begin() (end func()) {
	d.count(1)
	return func() { d.count(-1) }
}

func (d *demand) count(by int) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.active += by
	d.last = time.Now()
}

// wait is how long it is too early for work that nobody waits for.
func (d *demand) wait() time.Duration {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	if d.active > 0 {
		return quietTime
	}
	return quietTime - time.Since(d.last)
}

// Follow measures the frames that grow with their content, after every change and newest first,
// until the context ends. A frame that cannot be measured stays unknown: check says why. Once
// someone watches the canvas, it also has the picture of every frame ready before it is looked at.
func (s *Service) Follow(ctx context.Context) {
	cancel := s.deps.Workspace.Subscribe(func(event workspace.Event) {
		s.unmeasured.push(s.framesWhere(event.After, s.growsUnmeasured))
		s.unprepared.push(s.framesWhere(event.After, s.wantsPicture))
	})
	defer cancel()
	s.unmeasured.push(s.framesWhere(s.deps.Workspace.Snapshot(), s.growsUnmeasured))
	var loops sync.WaitGroup
	loops.Go(func() { s.unprepared.each(ctx, s.prepare) })
	s.unmeasured.each(ctx, s.measureHeight)
	loops.Wait()
}

// Watch says that someone is looking at the canvas.
func (s *Service) Watch() {
	if !s.watched.Swap(true) {
		s.unprepared.push(s.framesWhere(s.deps.Workspace.Snapshot(), s.wantsPicture))
	}
}

// framesWhere lists the frames whose document fits, the first on the canvas last.
func (s *Service) framesWhere(now *workspace.Snapshot, fits func(*workspace.Document) bool) []string {
	c, err := now.Canvas()
	if err != nil {
		return nil
	}
	var ids []string
	for _, frame := range slices.Backward(c.Frames()) {
		if doc, err := now.Build(frame); err == nil && fits(doc) {
			ids = append(ids, frame.ID)
		}
	}
	return ids
}

func (s *Service) growsUnmeasured(doc *workspace.Document) bool {
	_, known := s.Height(doc)
	return !known
}

// wantsPicture says no after one try: a picture that failed is tried again when it is looked at.
func (s *Service) wantsPicture(doc *workspace.Document) bool {
	_, tried := s.prepared.get(doc.Hash)
	return s.watched.Load() && !tried
}

// prepare makes the picture of a frame when nobody else needs the browser.
func (s *Service) prepare(ctx context.Context, frameID string) {
	for wait := s.demand.wait(); wait > 0; wait = s.demand.wait() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
	v, err := s.view(s.deps.Workspace.Snapshot(), frameID, overrides{})
	if err != nil || !s.wantsPicture(v.doc) {
		return
	}
	s.prepared.put(v.doc.Hash, struct{}{})
	_, err = s.picture(ctx, v, preparedWidth)
	if f := new(fault.Error); errors.As(err, &f) && f.Kind == fault.Unavailable {
		return // Status and check say what is wrong with the browser.
	}
	if err != nil && ctx.Err() == nil {
		s.deps.Report(fmt.Errorf("prepare the picture of %s: %w", frameID, err))
	}
}

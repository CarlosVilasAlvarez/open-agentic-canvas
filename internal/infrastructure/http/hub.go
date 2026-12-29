package httpapi

import "sync"

// event is one server-sent event.
type event struct {
	name string
	data any
}

// viewer is one open event stream.
type viewer struct {
	// changed says that the design moved on; several changes may arrive as one.
	changed chan struct{}
	told    chan event
}

// Hub carries what the rest of the program tells to the people watching.
type Hub struct {
	mu      sync.Mutex
	viewers map[*viewer]bool
	done    chan struct{}
	closed  bool
}

// NewHub returns a hub with nobody watching.
func NewHub() *Hub { return &Hub{viewers: map[*viewer]bool{}, done: make(chan struct{})} }

// Show moves every view to a frame and returns how many there are.
func (h *Hub) Show(frame string) int {
	return h.tell(event{"show", map[string]string{"target": frame}})
}

// Noted tells every viewer that the notes changed.
func (h *Hub) Noted() { h.tell(event{"notes", struct{}{}}) }

// Close ends every event stream.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		h.closed = true
		close(h.done)
	}
}

// tell queues an event for every viewer. One that has stopped reading loses it rather than hold
// the others.
func (h *Hub) tell(e event) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	for v := range h.viewers {
		select {
		case v.told <- e:
		default:
		}
	}
	return len(h.viewers)
}

const queued = 64

func (h *Hub) join() (*viewer, func()) {
	v := &viewer{changed: make(chan struct{}, 1), told: make(chan event, queued)}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.viewers[v] = true
	return v, func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		delete(h.viewers, v)
	}
}

// wake marks that the design changed, without ever waiting.
func (v *viewer) wake() {
	select {
	case v.changed <- struct{}{}:
	default:
	}
}

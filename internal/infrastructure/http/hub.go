package httpapi

import "sync"

type event struct {
	name string
	data any
}

type viewer struct {
	// Coalesced: several changes may arrive as one.
	changed chan struct{}
	told    chan event
}

type Hub struct {
	mu      sync.Mutex
	viewers map[*viewer]bool
	done    chan struct{}
	closed  bool
}

func NewHub() *Hub { return &Hub{viewers: map[*viewer]bool{}, done: make(chan struct{})} }

// Show returns the number of viewers.
func (h *Hub) Show(frame string) int {
	return h.tell(event{"show", map[string]string{"target": frame}})
}

func (h *Hub) Noted() { h.tell(event{"notes", struct{}{}}) }

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.closed {
		h.closed = true
		close(h.done)
	}
}

// A viewer that has stopped reading loses the event rather than hold the others.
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

func (v *viewer) wake() {
	select {
	case v.changed <- struct{}{}:
	default:
	}
}

package httpapi

import (
	"sync"
	"time"
)

type activity struct {
	now    func() time.Time
	mu     sync.Mutex
	active int
	since  time.Time
}

func newActivity(now func() time.Time) *activity { return &activity{now: now, since: now()} }

func (a *activity) begin() func() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.active++
	return func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.active--
		a.since = a.now()
	}
}

func (a *activity) idle() time.Duration {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.active > 0 {
		return 0
	}
	return a.now().Sub(a.since)
}

package rendering

import (
	"container/list"
	"context"
	"sync"
	"time"
)

// renderLimit bounds a shared piece of work, which outlives a caller that gives up.
const renderLimit = time.Minute

// cache remembers the least recently used values up to a total cost, and lets callers that ask for
// the same missing value share one computation.
type cache[V any] struct {
	mutex  sync.Mutex
	limit  int
	total  int
	cost   func(V) int
	order  *list.List
	items  map[string]*list.Element
	flight map[string]*flight[V]
}

type item[V any] struct {
	key   string
	value V
}

type flight[V any] struct {
	done  chan struct{}
	value V
	err   error
}

func newCache[V any](limit int, cost func(V) int) *cache[V] {
	return &cache[V]{limit: limit, cost: cost, order: list.New(), items: map[string]*list.Element{}, flight: map[string]*flight[V]{}}
}

// get returns a remembered value.
func (c *cache[V]) get(key string) (V, bool) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	element, ok := c.items[key]
	if !ok {
		var none V
		return none, false
	}
	c.order.MoveToFront(element)
	return element.Value.(*item[V]).value, true
}

// put remembers a value and forgets the oldest ones beyond the limit.
func (c *cache[V]) put(key string, value V) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if element, ok := c.items[key]; ok {
		c.remove(element)
	}
	c.items[key] = c.order.PushFront(&item[V]{key, value})
	c.total += c.cost(value)
	for c.total > c.limit && c.order.Len() > 1 {
		c.remove(c.order.Back())
	}
}

func (c *cache[V]) remove(element *list.Element) {
	entry := c.order.Remove(element).(*item[V])
	delete(c.items, entry.key)
	c.total -= c.cost(entry.value)
}

// do returns the remembered value, or computes it once however many ask. A caller that gives up
// does not stop the computation for the others.
func (c *cache[V]) do(ctx context.Context, key string, compute func(context.Context) (V, error)) (V, error) {
	if value, ok := c.get(key); ok {
		return value, nil
	}
	c.mutex.Lock()
	running, ok := c.flight[key]
	if !ok {
		running = &flight[V]{done: make(chan struct{})}
		c.flight[key] = running
		go c.run(ctx, key, running, compute)
	}
	c.mutex.Unlock()
	select {
	case <-running.done:
		return running.value, running.err
	case <-ctx.Done():
		var none V
		return none, context.Cause(ctx)
	}
}

func (c *cache[V]) run(ctx context.Context, key string, f *flight[V], compute func(context.Context) (V, error)) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), renderLimit)
	defer cancel()
	// Another one may have finished between the look in do and this start.
	var known bool
	if f.value, known = c.get(key); !known {
		f.value, f.err = compute(ctx)
		if f.err == nil {
			c.put(key, f.value)
		}
	}
	c.mutex.Lock()
	delete(c.flight, key)
	c.mutex.Unlock()
	close(f.done)
}

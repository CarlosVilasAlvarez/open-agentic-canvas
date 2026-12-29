package workspace

import "sync"

type memo struct {
	mutex  sync.Mutex
	recent map[string]*entry
	old    map[string]*entry
}

type entry struct {
	once  sync.Once
	value any
	err   error
}

func newMemo() *memo { return &memo{recent: map[string]*entry{}} }

func remember[T any](m *memo, key string, compute func() (T, error)) (T, error) {
	e := m.entry(key)
	e.once.Do(func() { e.value, e.err = compute() })
	value, _ := e.value.(T)
	return value, e.err
}

func (m *memo) entry(key string) *entry {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	if e, ok := m.recent[key]; ok {
		return e
	}
	e, ok := m.old[key]
	if !ok {
		e = &entry{}
	}
	if len(m.recent) >= memoLimit {
		m.old, m.recent = m.recent, map[string]*entry{}
	}
	m.recent[key] = e
	return e
}

// memoLimit sizes each of two generations, so up to twice as many results are kept.
const memoLimit = 4000

// Remember caches compute until the file at path changes; name must identify the computation.
func Remember[T any](s *Snapshot, name, path string, compute func() (T, error)) (T, error) {
	return remember(s.memo, name+"@"+path+"@"+s.files[path].Hash, compute)
}

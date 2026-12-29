package workspace

import "sync"

// memo keeps what was computed from contents that do not change. Snapshots share it, and it
// forgets what no recent snapshot used.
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

// remember returns the value for a key, computing it once.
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

// memoLimit is how many results are kept. When there are as many again, those that nobody has asked for
// meanwhile are forgotten.
const memoLimit = 4000

// Remember keeps something a feature computes from one file until the file changes. The name
// tells what it is.
func Remember[T any](s *Snapshot, name, path string, compute func() (T, error)) (T, error) {
	return remember(s.memo, name+"@"+path+"@"+s.files[path].Hash, compute)
}

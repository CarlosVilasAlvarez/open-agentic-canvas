package disk

import (
	"context"
	"io/fs"
	"time"
)

// More than one step of the clock that dates files: a file this recent can change and keep its date.
const grain = 20 * time.Millisecond

func (f *Folder) Changed(context.Context) ([]string, error) {
	now := map[string]stamp{}
	unsure := time.Now().Add(-grain).UnixNano()
	_, err := f.walk(".", func(name string, info fs.FileInfo) error {
		if !info.IsDir() {
			now[name] = stampOf(info)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	f.mutex.Lock()
	defer f.mutex.Unlock()
	before := f.latest
	if before == nil {
		before = f.loaded
	}
	changed := f.readable(differences(before, now))
	for name, seen := range now {
		if seen.modified > unsure {
			// Matches nothing, so the next call reports it again.
			now[name] = stamp{size: -1}
		}
	}
	f.latest = now
	return changed, nil
}

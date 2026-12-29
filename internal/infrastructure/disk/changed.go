package disk

import (
	"context"
	"io/fs"
	"time"
)

// grain is more than the clock that dates files advances at once. A file as recent as that can
// change again and keep its date.
const grain = 20 * time.Millisecond

// Changed implements workspace.Disk. It only looks at sizes and times, which takes well under a
// millisecond.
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

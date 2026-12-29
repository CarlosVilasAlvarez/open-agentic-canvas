package disk

import (
	"io"
	"time"
)

// The pure rules, for the tests.
var (
	Validate = validate
	Backup   = backup
	Wait     = wait
	ParseLog = parseLog
)

// Digest exposes the streaming hash.
func Digest(content io.Reader) (string, int64, error) { return digest(content) }

// Limits of the debounce.
const (
	Quiet    time.Duration = quiet
	Patience time.Duration = patience
)

// Under and Differences work on names alone here: the stamps do not matter.
func Under(files []string, name string) []string {
	known := map[string]stamp{}
	for _, file := range files {
		known[file] = stamp{}
	}
	return under(known, name)
}

// Differences compares two listings given as sizes by name.
func Differences(before, after map[string]int64) map[string]bool {
	stamps := func(sizes map[string]int64) map[string]stamp {
		out := map[string]stamp{}
		for name, size := range sizes {
			out[name] = stamp{size: size}
		}
		return out
	}
	return differences(stamps(before), stamps(after))
}

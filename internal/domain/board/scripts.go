package board

import "regexp"

// The ways a script reaches oac.go: as written in the guide, or taken out of oac first.
var scriptGo = regexp.MustCompile(`\boac\s*\??\.\s*go\b|\boac\s*\[|\bgo\b[^;{}]*\}?\s*=\s*(window\.)?oac\b`)

// A guess: where a script goes cannot be known without running it.
func (b *Board) ScriptsNavigate() bool {
	for _, script := range b.scripts {
		if scriptGo.MatchString(rawText(script)) {
			return true
		}
	}
	return false
}

package board

import "regexp"

// The ways a script reaches oac.go: as written in the guide, or taken out of oac first.
var scriptGo = regexp.MustCompile(`\boac\s*\??\.\s*go\b|\boac\s*\[|\bgo\b[^;{}]*\}?\s*=\s*(window\.)?oac\b`)

// ScriptsNavigate says whether a script of the board may open other boards, which cannot be read
// without running it.
func (b *Board) ScriptsNavigate() bool {
	for _, script := range b.scripts {
		if scriptGo.MatchString(rawText(script)) {
			return true
		}
	}
	return false
}

// Package slug turns free text into names for the parts of a design, and numbers the repeated ones.
package slug

import (
	"strconv"
	"strings"
)

var plain = strings.NewReplacer(
	"á", "a", "à", "a", "ä", "a", "â", "a", "ã", "a", "é", "e", "è", "e", "ë", "e", "ê", "e",
	"í", "i", "ì", "i", "ï", "i", "î", "i", "ó", "o", "ò", "o", "ö", "o", "ô", "o", "õ", "o",
	"ú", "u", "ù", "u", "ü", "u", "û", "u", "ñ", "n", "ç", "c")

// Make joins the words of a text with "-", without accents. A limit of 0 is no limit.
func Make(text string, words, length int) string {
	parts := strings.FieldsFunc(plain.Replace(strings.ToLower(text)), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
	if words > 0 {
		parts = parts[:min(words, len(parts))]
	}
	name := strings.Join(parts, "-")
	if length > 0 && len(name) > length {
		name = strings.TrimRight(name[:length], "-")
	}
	return name
}

// Numbering remembers where to resume for each name, which holds while names are only added.
type Numbering map[string]int

// Free returns name, or name with the first number from 2 that is not taken.
func (n Numbering) Free(name string, taken func(string) bool) string {
	candidate := name
	for i := max(2, n[name]); taken(candidate); i++ {
		candidate = name + "-" + strconv.Itoa(i)
		n[name] = i + 1
	}
	return candidate
}

// Free is Numbering.Free for a single name.
func Free(name string, taken func(string) bool) string { return Numbering{}.Free(name, taken) }

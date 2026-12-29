package board

import "regexp"

var repeats = regexp.MustCompile(`(:\d+)+`)

// Bare removes from an address the positions that lists add: "cart/row:0" is "cart/row".
func Bare(address string) string { return repeats.ReplaceAllString(address, "") }

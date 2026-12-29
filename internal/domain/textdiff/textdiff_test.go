package textdiff_test

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/nemetoncollective/open-agentic-canvas/internal/domain/textdiff"
)

func numbered(from, to int) string {
	var b strings.Builder
	for i := from; i <= to; i++ {
		b.WriteString(strconv.Itoa(i) + "\n")
	}
	return b.String()
}

func TestUnified(t *testing.T) {
	const header = "--- a.html\n+++ a.html\n"
	tests := []struct{ name, before, after, want string }{
		{"equal", "a\n", "a\n", ""},
		{"change", "a\nb\nc\n", "a\nB\nc\n", "@@ -1,3 +1,3 @@\n a\n-b\n+B\n c\n"},
		{"create", "", "a\nb\n", "@@ -0,0 +1,2 @@\n+a\n+b\n"},
		{"empty", "a\n", "", "@@ -1 +0,0 @@\n-a\n"},
		{"final newline", "a", "a\n", "@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+a\n"},
		{"two hunks", numbered(1, 20), "x\n" + numbered(2, 19) + "y\n",
			"@@ -1,4 +1,4 @@\n-1\n+x\n 2\n 3\n 4\n@@ -17,4 +17,4 @@\n 17\n 18\n 19\n-20\n+y\n"},
		{"one hunk", numbered(1, 8), "x\n" + numbered(2, 7) + "y\n",
			"@@ -1,8 +1,8 @@\n-1\n+x\n 2\n 3\n 4\n 5\n 6\n 7\n-8\n+y\n"},
		{"insert in the middle", numbered(1, 10), numbered(1, 5) + "new\n" + numbered(6, 10),
			"@@ -3,6 +3,7 @@\n 3\n 4\n 5\n+new\n 6\n 7\n 8\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.want
			if want != "" {
				want = header + want
			}
			if got := textdiff.Unified("a.html", tt.before, tt.after); got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}
}

// common is the length of the longest common subsequence, the reference for a minimal diff.
func common(a, b []string) int {
	row := make([]int, len(b)+1)
	for _, x := range a {
		diagonal := 0
		for j, y := range b {
			above := row[j+1]
			if x == y {
				row[j+1] = diagonal + 1
			} else {
				row[j+1] = max(row[j+1], row[j])
			}
			diagonal = above
		}
	}
	return row[len(b)]
}

// stat counts the lines that a diff adds and removes.
func stat(before, after string) (added, removed int) {
	for i, line := range strings.Split(textdiff.Unified("x", before, after), "\n") {
		switch {
		case i < 2:
		case strings.HasPrefix(line, "+"):
			added++
		case strings.HasPrefix(line, "-"):
			removed++
		}
	}
	return added, removed
}

func TestUnified_isMinimal(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	text := func() (string, []string) {
		lines := make([]string, random.IntN(30))
		for i := range lines {
			lines[i] = strconv.Itoa(random.IntN(4)) + "\n"
		}
		return strings.Join(lines, ""), lines
	}
	for range 500 {
		before, a := text()
		after, b := text()
		added, removed := stat(before, after)
		if shared := common(a, b); added != len(b)-shared || removed != len(a)-shared {
			t.Fatalf("Stat(%q, %q) = %d, %d", before, after, added, removed)
		}
	}
}

func TestUnified_bigTexts(t *testing.T) {
	big := numbered(1, 50000)
	if added, removed := stat(big, strings.Replace(big, "\n25000\n", "\nx\n", 1)); added != 1 || removed != 1 {
		t.Errorf("one change: %d, %d", added, removed)
	}
	if added, removed := stat(numbered(1, 3000), numbered(5001, 8000)); added != 3000 || removed != 3000 {
		t.Errorf("unrelated: %d, %d", added, removed)
	}
}

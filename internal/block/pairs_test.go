package block

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// blockTexts are the blocks pairs are built from: empty, one line, several
// lines, a blank line, and lines that look like a separator without being
// one.
var blockTexts = []string{"", "a", "a\nb", "\n", "b\n", "==== ", " ====", "==", "日本語"}

// joinPairs writes pairs the way an agent writes them for --pairs.
func joinPairs(pairs [][2]string) string {
	var b strings.Builder
	for _, p := range pairs {
		b.WriteString(p[0] + "\n====\n")
		if p[1] != "" {
			b.WriteString(p[1] + "\n")
		}
		b.WriteString("====\n")
	}
	return b.String()
}

// wantError is what SplitPairs says about the first of pairs that breaks a
// rule, when they are written correctly: an empty old block, identical
// blocks, or the old block of an earlier pair.
func wantError(pairs [][2]string) string {
	seen := map[string]int{}
	for i, p := range pairs {
		n := i + 1
		switch {
		case p[0] == "":
			return fmt.Sprintf("pair %d: old block is empty; put at least one line before its first \"====\" line", n)
		case p[0] == p[1]:
			return fmt.Sprintf("pair %d: old and new blocks are identical", n)
		case seen[p[0]] > 0:
			return fmt.Sprintf("pair %d and pair %d have the same old block; remove one of them", seen[p[0]], n)
		}
		seen[p[0]] = n
	}
	return ""
}

// Every combination of up to three pairs, written as --pairs expects, comes
// back as the pairs it was written from, or is refused for the reason that
// applies to it.
func TestSplitPairsReadsBackWhatWasWritten(t *testing.T) {
	var combos [][][2]string
	for _, o1 := range blockTexts {
		for _, n1 := range blockTexts {
			combos = append(combos, [][2]string{{o1, n1}})
			for _, o2 := range blockTexts {
				for _, n2 := range []string{"", "x", o1} {
					combos = append(combos, [][2]string{{o1, n1}, {o2, n2}})
					combos = append(combos, [][2]string{{o1, n1}, {o2, n2}, {"z", o2}})
					combos = append(combos, [][2]string{{o1, n1}, {o2, n2}, {o1, "e"}})
				}
			}
		}
	}
	for _, pairs := range combos {
		input := []byte(joinPairs(pairs))
		saved := bytes.Clone(input)
		got, err := SplitPairs(input, []byte("===="))
		if !bytes.Equal(input, saved) {
			t.Fatalf("%q: input was changed", saved)
		}
		if want := wantError(pairs); want != "" {
			if err == nil || err.Error() != want {
				t.Fatalf("%q: err = %v, want %q", input, err, want)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%q: err = %v", input, err)
		}
		if len(got) != len(pairs) {
			t.Fatalf("%q: %d pairs, want %d", input, len(got), len(pairs))
		}
		for i, p := range pairs {
			if string(got[i].Old) != p[0] || string(got[i].New) != p[1] {
				t.Fatalf("%q: pair %d = %q/%q, want %q/%q", input, i+1, got[i].Old, got[i].New, p[0], p[1])
			}
		}
	}
}

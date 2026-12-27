package occur

import (
	"strings"
	"testing"
)

// bestOverlap tries every head and every tail of old at every place in line,
// and returns the most bytes of old the two carry together: the tail after
// the head, and no more than 16 bytes farther from it than in old when both
// are there.
func bestOverlap(line, old string) int {
	best := 0
	for head := 0; head <= len(old); head++ {
		for tail := 0; head+tail <= len(old); tail++ {
			for i := 0; i+head <= len(line); i++ {
				if line[i:i+head] != old[:head] {
					continue
				}
				for j := i + head; j+tail <= len(line); j++ {
					if line[j:j+tail] != old[len(old)-tail:] {
						continue
					}
					if gap := j - (i + head); head > 0 && tail > 0 && gap > len(old)-head-tail+16 {
						continue
					}
					best = max(best, head+tail)
				}
			}
		}
	}
	return best
}

// texts are every string of up to size of the letters given.
func texts(letters string, size int) []string {
	out := []string{""}
	frontier := out
	for range size {
		var next []string
		for _, s := range frontier {
			for _, c := range letters {
				next = append(next, s+string(c))
			}
		}
		out = append(out, next...)
		frontier = next
	}
	return out
}

// The score is the most a head and a tail of the block carry in the line.
func TestOverlapIsTheMostAHeadAndATailCarry(t *testing.T) {
	check := func(line, old string) {
		got, most := overlap([]byte(line), []byte(old)), bestOverlap(line, old)
		if got != most {
			t.Fatalf("overlap(%q, %q) = %d, the most is %d", line, old, got, most)
		}
	}
	for _, line := range texts("abcd", 5) {
		for _, old := range texts("abcd", 4)[1:] {
			check(line, old)
		}
	}
	// The distance the two may be apart, from below the limit to past it.
	for gap := range 24 {
		for _, middle := range []string{"", "x", "xyz"} {
			check("ab"+strings.Repeat("-", gap)+"cd", "ab"+middle+"cd")
		}
	}
}

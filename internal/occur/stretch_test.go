package occur

import (
	"bytes"
	"slices"
	"testing"
)

// FindStretch, held against what the stretch is: the start block once, then
// the first end block that begins after it ends, or the lines the end block
// occurs on above the start block when there is none.
func TestFindStretchTakesTheFirstEndAfterTheOneStart(t *testing.T) {
	ends := [][]byte{[]byte("a"), []byte("b"), []byte("\n"), []byte("ab"), []byte("b\n"), []byte("a\na")}
	for _, content := range oracleContents() {
		for _, start := range oracleOlds() {
			for _, end := range ends {
				saved := bytes.Clone(content)
				st := FindStretch(content, start, end)
				if !bytes.Equal(content, saved) {
					t.Fatalf("FindStretch changed %q", saved)
				}
				starts := leftmost(content, start)
				if len(st.Starts) != len(starts) {
					t.Fatalf("FindStretch(%q, %q, %q).Starts = %v, want %d of them", content, start, end, st.Starts, len(starts))
				}
				if len(starts) != 1 {
					if st.End != -1 {
						t.Fatalf("FindStretch(%q, %q, %q) found a stretch with %d starts", content, start, end, len(starts))
					}
					continue
				}
				begin, from := starts[0], starts[0]+len(start)
				var after []int
				for i := from; i+len(end) <= len(content); i++ {
					if bytes.HasPrefix(content[i:], end) {
						after = append(after, i)
					}
				}
				if len(after) == 0 {
					var want []int
					for _, pos := range leftmost(content[:begin], end) {
						want = append(want, 1+bytes.Count(content[:pos], newline))
					}
					if st.End != -1 || !slices.Equal(st.Before, want) {
						t.Fatalf("FindStretch(%q, %q, %q) = %+v, want no stretch and Before %v", content, start, end, st, want)
					}
					continue
				}
				if st.Begin != begin || st.End != after[0]+len(end) {
					t.Fatalf("FindStretch(%q, %q, %q) = %d-%d, want %d-%d", content, start, end, st.Begin, st.End, begin, after[0]+len(end))
				}
				// The text of the stretch is nowhere else.
				if stretch := content[st.Begin:st.End]; bytes.Count(content, stretch) != 1 {
					t.Fatalf("stretch %q of %q occurs more than once", stretch, content)
				}
			}
		}
	}
}

// The lines of a stretch are the ones its first and its last byte are on.
func TestStretchLinesAreThoseOfItsFirstAndLastByte(t *testing.T) {
	for _, content := range oracleContents() {
		lineOf := make([]int, len(content))
		line := 1
		for i, c := range content {
			lineOf[i] = line
			if c == '\n' {
				line++
			}
		}
		for begin := range content {
			for end := begin + 1; end <= len(content); end++ {
				first, last := Stretch{Begin: begin, End: end}.Lines(content)
				if first != lineOf[begin] || last != lineOf[end-1] {
					t.Fatalf("lines of %d-%d in %q = %d-%d, want %d-%d", begin, end, content, first, last, lineOf[begin], lineOf[end-1])
				}
			}
		}
	}
}

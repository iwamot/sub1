package occur

import (
	"bytes"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Mismatch says how many times the block was found and where, how many were
// expected, and the way out: widen the block or replace them all when there
// are too many, take the ones there are or read the file again when there
// are too few, and read it again when there are none. A hint to follow
// takes the place of reading the file again.
func TestMismatchSaysWhatWasFoundAndWhatToDo(t *testing.T) {
	found := []struct {
		lines []int
		where string
	}{
		{nil, "0 times"},
		{[]int{7}, "once (line 7)"},
		{[]int{1, 3}, "2 times (lines 1, 3)"},
		{[]int{1, 3, 4}, "3 times (lines 1, 3, 4)"},
		{[]int{2, 5, 9, 10}, "4 times (lines 2, 5, 9, 10)"},
	}
	for _, f := range found {
		n := len(f.lines)
		for expected := 1; expected <= 5; expected++ {
			if expected == n {
				continue
			}
			for _, hinted := range []bool{false, true} {
				var tail string
				switch {
				case n > expected:
					tail = fmt.Sprintf("; widen the old block to match only %d, or pass -n %d to replace all %d", expected, n, n)
				case n == 0 && hinted:
					tail = ""
				case n == 0:
					tail = "; no similar text found, read the file again"
				case hinted:
					tail = fmt.Sprintf("; pass -n %d", n)
				default:
					tail = fmt.Sprintf("; pass -n %d, or read the file again", n)
				}
				want := fmt.Sprintf("f.txt: old block found %s, expected %d%s", f.where, expected, tail)
				if got := Mismatch("f.txt", f.lines, expected, hinted); got != want {
					t.Errorf("Mismatch(%v, %d, %v) = %q, want %q", f.lines, expected, hinted, got, want)
				}
			}
		}
	}
}

// The places an old block may sit: what comes before it on its line, and
// what follows it. A digit, a letter of either case, and an underscore
// touch an identifier; a space, punctuation, and a line break do not.
var (
	notePrefixes = []string{"", "a", "1", "_", " ", ".", "\t", "x = ", "zzz\n"}
	noteSuffixes = []string{"", "d", "D", "9", "_", " ", "(", "\n", "\r\n", "\nzzz", "_bar"}
	// Olds that start or end with an identifier, punctuation, or a space,
	// on one line or two.
	noteOlds = []string{"foo", "foo(", "(x)", "  foo", "foo\nbar", "_a1"}
)

// noteNews is what an old block may be replaced with: one line, several
// (with either line break), nothing, and old itself with a line after or
// before it or a longer name, which a file that has had the edit made
// already contains.
func noteNews(old string) []string {
	return []string{"bar", "bar\nbaz", "bar\r\nbaz", "", "\n", old + "\nzzz", "zzz\n" + old, old + "_bar"}
}

func identByte(c byte) bool {
	return strings.IndexByte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_", c) >= 0
}

func counted(n int, singular, plural, rest string) string {
	if n == 1 {
		return "1 match " + singular + rest
	}
	return strconv.Itoa(n) + " matches " + plural + rest
}

// Notes counts, for each kind, the occurrences whose surroundings are of
// that kind, read from how the content was put together.
func TestNotesCountWhatSurroundsEachOccurrence(t *testing.T) {
	type place struct{ before, after string }
	var places []place
	for _, before := range notePrefixes {
		for _, after := range noteSuffixes {
			places = append(places, place{before, after})
		}
	}
	for _, old := range noteOlds {
		for _, new := range noteNews(old) {
			for _, first := range places {
				for _, second := range append([]place{{"", ""}}, places...) {
					occurrences := []place{first}
					if second != (place{"", ""}) {
						occurrences = append(occurrences, second)
					}
					var parts []string
					for _, p := range occurrences {
						parts = append(parts, p.before+old+p.after)
					}
					// Occurrences are a line apart.
					content := strings.Join(parts, "\n")
					if strings.Count(content, old) != len(occurrences) {
						t.Fatalf("%q holds %q other than %d times", content, old, len(occurrences))
					}
					startsInside, endsInside, midLine := 0, 0, 0
					for i, p := range occurrences {
						before, hasBefore := byte(0), p.before != "" || i > 0
						if p.before != "" {
							before = p.before[len(p.before)-1]
						} else if i > 0 {
							before = '\n'
						}
						after, hasAfter := byte(0), p.after != "" || i < len(occurrences)-1
						if p.after != "" {
							after = p.after[0]
						} else if i < len(occurrences)-1 {
							after = '\n'
						}
						if hasBefore && identByte(before) && identByte(old[0]) {
							startsInside++
						}
						if hasAfter && identByte(after) && identByte(old[len(old)-1]) {
							endsInside++
						}
						if hasBefore && before != '\n' && strings.Contains(new, "\n") {
							midLine++
						}
					}
					var want []string
					if startsInside > 0 {
						want = append(want, counted(startsInside, "starts", "start", " inside an identifier"))
					}
					if endsInside > 0 {
						want = append(want, counted(endsInside, "ends", "end", " inside an identifier"))
					}
					if midLine > 0 {
						want = append(want, counted(midLine, "starts", "start", " mid-line with a multi-line new block"))
					}
					if strings.Contains(new, old) && strings.Contains(content, new) {
						want = append(want, "the file already contained the new block")
					}
					got := Notes([]byte(content), []byte(old), []byte(new))
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("Notes(%q, %q, %q) = %q, want %q", content, old, new, got, want)
					}
				}
			}
		}
	}
}

// FuzzReplace compares literal replacement with the standard library and
// checks that deletion takes at most one extra line break per occurrence.
// Run it with -fuzz to search beyond the seeds.
func FuzzReplace(f *testing.F) {
	f.Add([]byte("a\nb\nc\n"), []byte("b"), []byte(""))
	f.Add([]byte("\nb\nb\n"), []byte("\nb"), []byte(""))
	f.Add([]byte("\r\nb\r\nb\r\n"), []byte("\r\nb"), []byte(""))
	f.Add([]byte("x(1)\ny\nx(2)\n"), []byte("x("), []byte("z("))
	f.Add([]byte("a\nb\nc\n\nd\n"), []byte("b\nc\n"), []byte(""))
	f.Add([]byte("a\r\nb\r\n\r\nc\r\n"), []byte("b\r\n"), []byte(""))
	f.Add([]byte{0, 255, 0, 255}, []byte{0, 255}, []byte{254})
	f.Fuzz(func(t *testing.T, content, old, new []byte) {
		if len(old) == 0 {
			return // the block parser rejects an empty old block
		}
		savedContent, savedOld, savedNew := bytes.Clone(content), bytes.Clone(old), bytes.Clone(new)
		n := bytes.Count(content, old)
		out := Replace(content, old, new)
		if !bytes.Equal(content, savedContent) || !bytes.Equal(old, savedOld) || !bytes.Equal(new, savedNew) {
			t.Fatal("Replace mutated its inputs")
		}
		if len(new) > 0 || bytes.HasSuffix(old, newline) {
			if want := bytes.ReplaceAll(content, old, new); !bytes.Equal(out, want) {
				t.Fatalf("Replace(%q, %q, %q) = %q, want %q", content, old, new, out, want)
			}
			return
		}
		removed := len(content) - len(out)
		if removed < n*len(old) || removed > n*(len(old)+2) {
			t.Fatalf("deleting %d occurrences of %d bytes removed %d bytes", n, len(old), removed)
		}
	})
}

// FuzzHint checks that a hint is returned for any file and old block, instead of panicking or looping. Run it with -fuzz to search
// beyond the seeds.
func FuzzHint(f *testing.F) {
	f.Add([]byte("  return  1\n"), []byte("return 1"))
	f.Add([]byte("]a]b\n"), []byte(" "))
	f.Add([]byte("00\t\n"), []byte(" "))
	f.Add([]byte("x\r\n\tfoo\r\n"), []byte("  foo"))
	f.Add([]byte("a\n\x00\x00\x00\na\n\tb\n"), []byte("a\n  b"))
	f.Fuzz(func(t *testing.T, content, old []byte) {
		if len(old) == 0 {
			return // the block parser rejects an empty old block
		}
		Hint(content, old)
	})
}

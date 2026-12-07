package occur

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// oracleContents are every string of up to five bytes over "a", "b", CR and
// LF, and the longer contents the examples used to spell out.
func oracleContents() [][]byte {
	out := [][]byte{{}}
	frontier := [][]byte{{}}
	for range 5 {
		var next [][]byte
		for _, s := range frontier {
			for _, c := range []byte("ab\r\n") {
				next = append(next, append(bytes.Clone(s), c))
			}
		}
		out = append(out, next...)
		frontier = next
	}
	for _, s := range []string{
		"foo\nbar\n", "a\nfoo\nb\n", "a\n  x = foo()\n", "x(1)\ny\nx(2)\nx(3)\n",
		"ab ab\n", "a\nb\nc\nb\nc\n", "aaa\n", "abc", "x(1)\ny\nx(2)\n", "a\nb\nc\n",
		"a\r\nb\r\n", "x\ny\nx\n", "foo bar\n",
	} {
		out = append(out, []byte(s))
	}
	return out
}

// oracleOlds are every string of up to three bytes over the same bytes, and
// the old blocks the examples used.
func oracleOlds() [][]byte {
	var out [][]byte
	frontier := [][]byte{{}}
	for range 3 {
		var next [][]byte
		for _, s := range frontier {
			for _, c := range []byte("ab\r\n") {
				next = append(next, append(bytes.Clone(s), c))
			}
		}
		out = append(out, next...)
		frontier = next
	}
	for _, s := range []string{"z", "foo", "x(", "b\nc", "aa", "c", "a\nb", "a\r\nb", "x", "foo "} {
		out = append(out, []byte(s))
	}
	return out
}

// leftmost finds the non-overlapping occurrences of old the way a reader
// would: try each position from the left, take a match, and go on after it.
func leftmost(content, old []byte) []int {
	var found []int
	for i := 0; i+len(old) <= len(content); {
		if bytes.HasPrefix(content[i:], old) {
			found = append(found, i)
			i += len(old)
			continue
		}
		i++
	}
	return found
}

// Lines counts what bytes.Count counts and names the line each match starts
// on.
func TestLinesAgreesWithAScanFromTheLeft(t *testing.T) {
	for _, content := range oracleContents() {
		for _, old := range oracleOlds() {
			var want []int
			for _, pos := range leftmost(content, old) {
				want = append(want, 1+bytes.Count(content[:pos], newline))
			}
			got := Lines(content, old)
			if !slices.Equal(got, want) || len(got) != bytes.Count(content, old) {
				t.Fatalf("Lines(%q, %q) = %v, want %v", content, old, got, want)
			}
		}
	}
}

// With a new block that is not empty, Replace is bytes.ReplaceAll. Deletion
// has rules of its own, pinned by the examples in occur_test.go.
func TestReplaceAgreesWithReplaceAll(t *testing.T) {
	for _, content := range oracleContents() {
		for _, old := range oracleOlds() {
			for _, n := range []string{"y", "\n", "b", "z(", "ab"} {
				saved := bytes.Clone(content)
				got := Replace(content, old, []byte(n))
				if want := bytes.ReplaceAll(content, old, []byte(n)); !bytes.Equal(got, want) {
					t.Fatalf("Replace(%q, %q, %q) = %q, want %q", content, old, n, got, want)
				}
				if !bytes.Equal(content, saved) {
					t.Fatalf("Replace changed %q", saved)
				}
			}
		}
	}
}

// blanked reports whether got is content with the bytes in the spans taken
// out: outside them it is content as it was, and inside them nothing is
// left but NUL and the line breaks content had there.
func blanked(content, got []byte, spans [][2]int) bool {
	if len(got) != len(content) {
		return false
	}
	in := make([]bool, len(content))
	for _, s := range spans {
		for i := s[0]; i < s[1]; i++ {
			in[i] = true
		}
	}
	for i := range content {
		isBreak := content[i] == '\n' || content[i] == '\r'
		switch {
		case !in[i] || isBreak:
			if got[i] != content[i] {
				return false
			}
		case got[i] != 0:
			return false
		}
	}
	return true
}

// Mask blanks every match and nothing else, line breaks left where they
// were, so the length and the lines stay the same.
func TestMaskBlanksTheMatchesAndKeepsTheLines(t *testing.T) {
	for _, content := range oracleContents() {
		for _, old := range oracleOlds() {
			saved := bytes.Clone(content)
			var spans [][2]int
			for _, pos := range leftmost(content, old) {
				spans = append(spans, [2]int{pos, pos + len(old)})
			}
			if got := Mask(content, old); !blanked(content, got, spans) {
				t.Fatalf("Mask(%q, %q) = %q", content, old, got)
			}
			if !bytes.Equal(content, saved) {
				t.Fatalf("Mask changed %q", saved)
			}
		}
	}
}

// MaskBefore blanks the first n bytes as Mask blanks a match, and leaves
// the rest as it was.
func TestMaskBeforeBlanksOnlyThePrefix(t *testing.T) {
	for _, content := range oracleContents() {
		for n := 0; n <= len(content); n++ {
			saved := bytes.Clone(content)
			got := MaskBefore(content, n)
			if !bytes.Equal(content, saved) {
				t.Fatalf("MaskBefore changed %q", saved)
			}
			if !blanked(content, got, [][2]int{{0, n}}) {
				t.Fatalf("MaskBefore(%q, %d) = %q", content, n, got)
			}
		}
	}
}

// HintAs says what Hint says, with the block called by the name it is given.
// The contents here hold no "old block" of their own to quote, so every one
// in the hint is a name.
func TestHintAsNamesTheBlock(t *testing.T) {
	contents := append(oracleContents(), []byte("  foo bar\nbaz\n"), []byte("a\nb\nc\nd\n"), []byte("x\r\ny\nz\r\n"))
	olds := append(oracleOlds(), []byte("foo  bar"), []byte("a\nb\nX\nd"), []byte("x\ny\nz"), []byte("    foo bar"))
	named := 0
	for _, content := range contents {
		for _, old := range olds {
			if bytes.Contains(content, old) {
				continue
			}
			hint := Hint(content, old)
			got := HintAs(content, old, "end block")
			if want := strings.ReplaceAll(hint, "old block", "end block"); got != want {
				t.Fatalf("HintAs(%q, %q) = %q, want %q", content, old, got, want)
			}
			if strings.Contains(hint, "old block") {
				named++
			}
		}
	}
	if named == 0 {
		t.Fatal("no hint named the block")
	}
}

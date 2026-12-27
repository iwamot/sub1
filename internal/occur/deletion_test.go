package occur

import (
	"bytes"
	"testing"
)

// deleteByMarking deletes old from content by marking bytes: those of
// every occurrence, and the line break after an occurrence that starts a line
// and does not end with a line break itself, unless another occurrence begins
// in that line break. What is not marked is left.
func deleteByMarking(content, old []byte) []byte {
	marked := make([]bool, len(content))
	begins := make([]bool, len(content))
	for _, pos := range leftmost(content, old) {
		begins[pos] = true
	}
	for _, pos := range leftmost(content, old) {
		end := pos + len(old)
		for i := pos; i < end; i++ {
			marked[i] = true
		}
		if startsLine := pos == 0 || content[pos-1] == '\n'; !startsLine || old[len(old)-1] == '\n' {
			continue
		}
		for _, br := range []string{"\n", "\r\n"} {
			if !bytes.HasPrefix(content[end:], []byte(br)) {
				continue
			}
			taken := true
			for i := range br {
				taken = taken && !begins[end+i]
			}
			if taken {
				for i := range br {
					marked[end+i] = true
				}
			}
		}
	}
	var left []byte
	for i, c := range content {
		if !marked[i] {
			left = append(left, c)
		}
	}
	return left
}

// deletionContents are the contents of the other properties and longer ones
// where whole lines are deleted next to each other.
func deletionContents() [][]byte {
	out := oracleContents()
	for _, s := range []string{
		"a\r\nb\r\nc\r\n", "a\r\nb\nc\r\n", "b\nab\nb\n", "\nb\nb\n", "\r\nb\r\nb\r\n",
		"ab\ncd\n", "a\nb\n\nc\n", "a\nb\rc\n", "ab\nc\n", "a\n\nb\n\n",
	} {
		out = append(out, []byte(s))
	}
	return out
}

// An empty new block deletes every occurrence, with its line break when the
// occurrence is whole lines, and nothing else.
func TestDeletingTakesWholeLinesWithTheirLineBreak(t *testing.T) {
	olds := append(oracleOlds(), []byte("\r\nb"), []byte("\nb"), []byte("b\n"))
	for _, content := range deletionContents() {
		for _, old := range olds {
			saved := bytes.Clone(content)
			got := Replace(content, old, nil)
			if want := deleteByMarking(content, old); !bytes.Equal(got, want) {
				t.Fatalf("Replace(%q, %q, \"\") = %q, want %q", content, old, got, want)
			}
			if !bytes.Equal(content, saved) {
				t.Fatalf("Replace changed %q", saved)
			}
		}
	}
}

package block

import (
	"bytes"
	"strings"
	"testing"
)

// FuzzSplit checks that any input is either split into a non-empty old
// block or rejected, without panicking. Run it with -fuzz to search beyond
// the seeds.
func FuzzSplit(f *testing.F) {
	f.Add([]byte("a\n====\nb\n====\n"), []byte("===="))
	f.Add([]byte("a\n====\nb\n====\nc\n====\nd\n====\n"), []byte("===="))
	f.Add([]byte("a\n====\n====\n"), []byte("%%%%"))
	f.Fuzz(func(t *testing.T, input, sep []byte) {
		blocks, err := Split(input, sep)
		if err == nil && len(blocks.Old) == 0 {
			t.Fatalf("Split(%q, %q) returned an empty old block", input, sep)
		}
	})
}

// splitTexts are the blocks single pairs are built from: those of
// blockTexts, indentation, a blank line inside a block, a Markdown
// underline, and lines equal to each separator tried, which only another separator can carry.
var splitTexts = append([]string{
	"foo", "bar", "gone", "  if x:\n    return", "  if x:\n    return None",
	"a\n\nb", "Title\n====", "Title\n----", "====", "%%", "——",
}, blockTexts...)

// A pair written with any separator and any blocks comes back as written,
// with or without the final line break, unless a block holds a line equal to
// the separator, the old block is empty, or the blocks are the same: those
// are refused, for that reason.
func TestSplitReadsBackWhatWasWritten(t *testing.T) {
	read := 0
	for _, sep := range []string{"====", "%%", "——"} {
		for _, o := range splitTexts {
			for _, n := range splitTexts {
				for _, ending := range []string{"\n", ""} {
					input := []byte(o + "\n" + sep + "\n")
					if n != "" {
						input = append(input, n+"\n"...)
					}
					input = append(input, sep+ending...)
					saved := bytes.Clone(input)
					got, err := Split(input, []byte(sep))
					if !bytes.Equal(input, saved) {
						t.Fatalf("%q: input was changed", saved)
					}
					var want string
					switch {
					case holdsLine(o, sep) || holdsLine(n, sep):
						want = "lines, expected 2"
					case o == "":
						want = "old block is empty"
					case o == n:
						want = "identical"
					}
					if want != "" {
						if err == nil || !strings.Contains(err.Error(), want) {
							t.Fatalf("%q: Split = %q, %v; want an error containing %q", input, got, err, want)
						}
						continue
					}
					if err != nil || string(got.Old) != o || string(got.New) != n {
						t.Fatalf("%q: Split = %q, %v; want %q / %q", input, got, err, o, n)
					}
					read++
				}
			}
		}
	}
	if read == 0 {
		t.Fatal("no input was read back")
	}
}

// holdsLine reports whether any line of block is exactly line.
func holdsLine(block, line string) bool {
	for l := range strings.SplitSeq(block, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

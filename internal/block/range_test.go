package block

import (
	"bytes"
	"strings"
	"testing"
)

// joinRange writes the three blocks the way an agent writes them for --range.
func joinRange(start, end, new string) string {
	var b strings.Builder
	b.WriteString(start + "\n====\n" + end + "\n====\n")
	if new != "" {
		b.WriteString(new + "\n")
	}
	b.WriteString("====\n")
	return b.String()
}

// Every combination of three blocks, written as --range expects, comes back
// as the blocks it was written from, or is refused because the start or the
// end block is empty.
func TestSplitRangeReadsBackWhatWasWritten(t *testing.T) {
	for _, s := range blockTexts {
		for _, e := range blockTexts {
			for _, n := range blockTexts {
				input := []byte(joinRange(s, e, n))
				saved := bytes.Clone(input)
				got, err := SplitRange(input, []byte("===="))
				if !bytes.Equal(input, saved) {
					t.Fatalf("%q: input was changed", saved)
				}
				want := ""
				switch {
				case s == "":
					want = `start block is empty; put the first lines of the stretch before the first "====" line`
				case e == "":
					want = `end block is empty; put the last lines of the stretch between the first and second "====" lines`
				}
				if want != "" {
					if err == nil || err.Error() != want {
						t.Fatalf("%q: err = %v, want %q", input, err, want)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%q: err = %v", input, err)
				}
				if string(got.Start) != s || string(got.End) != e || string(got.New) != n {
					t.Fatalf("%q: got %q/%q/%q", input, got.Start, got.End, got.New)
				}
			}
		}
	}
}

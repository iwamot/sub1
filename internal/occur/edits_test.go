package occur

import (
	"bytes"
	"reflect"
	"slices"
	"testing"
)

// Edits gives one edit for each occurrence a scan from the left finds, with
// the new block as it was given. Only an empty new block reaches past the old
// one, and only over the line break after an occurrence that is whole lines.
func TestEditsCoverTheOccurrences(t *testing.T) {
	for _, content := range oracleContents() {
		for _, old := range oracleOlds() {
			for _, n := range [][]byte{nil, {}, []byte("y"), []byte("\n")} {
				var want []Edit
				for _, pos := range leftmost(content, old) {
					e := Edit{Start: pos, OldEnd: pos + len(old), End: pos + len(old), New: n}
					wholeLines := (pos == 0 || content[pos-1] == '\n') && old[len(old)-1] != '\n'
					if rest := content[e.OldEnd:]; len(n) == 0 && wholeLines {
						if bytes.HasPrefix(rest, []byte("\r\n")) {
							e.End += 2
						} else if bytes.HasPrefix(rest, []byte("\n")) {
							e.End++
						}
					}
					want = append(want, e)
				}
				got := Edits(content, old, n)
				if len(got) != len(want) || len(got) > 0 && !reflect.DeepEqual(got, want) {
					t.Fatalf("Edits(%q, %q, %q) = %v, want %v", content, old, n, got, want)
				}
			}
		}
	}
}

// editLists are every list of up to two edits, in order and not
// overlapping, in a content of size bytes, with new as the new block and with
// a line break of up to one byte taken along.
func editLists(size int, new string) [][]Edit {
	var single []Edit
	for start := range size {
		for end := start + 1; end <= size; end++ {
			for extra := 0; extra <= 1 && end+extra <= size; extra++ {
				single = append(single, Edit{Start: start, OldEnd: end, End: end + extra, New: []byte(new)})
			}
		}
	}
	out := [][]Edit{nil}
	for _, a := range single {
		out = append(out, []Edit{a})
		for _, b := range single {
			if a.OldEnd <= b.Start {
				out = append(out, []Edit{a, b})
			}
		}
	}
	return out
}

// Apply writes the new block where each old one was and keeps every other
// byte, but for the line break an edit takes along, which stays when the next
// edit starts on it.
func TestApplyRewritesOnlyWhatTheEditsCover(t *testing.T) {
	for _, content := range []string{"abcde", "a\nb\nc", "\n\n\n\n\n"} {
		for _, new := range []string{"", "X", "YZ\n"} {
			for _, edits := range editLists(len(content), new) {
				var want []byte
				for i := range len(content) {
					kept := true
					for k, e := range edits {
						if i == e.Start {
							want = append(want, new...)
						}
						inOld := i >= e.Start && i < e.OldEnd
						nextStartsHere := k+1 < len(edits) && edits[k+1].Start < e.End
						if inOld || i >= e.OldEnd && i < e.End && !nextStartsHere {
							kept = false
						}
					}
					if kept {
						want = append(want, content[i])
					}
				}
				given := []byte(content)
				if got := Apply(given, edits); !bytes.Equal(got, want) {
					t.Fatalf("Apply(%q, %v) = %q, want %q", content, edits, got, want)
				}
				if string(given) != content {
					t.Fatalf("Apply changed %q", content)
				}
			}
		}
	}
}

// firstShared returns the first offset at which an old block of one list
// begins inside an old block of the other, or -1, found by comparing every
// two of them.
func firstShared(as, bs []Edit) int {
	first := -1
	for _, a := range as {
		for _, b := range bs {
			if at := max(a.Start, b.Start); at < a.OldEnd && at < b.OldEnd && (first < 0 || at < first) {
				first = at
			}
		}
	}
	return first
}

// Merge puts the edits of two pairs in file order when no old blocks share
// text. Otherwise it names the two pairs, lower first, and the line where the
// later of the first two blocks that do starts. Pairs with no edits change
// nothing but the numbers of those after them.
func TestMergeOrdersTheEditsOrNamesTheFirstOverlap(t *testing.T) {
	merged, overlapped := 0, 0
	for _, content := range []string{"abcde", "a\nb\nc", "\n\n\n\n\n"} {
		lists := editLists(len(content), "X")
		for _, as := range lists {
			for _, bs := range lists {
				at := firstShared(as, bs)
				for absent, pairs := range [][2]int{{1, 2}, {0, 2}, {0, 1}} {
					sets := slices.Insert([][]Edit{as, bs}, absent, nil)
					got, overlap := Merge([]byte(content), sets)
					if at >= 0 {
						overlapped++
						want := Overlap{First: pairs[0], Second: pairs[1], Line: 1 + bytes.Count([]byte(content[:at]), newline)}
						if got != nil || overlap == nil || *overlap != want {
							t.Fatalf("Merge(%q, %v) = %v, %v; want %v", content, sets, got, overlap, want)
						}
						continue
					}
					merged++
					if overlap != nil || len(got) != len(as)+len(bs) {
						t.Fatalf("Merge(%q, %v) = %v, %v; want every edit", content, sets, got, overlap)
					}
					for i, e := range got {
						if i > 0 && e.Start <= got[i-1].Start {
							t.Fatalf("Merge(%q, %v) = %v, out of order", content, sets, got)
						}
						same := func(other Edit) bool { return reflect.DeepEqual(e, other) }
						if !slices.ContainsFunc(as, same) && !slices.ContainsFunc(bs, same) {
							t.Fatalf("Merge(%q, %v) has %v, which no pair has", content, sets, e)
						}
					}
				}
			}
		}
	}
	if merged == 0 || overlapped == 0 {
		t.Fatalf("%d merged and %d overlapped; want both", merged, overlapped)
	}
}

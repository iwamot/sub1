package main

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/iwamot/sub1/internal/block"
)

// planFiles is every file of up to five of these pieces.
func planFiles() []string {
	files := []string{""}
	from := 0
	for range 5 {
		to := len(files)
		for _, file := range files[from:to] {
			for _, piece := range []string{"a", "b", "\n"} {
				files = append(files, file+piece)
			}
		}
		from = to
	}
	return files
}

var (
	planOlds = []string{"a", "b", "ab", "a\nb", "ba"}
	planNews = []string{"", "a", "x", "x\ny", "ab"}
)

func blocksOf(old, new string) block.Blocks {
	return block.Blocks{Old: []byte(old), New: []byte(new)}
}

func rangeOf(start, end, new string) rangeEdit {
	return rangeEdit{Start: []byte(start), End: []byte(end), New: []byte(new)}
}

// planOf works e out against file, and checks what every plan promises: the
// file it was given is left as it was, there is always something to say, and
// a refusal has nothing to write.
func planOf(t *testing.T, e edit, file string) plan {
	t.Helper()
	content := []byte(file)
	p := e.plan("f", content)
	if string(content) != file {
		t.Fatalf("%q: %+v changed the content to %q", file, e, content)
	}
	if p.report == "" || strings.HasSuffix(p.report, "\n") {
		t.Fatalf("%q: %+v: report = %q", file, e, p.report)
	}
	if p.refused && p.content != nil {
		t.Fatalf("%q: %+v is refused, with content %q", file, e, p.content)
	}
	return p
}

// everyEdit is edits of all three kinds.
func everyEdit() []edit {
	var edits []edit
	for _, old := range planOlds {
		for _, new := range planNews {
			for expected := 1; expected <= 2; expected++ {
				edits = append(edits, countedEdit{blocks: blocksOf(old, new), expected: expected})
			}
			for _, other := range planOlds {
				edits = append(edits,
					pairsEdit{blocksOf(old, new), blocksOf(other, "z")},
					rangeOf(old, other, new))
			}
		}
	}
	return edits
}

func TestParseEditReadsTheBlocksTheFlagsAskFor(t *testing.T) {
	for _, sep := range []string{"====", "%%"} {
		for _, first := range []string{"a", "a\nb"} {
			for _, second := range []string{"", "c", "c\n\nd"} {
				for count := 1; count <= 6; count++ {
					var input string
					var given []string
					for i := range count {
						// No two pairs may have the same old block.
						text := fmt.Sprint(first, i)
						if i%2 == 1 {
							text = second
						}
						given = append(given, text)
						if text != "" {
							text += "\n"
						}
						input += text + sep + "\n"
					}
					var pairs pairsEdit
					for i := 0; i+1 < count; i += 2 {
						pairs = append(pairs, blocksOf(given[i], given[i+1]))
					}
					for _, tt := range []struct {
						args cliArgs
						ok   bool
						want func() edit
					}{
						{cliArgs{expected: 3}, count == 2, func() edit { return countedEdit{blocksOf(given[0], given[1]), 3} }},
						{cliArgs{pairs: true}, count%2 == 0, func() edit { return pairs }},
						// The end block is the second, which cannot be empty.
						{cliArgs{rangeMode: true}, count == 3 && second != "", func() edit { return rangeOf(given[0], given[1], given[2]) }},
					} {
						tt.args.separator = sep
						got, err := parseEdit(tt.args, []byte(input))
						if (err == nil) != tt.ok {
							t.Fatalf("%q, %+v: err = %v", input, tt.args, err)
						}
						if tt.ok && fmt.Sprintf("%T %q", got, got) != fmt.Sprintf("%T %q", tt.want(), tt.want()) {
							t.Fatalf("%q, %+v: %q, want %q", input, tt.args, got, tt.want())
						}
					}
				}
			}
		}
	}
}

// Every occurrence is replaced when there are as many as expected, and
// nothing is otherwise.
func TestACountedEditReplacesAllOrRefuses(t *testing.T) {
	for _, file := range planFiles() {
		for _, old := range planOlds {
			for _, new := range planNews {
				for expected := 1; expected <= 3; expected++ {
					p := planOf(t, countedEdit{blocksOf(old, new), expected}, file)
					if p.refused != (strings.Count(file, old) != expected) {
						t.Fatalf("%q: %d of %q: %+v", file, expected, old, p)
					}
					// An empty new block also takes the line, which is
					// occur's to check.
					if want := strings.ReplaceAll(file, old, new); !p.refused && new != "" && string(p.content) != want {
						t.Fatalf("%q: %q to %q = %q, want %q", file, old, new, p.content, want)
					}
				}
			}
		}
	}
}

// The pairs are all made or none is, wherever they stand in the input. When
// one cannot be, every pair that fails by itself is named, and no other.
func TestPairsAreAllMadeOrEveryFailingOneIsNamed(t *testing.T) {
	made, overlapping := 0, 0
	for _, file := range planFiles() {
		for _, first := range planOlds {
			for _, second := range planOlds {
				if first == second {
					// parseEdit refuses these.
					continue
				}
				one, other := blocksOf(first, "x"), blocksOf(second, "y\nz")
				p := planOf(t, pairsEdit{one, other}, file)
				turned := planOf(t, pairsEdit{other, one}, file)
				if p.refused != turned.refused || string(p.content) != string(turned.content) {
					t.Fatalf("%q: %q, %q = %+v, the other way round %+v", file, first, second, p, turned)
				}
				failing := false
				for i, old := range []string{first, second} {
					fails := strings.Count(file, old) != 1
					failing = failing || fails
					if named := strings.Contains(p.report, fmt.Sprintf("sub1: f: pair %d: ", i+1)); named != fails {
						t.Fatalf("%q: %q, %q: report = %q", file, first, second, p.report)
					}
				}
				at, next := strings.Index(file, first), strings.Index(file, second)
				switch {
				case failing:
					if !p.refused {
						t.Fatalf("%q: %q, %q is not refused", file, first, second)
					}
				case at < next+len(second) && next < at+len(first):
					overlapping++
					if !p.refused || !strings.Contains(p.report, "pair 2 overlaps pair 1") {
						t.Fatalf("%q: %q, %q: %+v, want an overlap", file, first, second, p)
					}
				default:
					made++
					want := file[:at] + "x" + file[at+len(first):]
					if next > at {
						next += len("x") - len(first)
					}
					want = want[:next] + "y\nz" + want[next+len(second):]
					if p.refused || string(p.content) != want || strings.Count(p.report, "\n") != 1 {
						t.Fatalf("%q: %q, %q = %+v, want %q", file, first, second, p, want)
					}
				}
			}
		}
	}
	if made == 0 || overlapping == 0 {
		t.Fatalf("%d edits made, %d overlapping", made, overlapping)
	}
}

// A pair by itself does what the same blocks do without --pairs.
func TestASinglePairIsTheEditOfItsBlocks(t *testing.T) {
	for _, file := range planFiles() {
		for _, old := range planOlds {
			for _, new := range planNews {
				pair := planOf(t, pairsEdit{blocksOf(old, new)}, file)
				alone := planOf(t, countedEdit{blocksOf(old, new), 1}, file)
				if pair.refused != alone.refused || string(pair.content) != string(alone.content) {
					t.Fatalf("%q: %q to %q = %+v, without --pairs %+v", file, old, new, pair, alone)
				}
			}
		}
	}
}

// A stretch is replaced as it would be if it were written out in full as the
// old block, and only when its start is one place with an end after it.
func TestARangeIsTheEditOfItsWholeStretch(t *testing.T) {
	made := 0
	for _, file := range planFiles() {
		for _, start := range planOlds {
			for _, end := range planOlds {
				at := strings.Index(file, start)
				length := -1
				if strings.Count(file, start) == 1 {
					length = strings.Index(file[at+len(start):], end)
				}
				for _, new := range planNews {
					p := planOf(t, rangeOf(start, end, new), file)
					if p.refused != (length < 0) {
						t.Fatalf("%q: %q through %q: %+v", file, start, end, p)
					}
					if p.refused {
						continue
					}
					made++
					whole := file[at : at+len(start)+length+len(end)]
					want := planOf(t, countedEdit{blocksOf(whole, new), 1}, file)
					if string(p.content) != string(want.content) {
						t.Fatalf("%q: %q through %q to %q = %q, want %q", file, start, end, new, p.content, want.content)
					}
				}
			}
		}
	}
	if made == 0 {
		t.Fatal("no stretch was replaced")
	}
}

// withoutCRLFNote drops the CRLF note from each line of a report, and tells
// whether every line had it.
func withoutCRLFNote(report string) (string, bool) {
	lines := strings.Split(report, "\n")
	all := true
	for i, line := range lines {
		cut := strings.NewReplacer(" (CRLF)", "", "(CRLF; ", "(", "; CRLF", "").Replace(line)
		all = all && cut != line
		lines[i] = cut
	}
	return strings.Join(lines, "\n"), all
}

// A file that is CRLF throughout is edited as the same file with LF, and
// each replacement says so.
func TestAFileWithCRLFIsEditedAsTheOneWithLF(t *testing.T) {
	toCRLF := func(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }
	edits := everyEdit()
	for _, file := range planFiles() {
		if !strings.Contains(file, "\n") {
			continue
		}
		for _, e := range edits {
			lf, crlf := planOf(t, e, file), planOf(t, e, toCRLF(file))
			if crlf.refused != lf.refused || string(crlf.content) != toCRLF(string(lf.content)) {
				t.Fatalf("%q: %q: with CRLF %+v, with LF %+v", file, e, crlf, lf)
			}
			report, noted := withoutCRLFNote(crlf.report)
			if report != lf.report || noted == lf.refused {
				t.Fatalf("%q: %q: report with CRLF = %q, with LF %q", file, e, crlf.report, lf.report)
			}
		}
	}
}

// The blocks are converted only for a file whose every line break is CRLF,
// and never when any one of them holds a CR of its own.
func TestBlocksAreConvertedUnlessOneHoldsACR(t *testing.T) {
	files := map[string]bool{"": false, "a": false, "a\n": false, "a\r\n": true, "a\r\nb\r\n": true, "a\r\nb\n": false, "a\rb": false}
	texts := []string{"", "a", "a\nb", "a\r\nb", "\r"}
	for file, uniform := range files {
		if got := editsAsCRLF([]byte(file)); got != uniform {
			t.Errorf("%q with no block: %v", file, got)
		}
		for _, one := range texts {
			for _, two := range texts {
				for _, three := range texts {
					want := uniform && !strings.Contains(one+two+three, "\r")
					if got := editsAsCRLF([]byte(file), []byte(one), []byte(two), []byte(three)); got != want {
						t.Errorf("%q, %q, %q, %q: %v, want %v", file, one, two, three, got, want)
					}
				}
			}
		}
	}
}

func TestNotesOnPutCRLFBeforeTheOtherNotes(t *testing.T) {
	for _, file := range planFiles() {
		for _, old := range planOlds {
			for _, new := range planNews {
				plain := notesOn([]byte(file), []byte(old), []byte(new), false)
				noted := notesOn([]byte(file), []byte(old), []byte(new), true)
				if slices.Contains(plain, "CRLF") || !slices.Equal(noted, append([]string{"CRLF"}, plain...)) {
					t.Fatalf("%q: %q to %q: %q and %q", file, old, new, plain, noted)
				}
			}
		}
	}
}

func TestARefusalSaysEveryLineAndWritesNothing(t *testing.T) {
	for _, lines := range [][]string{{"a"}, {"a", "  b"}, {"a", "b", "a"}} {
		got := refusal(lines...)
		if !got.refused || got.content != nil || !reflect.DeepEqual(strings.Split(got.report, "\n"), lines) {
			t.Errorf("refusal(%q) = %+v", lines, got)
		}
	}
}

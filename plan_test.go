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

// modelFiles is every file of up to four of these pieces, which leaves some
// with one kind of line ending and some with several.
func modelFiles() []string {
	files := []string{""}
	from := 0
	for range 4 {
		to := len(files)
		for _, file := range files[from:to] {
			for _, piece := range []string{"a", "b", "\n", "\r\n", "\r"} {
				files = append(files, file+piece)
			}
		}
		from = to
	}
	return files
}

var (
	modelOlds = []string{"a", "b", "aa", "ab", "\n", "\n\n", "a\n", "\nb", "a\nb", "a\r\n", "\r"}
	modelNews = []string{"", "a", "x\n", "x\ny", "\r"}
)

// span is a part of a file and what is to stand in its place.
type span struct {
	from, to int
	new      string
}

// spansOf is where old stands in file, each to become new.
func spansOf(file, old, new string) []span {
	var spans []span
	for at := 0; ; {
		next := strings.Index(file[at:], old)
		if next < 0 {
			return spans
		}
		at += next + len(old)
		spans = append(spans, span{at - len(old), at, new})
	}
}

// rewritten is file with the spans replaced. One that is deleted from the
// start of a line to its end takes the line break with it, unless the next
// span has a part of that.
func rewritten(file string, spans []span) string {
	out, at := "", 0
	for i, s := range spans {
		out += file[at:s.from] + s.new
		at = s.to
		startsLine := s.from == 0 || file[s.from-1] == '\n'
		if s.new != "" || !startsLine || file[s.to-1] == '\n' {
			continue
		}
		for _, br := range []string{"\n", "\r\n"} {
			end := s.to + len(br)
			if strings.HasPrefix(file[s.to:], br) && (i+1 == len(spans) || spans[i+1].from >= end) {
				at = end
			}
		}
	}
	return out + file[at:]
}

// asWrittenIn gives the blocks the line endings they have in file: CRLF when
// all of its lines end with that and no block holds a CR.
func asWrittenIn(file string, blocks ...string) []string {
	lf := strings.Count(strings.ReplaceAll(file, "\r\n", ""), "\n")
	if !strings.Contains(file, "\r\n") || lf > 0 || strings.Contains(strings.Join(blocks, ""), "\r") {
		return blocks
	}
	out := make([]string, len(blocks))
	for i, b := range blocks {
		out[i] = strings.ReplaceAll(b, "\n", "\r\n")
	}
	return out
}

// checkModel holds a plan to the spans that are to be replaced, or to a
// refusal.
func checkModel(t *testing.T, e edit, file string, spans []span, refused bool) {
	t.Helper()
	p := planOf(t, e, file)
	if p.refused != refused {
		t.Fatalf("%q: %q: %+v, want refused = %v", file, e, p, refused)
	}
	if refused {
		return
	}
	if want := rewritten(file, spans); string(p.content) != want {
		t.Fatalf("%q: %q = %q, want %q", file, e, p.content, want)
	}
}

// Every occurrence is replaced when there are as many as expected, and
// nothing is otherwise.
func TestACountedEditReplacesAllOrRefuses(t *testing.T) {
	for _, file := range modelFiles() {
		for _, old := range modelOlds {
			for _, new := range modelNews {
				b := asWrittenIn(file, old, new)
				spans := spansOf(file, b[0], b[1])
				for expected := 1; expected <= 3; expected++ {
					checkModel(t, countedEdit{blocksOf(old, new), expected}, file, spans, len(spans) != expected)
				}
			}
		}
	}
}

// Pairs change the file as it is, all at once, and only when each has one
// place of its own.
func TestPairsReplaceTheirPlacesInTheFileAsItIs(t *testing.T) {
	for _, file := range modelFiles() {
		for _, first := range modelOlds {
			for _, second := range modelOlds {
				if first == second {
					// parseEdit refuses these.
					continue
				}
				for i, new := range modelNews {
					other := modelNews[(i+1)%len(modelNews)]
					if i%2 == 1 {
						other = ""
					}
					b := asWrittenIn(file, first, new, second, other)
					one, two := spansOf(file, b[0], b[1]), spansOf(file, b[2], b[3])
					spans := slices.Concat(one, two)
					slices.SortFunc(spans, func(a, b span) int { return a.from - b.from })
					refused := len(one) != 1 || len(two) != 1 || spans[0].to > spans[1].from
					checkModel(t, pairsEdit{blocksOf(first, new), blocksOf(second, other)}, file, spans, refused)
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

// A stretch goes from its start, which has to be one place, through the first
// end after it, and is replaced as a whole.
func TestARangeReplacesTheWholeStretch(t *testing.T) {
	for _, file := range modelFiles() {
		for _, start := range modelOlds {
			for _, end := range modelOlds {
				for _, new := range modelNews {
					b := asWrittenIn(file, start, end, new)
					spans := spansOf(file, b[0], b[2])
					refused := len(spans) != 1
					if !refused {
						ends := spansOf(file[spans[0].to:], b[1], "")
						refused = len(ends) == 0
						if !refused {
							spans[0].to += ends[0].to
						}
					}
					checkModel(t, rangeOf(start, end, new), file, spans, refused)
				}
			}
		}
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

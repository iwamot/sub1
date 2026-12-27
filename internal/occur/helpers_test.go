package occur

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestOffsetsAgreeWithAScanFromTheLeft(t *testing.T) {
	for _, content := range oracleContents() {
		for _, old := range oracleOlds() {
			if got, want := offsets(content, old), leftmost(content, old); !slices.Equal(got, want) {
				t.Fatalf("offsets(%q, %q) = %v, want %v", content, old, got, want)
			}
		}
	}
}

// A line break is an LF with the CR right before it, if any. A CR alone is
// none.
func TestLineBreakLenMeasuresTheBreakAtTheStart(t *testing.T) {
	for _, rest := range []string{"", "a", "\n", "\r", "\r\n", "a\n"} {
		for start, want := range map[string]int{"\n": 1, "\r\n": 2, "a": 0, " \n": 0, "\ra": 0, "\r\r\n": 0} {
			if got := lineBreakLen([]byte(start + rest)); got != want {
				t.Errorf("lineBreakLen(%q) = %d, want %d", start+rest, got, want)
			}
		}
	}
	if got := lineBreakLen(nil); got != 0 {
		t.Errorf("lineBreakLen of nothing = %d", got)
	}
}

func TestIsIdentOfEveryByte(t *testing.T) {
	for c := range 256 {
		if got := isIdent(byte(c)); got != identByte(byte(c)) {
			t.Errorf("isIdent(%q) = %v", byte(c), got)
		}
	}
}

func TestIsBlankOfEveryByte(t *testing.T) {
	for c := range 256 {
		if got := isBlank(byte(c)); got != (c == ' ' || c == '\t') {
			t.Errorf("isBlank(%q) = %v", byte(c), got)
		}
	}
}

func TestWithoutLineEndingDropsOneCRAtTheEnd(t *testing.T) {
	for _, line := range []string{"", "a", "\ra", "a\r", "a b"} {
		if got := withoutLineEnding([]byte(line + "\r")); string(got) != line {
			t.Errorf("withoutLineEnding(%q) = %q", line+"\r", got)
		}
		if !strings.HasSuffix(line, "\r") {
			if got := withoutLineEnding([]byte(line)); string(got) != line {
				t.Errorf("withoutLineEnding(%q) = %q", line, got)
			}
		}
	}
}

// One is told from every other count, zero included.
func TestMatchesAgreesWithTheCount(t *testing.T) {
	for _, n := range []int{0, 1, 2, 11, 120} {
		want := fmt.Sprintf("%d matches start", n)
		if n == 1 {
			want = "1 match starts"
		}
		if got := matches(n, "starts", "start"); got != want {
			t.Errorf("matches(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestPluralAgreesWithTheCount(t *testing.T) {
	for _, noun := range []string{"tab", "space"} {
		for n, want := range map[int]string{0: "0 " + noun + "s", 1: "1 " + noun, 2: "2 " + noun + "s", 11: "11 " + noun + "s"} {
			if got := plural(n, noun); got != want {
				t.Errorf("plural(%d, %q) = %q, want %q", n, noun, got, want)
			}
		}
	}
}

func TestTimesSaysOnceForOne(t *testing.T) {
	for n, want := range map[int]string{0: "0 times", 1: "once", 2: "2 times", 11: "11 times"} {
		if got := times(n); got != want {
			t.Errorf("times(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestLineListNamesEveryLine(t *testing.T) {
	for _, f := range foundLines[1:] {
		if got := lineList(f.lines); got != f.list {
			t.Errorf("lineList(%v) = %q, want %q", f.lines, got, f.list)
		}
	}
}

func TestDifferLinesAgreesWithHowManyThereAre(t *testing.T) {
	for a := 1; a <= 12; a++ {
		if got, want := differLines([]int{a}), fmt.Sprintf("line %d differs", a); got != want {
			t.Errorf("differLines = %q, want %q", got, want)
		}
		if got, want := differLines([]int{a, a + 3}), fmt.Sprintf("lines %d and %d differ", a, a+3); got != want {
			t.Errorf("differLines = %q, want %q", got, want)
		}
	}
}

// Every set of the first seven lines reads back from the runs it is written
// in.
func TestLineRunsReadBackAsTheLines(t *testing.T) {
	for mask := 1; mask < 1<<7; mask++ {
		var lines []int
		for i := range 7 {
			if mask>>i&1 == 1 {
				lines = append(lines, 8+i)
			}
		}
		if got := expand(t, lineRuns(lines)); !slices.Equal(got, lines) {
			t.Errorf("lineRuns(%v) = %q", lines, lineRuns(lines))
		}
	}
}

// The report has the count, the lines when there are any, what was expected,
// and the tail as it was given.
func TestMismatchLineHoldsItsParts(t *testing.T) {
	for _, f := range foundLines {
		for _, noun := range []string{"old block", "start block"} {
			for _, expected := range []int{1, 3} {
				for _, tail := range []string{"", "; do this"} {
					count := map[int]string{0: "0 times", 1: "once", 2: "2 times", 3: "3 times", 4: "4 times"}[len(f.lines)]
					if f.list != "" {
						count += " (" + f.list + ")"
					}
					want := fmt.Sprintf("p: %s found %s, expected %d%s", noun, count, expected, tail)
					if got := mismatch("p", noun, f.lines, expected, tail); got != want {
						t.Errorf("mismatch(%v) = %q, want %q", f.lines, got, want)
					}
				}
			}
		}
	}
}

// Too many can be narrowed or all replaced, too few can be accepted, and none
// has only the file to go back to. A hint stands in for reading the file.
func TestRemedyNamesTheWaysOutThatApply(t *testing.T) {
	for found := range 5 {
		for expected := 1; expected <= 5; expected++ {
			if found == expected {
				continue
			}
			for _, hinted := range []bool{false, true} {
				got := remedy(found, expected, hinted)
				says := func(part string) bool { return strings.Contains(got, part) }
				if says("read the file again") != (found < expected && !hinted) ||
					says(fmt.Sprintf("match only %d,", expected)) != (found > expected) ||
					says(fmt.Sprintf("pass -n %d", found)) != (found > 0) ||
					says(fmt.Sprintf("replace all %d", found)) != (found > expected) ||
					says("no similar text found") != (found == 0 && !hinted) ||
					got != "" && !strings.HasPrefix(got, "; ") {
					t.Errorf("remedy(%d, %d, %v) = %q", found, expected, hinted, got)
				}
			}
		}
	}
}

// blankRuns are runs of spaces and tabs, none included, with their words.
var blankRuns = append([]struct{ run, words string }{{"", ""}}, blanks...)

func TestDescribeRunCountsWhatTheRunHolds(t *testing.T) {
	for _, b := range blanks {
		if got := describeRun([]byte(b.run)); got != b.words {
			t.Errorf("describeRun(%q) = %q, want %q", b.run, got, b.words)
		}
	}
}

func TestDescribeTrailingNamesNoRunToo(t *testing.T) {
	for _, b := range blankRuns {
		if got, want := describeTrailing([]byte(b.run)), or(b.words, "no trailing whitespace"); got != want {
			t.Errorf("describeTrailing(%q) = %q, want %q", b.run, got, want)
		}
	}
}

func TestDescribeIndentNamesNoRunToo(t *testing.T) {
	for _, b := range blankRuns {
		if got, want := describeIndent([]byte(b.run)), or(b.words, "no indentation"); got != want {
			t.Errorf("describeIndent(%q) = %q, want %q", b.run, got, want)
		}
	}
}

func or(words, none string) string {
	if words == "" {
		return none
	}
	return words
}

// lineCores are texts that neither start nor end with whitespace.
var lineCores = []string{"a", "a b", "x\t y", "\r"}

func TestTrailingIsTheRunAtTheEnd(t *testing.T) {
	for _, lead := range blankRuns {
		for _, core := range lineCores {
			for _, trail := range blankRuns {
				if got := trailing([]byte(lead.run + core + trail.run)); string(got) != trail.run {
					t.Errorf("trailing(%q) = %q", lead.run+core+trail.run, got)
				}
			}
		}
	}
}

func TestIndentIsTheRunAtTheStart(t *testing.T) {
	for _, lead := range blankRuns {
		for _, core := range append([]string{""}, lineCores...) {
			line := lead.run + core
			if core != "" {
				line += "  "
			}
			if got := indent([]byte(line)); string(got) != lead.run {
				t.Errorf("indent(%q) = %q", line, got)
			}
		}
	}
}

// spacedTexts are two lines, each with a run at its start, one inside and one
// at its end, given as a function of what stands for each run.
func spacedTexts(check func(text func(lead, inner, trail func(string) string) string)) {
	for _, lead := range blankRuns {
		for _, inner := range blanks {
			for _, trail := range blankRuns {
				check(func(l, i, t func(string) string) string {
					return l(lead.run) + "a" + i(inner.run) + "b" + t(trail.run) + "\n" + l(trail.run) + "c" + i(inner.run) + "\r" + t(lead.run)
				})
			}
		}
	}
}

func asIs(run string) string   { return run }
func nothing(string) string    { return "" }
func oneSpace(r string) string { return strings.Repeat(" ", min(len(r), 1)) }

func TestTrailingWhitespaceDropsOnlyTheRunsAtTheEnds(t *testing.T) {
	spacedTexts(func(text func(l, i, t func(string) string) string) {
		given := []byte(text(asIs, asIs, asIs))
		if got, want := trailingWhitespace(given), text(asIs, asIs, nothing); string(got) != want {
			t.Errorf("trailingWhitespace(%q) = %q, want %q", given, got, want)
		}
	})
}

func TestLeadingWhitespaceDropsOnlyTheRunsAtTheStarts(t *testing.T) {
	spacedTexts(func(text func(l, i, t func(string) string) string) {
		given := []byte(text(asIs, asIs, asIs))
		if got, want := leadingWhitespace(given), text(nothing, asIs, asIs); string(got) != want {
			t.Errorf("leadingWhitespace(%q) = %q, want %q", given, got, want)
		}
	})
}

func TestInnerWhitespaceMakesEveryRunOneSpace(t *testing.T) {
	spacedTexts(func(text func(l, i, t func(string) string) string) {
		given := []byte(text(asIs, asIs, asIs))
		if got, want := innerWhitespace(given), text(oneSpace, oneSpace, oneSpace); string(got) != want {
			t.Errorf("innerWhitespace(%q) = %q, want %q", given, got, want)
		}
	})
}

// Every line goes through the function on its own, without its line break,
// and the line breaks stay.
func TestMapLinesLeavesTheLineBreaks(t *testing.T) {
	for _, lines := range lineSequences([]string{"", "a", "b\r"}, 1, 4) {
		var want []string
		for _, line := range lines {
			want = append(want, "<"+line+">")
		}
		given := strings.Join(lines, "\n")
		got := mapLines([]byte(given), func(line []byte) []byte { return slices.Concat([]byte("<"), line, []byte(">")) })
		if string(got) != strings.Join(want, "\n") {
			t.Errorf("mapLines(%q) = %q, want %q", given, got, strings.Join(want, "\n"))
		}
	}
}

// The runs returned are the first two at the same place that differ, whatever
// comes before and after them.
func TestDifferingRunsAreTheFirstThatDiffer(t *testing.T) {
	for _, a := range blanks {
		for _, b := range blanks {
			if a.run == b.run {
				continue
			}
			for _, before := range []string{"", "x", "x \ty"} {
				for _, after := range []string{"", "z", "z\tw"} {
					lineA, lineB := before+a.run+after, before+b.run+after+strings.Repeat(" ", strings.Count(after, "\t"))
					gotA, gotB := differingRuns([]byte(lineA), []byte(lineB))
					if string(gotA) != a.run || string(gotB) != b.run {
						t.Errorf("differingRuns(%q, %q) = %q, %q; want %q, %q", lineA, lineB, gotA, gotB, a.run, b.run)
					}
				}
			}
		}
	}
}

// The region is as many lines as old has, from the line given.
func TestRegionTakesTheLinesOldCovers(t *testing.T) {
	file := []string{"a", "", "c", "d\r", "e"}
	for from := range file {
		for size := 1; from+size <= len(file); size++ {
			old := strings.Split(strings.Repeat("o\n", size-1)+"o", "\n")
			oldLines, fileLines := region([]byte(strings.Join(file, "\n")), []byte(strings.Join(old, "\n")), from+1)
			if !equalLines(oldLines, old) || !equalLines(fileLines, file[from:from+size]) {
				t.Errorf("region of %d lines from %d = %q, %q", size, from+1, oldLines, fileLines)
			}
		}
	}
}

func equalLines(got [][]byte, want []string) bool {
	return slices.EqualFunc(got, want, func(a []byte, b string) bool { return string(a) == b })
}

// describeCases calls check with a file and a block that are the same but
// for the runs of one line, and where that line is. The lines before it have
// shared as their run on both sides.
func describeCases(write func(text, run string) string, runs []struct{ run, words string }, check func(content, old string, line, at int, inFile, inOld string)) {
	for above := range 3 {
		for at := range 3 {
			for _, f := range runs {
				for _, o := range runs {
					if f.run == o.run {
						continue
					}
					content, old := strings.Repeat("x\n", above), ""
					for i := range 3 {
						inFile, inOld := " ", " "
						if i == at {
							inFile, inOld = f.run, o.run
						}
						content += write("t", inFile) + "\n"
						old += write("t", inOld) + "\n"
					}
					check(content, strings.TrimSuffix(old, "\n"), above+1, at, f.words, o.words)
				}
			}
		}
	}
}

func TestDescribeTrailingWhitespaceNamesTheFirstLineThatDiffers(t *testing.T) {
	describeCases(func(text, run string) string { return text + run }, blankRuns, func(content, old string, line, at int, inFile, inOld string) {
		want := fmt.Sprintf("file line %d ends with %s, NOUN line %d with %s", line+at, or(inFile, "no trailing whitespace"), at+1, or(inOld, "no trailing whitespace"))
		if got := describeTrailingWhitespace([]byte(content), []byte(old), line, "NOUN"); got != want {
			t.Errorf("describeTrailingWhitespace(%q, %q) = %q, want %q", content, old, got, want)
		}
	})
}

func TestDescribeLeadingWhitespaceNamesTheFirstLineThatDiffers(t *testing.T) {
	describeCases(func(text, run string) string { return run + text }, blankRuns, func(content, old string, line, at int, inFile, inOld string) {
		want := fmt.Sprintf("file line %d starts with %s, NOUN line %d with %s", line+at, or(inFile, "no indentation"), at+1, or(inOld, "no indentation"))
		if got := describeLeadingWhitespace([]byte(content), []byte(old), line, "NOUN"); got != want {
			t.Errorf("describeLeadingWhitespace(%q, %q) = %q, want %q", content, old, got, want)
		}
	})
}

func TestDescribeInnerWhitespaceNamesTheFirstRunThatDiffers(t *testing.T) {
	describeCases(func(text, run string) string { return text + " =" + run + text }, blanks, func(content, old string, line, at int, inFile, inOld string) {
		want := fmt.Sprintf("file line %d has %s where the NOUN has %s", line+at, inFile, inOld)
		if got := describeInnerWhitespace([]byte(content), []byte(old), line, "NOUN"); got != want {
			t.Errorf("describeInnerWhitespace(%q, %q) = %q, want %q", content, old, got, want)
		}
	})
}

// Of the lines the block covers, all but the last are named when they end
// with CRLF, by their number in the file and in the block.
func TestDescribeCRLFNamesTheLinesTheBlockRunsInto(t *testing.T) {
	const size = 5
	for mask := range 1 << size {
		var raw strings.Builder
		for i := range size {
			raw.WriteString("t")
			if mask>>i&1 == 1 {
				raw.WriteString("\r")
			}
			raw.WriteString("\n")
		}
		for from := range size {
			for covered := 1; from+covered <= size; covered++ {
				var want []int
				for i := range covered - 1 {
					if mask>>(from+i)&1 == 1 {
						want = append(want, i+1)
					}
				}
				old := strings.Repeat("t\n", covered-1) + "t"
				got := describeCRLF([]byte(raw.String()), []byte(old), from+1, "NOUN")
				if len(want) == 0 {
					if got != "" {
						t.Fatalf("describeCRLF(%q, %q, %d) = %q, want nothing", raw.String(), old, from+1, got)
					}
					continue
				}
				inFile, inOld, _ := strings.Cut(got, " with CRLF, NOUN ")
				inFile = strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(inFile, "file "), " end"), " ends")
				fileNums := expand(t, inFile)
				for i := range fileNums {
					fileNums[i] -= from
				}
				if !slices.Equal(fileNums, want) || !slices.Equal(expand(t, strings.TrimSuffix(inOld, " with LF")), want) {
					t.Fatalf("describeCRLF(%q, %q, %d) = %q, want lines %v", raw.String(), old, from+1, got, want)
				}
			}
		}
	}
}

// There is a line at every index of a file but for the empty text after its
// last line break.
func TestFileLineIsThereForTheLinesOfTheFile(t *testing.T) {
	for _, texts := range lineSequences([]string{"a", ""}, 1, 4) {
		content := []byte(strings.Join(texts, "\n"))
		count := bytes.Count(content, newline)
		if texts[len(texts)-1] != "" {
			count++
		}
		for i := -2; i <= len(texts)+1; i++ {
			got, ok := fileLine(bytes.Split(content, newline), i)
			if ok != (i >= 0 && i < count) || ok && string(got) != texts[i] {
				t.Errorf("fileLine of %q at %d = %q, %v", content, i, got, ok)
			}
		}
	}
}

// The run reported is the longest there is, the first of them in the file and
// then in the block, unless it is a single line.
func TestRunHintFindsTheLongestRun(t *testing.T) {
	for _, file := range lineSequences([]string{"a", "b", "xa"}, 1, 4) {
		for _, old := range lineSequences([]string{"a", "b", "c"}, 1, 4) {
			size, inFile, inOld := longestRun(file, old)
			if size == len(old) {
				continue // the block is in the file
			}
			line, note := runHint([]byte(strings.Join(file, "\n")), []byte(strings.Join(old, "\n")), "NOUN")
			if size < 2 {
				if line != 0 || note != "" {
					t.Fatalf("runHint(%q, %q) = %d, %q; want nothing", file, old, line, note)
				}
				continue
			}
			want := fmt.Sprintf("lines %d-%d of the NOUN match file lines %d-%d; line", inOld+1, inOld+size, inFile+1, inFile+size)
			if line != inFile+1 || !strings.HasPrefix(note, want) {
				t.Fatalf("runHint(%q, %q) = %d, %q; want %d, %q", file, old, line, note, inFile+1, want)
			}
		}
	}
}

// The line reported is the first of those that carry most of the block, when
// that is 8 bytes and half of the block.
func TestClosestLineCarriesTheMost(t *testing.T) {
	lines := []string{"", "aaaaaaaabbbb", "aaaaaaa", "aaaaaaaa", "xaaaaaaaabbbbbbbb"}
	for _, old := range []string{"aaaaaaaacccccccc", "aaaaaaaaccccccccc", "aaaaaaaacccccccccc", "aaaaaaaxbbbbbbbb", "aaaaaaaab", "aaaaaax", "aaaaaaaac\nb"} {
		for _, file := range lineSequences(lines, 1, 3) {
			best, at := 0, 0
			for i, line := range file {
				if score := bestOverlap(line, old); score > best {
					best, at = score, i+1
				}
			}
			line, note := closestLine([]byte(strings.Join(file, "\n")), []byte(old))
			if strings.Contains(old, "\n") || best < 8 || best < len(old)/2 {
				if line != 0 || note != "" {
					t.Fatalf("closestLine(%q, %q) = %d, %q; want nothing", file, old, line, note)
				}
			} else if want := fmt.Sprintf("the closest line is file line %d: %q", at, file[at-1]); line != at || note != want {
				t.Fatalf("closestLine(%q, %q) = %d, %q; want %d, %q", file, old, line, note, at, want)
			}
		}
	}
}

func TestCommonPrefixIsTheLongestSharedStart(t *testing.T) {
	for _, a := range texts("ab", 4) {
		for _, b := range texts("ab", 4) {
			n := commonPrefix([]byte(a), []byte(b))
			if n > min(len(a), len(b)) || a[:n] != b[:n] || n < min(len(a), len(b)) && a[n] == b[n] {
				t.Errorf("commonPrefix(%q, %q) = %d", a, b, n)
			}
		}
	}
}

func TestCommonSuffixIsTheLongestSharedEnd(t *testing.T) {
	for _, a := range texts("ab", 4) {
		for _, b := range texts("ab", 4) {
			n := commonSuffix([]byte(a), []byte(b))
			if n > min(len(a), len(b)) || a[len(a)-n:] != b[len(b)-n:] || n < min(len(a), len(b)) && a[len(a)-n-1] == b[len(b)-n-1] {
				t.Errorf("commonSuffix(%q, %q) = %d", a, b, n)
			}
		}
	}
}

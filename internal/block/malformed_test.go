package block

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// facts is what a caller can count in the input it wrote.
type facts struct {
	lines  []string
	seps   int  // lines equal to the separator
	closed bool // the last line is one
	near   int  // 1-based first line that is one but for trailing blanks, or 0
	after  int  // lines after the second separator
}

func factsOf(input, sep string) facts {
	f := facts{lines: strings.Split(strings.TrimSuffix(input, "\n"), "\n")}
	for i, line := range f.lines {
		f.closed = line == sep
		switch {
		case line == sep:
			f.seps++
			if f.seps == 2 {
				f.after = len(f.lines) - 1 - i
			}
		case f.near == 0 && strings.HasPrefix(line, sep) && strings.Trim(line[len(sep):], " \t") == "":
			f.near = i + 1
		}
	}
	return f
}

// malformedInputs are every input of up to six lines over a text line, a
// blank line, the separator, the separator with a space after it, and the separator the messages suggest first, with and without the final
// line break; and longer ones that hold every fixed suggestion.
func malformedInputs(sep string) []string {
	out := []string{"", "\n"}
	frontier := []string{""}
	for range 6 {
		var next []string
		for _, s := range frontier {
			for _, line := range []string{"a", "", sep, sep + " ", "%%%%"} {
				next = append(next, s+line+"\n")
			}
		}
		out = append(out, next...)
		frontier = next
	}
	for _, line := range []string{sep + "\t", sep + " \t"} {
		out = append(out, "a\n"+line+"\nb\n"+sep+"\n", "a\n"+sep+"\nb\n"+line+"\n", "a\n"+line+"\nb\n"+line+"\n")
	}
	r, _ := utf8.DecodeLastRuneInString(sep)
	last := string(r)
	for _, held := range []string{"%%%%\n@@@@\n", "%%%%\n@@@@\n####\n", "%%%%\n@@@@\n####\n" + sep + last + "\n"} {
		for _, tail := range []string{"", "d\n", "d\n" + sep + "\n"} {
			out = append(out, "a\n"+sep+"\n"+held+"b\n"+sep+"\nc\n"+sep+"\n"+tail)
		}
	}
	for _, s := range slices.Clone(out) {
		if before, ok := strings.CutSuffix(s, "\n"); ok {
			out = append(out, before)
		}
	}
	return out
}

// kind is one way an input can be malformed: when it applies, and what the
// caller is then told.
type kind struct {
	applies bool
	message string
}

// checkMalformed holds err against the one kind that applies to the input,
// or against nil when none does. The kinds exclude one another.
func checkMalformed(t *testing.T, input string, err error, kinds []kind) (malformed bool) {
	t.Helper()
	var want []string
	for _, k := range kinds {
		if k.applies {
			want = append(want, k.message)
		}
	}
	switch {
	case len(want) > 1:
		t.Fatalf("%q: several kinds apply: %q", input, want)
	case len(want) == 1 && (err == nil || err.Error() != want[0]):
		t.Fatalf("%q: err = %v, want %q", input, err, want[0])
	}
	return len(want) == 1
}

// suggested is the separator a message should name for lines, found by
// trying the ones that may be named in the order they are preferred.
func suggested(lines []string, sep string) string {
	last, _ := utf8.DecodeLastRuneInString(sep)
	candidates := []string{"%%%%", "@@@@", "####"}
	for n := 1; n <= len(lines)+1; n++ {
		candidates = append(candidates, sep+strings.Repeat(string(last), n))
	}
	for _, c := range candidates {
		if !slices.Contains(lines, c) {
			return c
		}
	}
	return ""
}

var malformedSeps = []string{"====", "——"}

// An input that does not hold exactly two separator lines, the last one
// closing it, is refused with what it holds and what to change. Any other
// input is two blocks, which say the input again when they are put back
// together.
func TestSplitSaysWhatIsWrongWithTheSeparators(t *testing.T) {
	for _, sep := range malformedSeps {
		for _, input := range malformedInputs(sep) {
			f := factsOf(input, sep)
			near := f.near > 0 && (!f.closed || f.seps == 1)
			free := suggested(f.lines, sep)
			noun := "lines"
			if f.after == 1 {
				noun = "line"
			}
			given := []byte(input)
			got, err := Split(given, []byte(sep))
			if string(given) != input {
				t.Fatalf("%q: input was changed", input)
			}
			if checkMalformed(t, input, err, []kind{
				{input == "", "no input on stdin; pass the old and new blocks as a heredoc (see --help)"},
				{near, fmt.Sprintf("line %d looks like %q but has trailing whitespace; remove the spaces or tabs after it", f.near, sep)},
				{input != "" && !near && f.seps == 0, fmt.Sprintf("no %q line found; if a content line equals the heredoc terminator, use another terminator", sep)},
				{!near && !f.closed && f.seps == 1, fmt.Sprintf("input ended before the second %q line; write a %q line after the new block, or if a content line equals the heredoc terminator, use another terminator", sep, sep)},
				{!near && !f.closed && f.seps == 2, fmt.Sprintf("content after the closing %q line; remove the %d %s after it", sep, f.after, noun)},
				{!near && f.closed && f.seps == 1, fmt.Sprintf("only one %q line; an empty new block still takes two %q lines after the old block", sep, sep)},
				{!near && f.seps > 2, fmt.Sprintf("found %d %q lines, expected 2; a content line equals %q, so pass -d '%s' and write %s on both separator lines", f.seps, sep, sep, free, free)},
			}) {
				continue
			}
			first := slices.Index(f.lines, sep)
			oldText, newText := strings.Join(f.lines[:first], "\n"), strings.Join(f.lines[first+1:len(f.lines)-1], "\n")
			if checkMalformed(t, input, err, []kind{
				{oldText == "", fmt.Sprintf("old block is empty; put at least one line before the first %q line", sep)},
				{oldText != "" && oldText == newText, "old and new blocks are identical"},
			}) {
				continue
			}
			if err != nil || string(got.Old) != oldText || string(got.New) != newText {
				t.Fatalf("%q: Split = %q, %v; want %q / %q", input, got, err, oldText, newText)
			}
		}
	}
}

// With --pairs, an input is refused unless a separator line closes it and
// the separators come in twos.
func TestSplitPairsSaysWhatIsWrongWithTheSeparators(t *testing.T) {
	accepted := 0
	for _, sep := range malformedSeps {
		for _, input := range malformedInputs(sep) {
			f := factsOf(input, sep)
			near := !f.closed && f.near > 0
			free := suggested(f.lines, sep)
			pairs, err := SplitPairs([]byte(input), []byte(sep))
			if checkMalformed(t, input, err, []kind{
				{input == "", "no input on stdin; pass the old and new blocks as a heredoc (see --help)"},
				{near, fmt.Sprintf("line %d looks like %q but has trailing whitespace; remove the spaces or tabs after it", f.near, sep)},
				{input != "" && !near && f.seps == 0, fmt.Sprintf("no %q line found; if a content line equals the heredoc terminator, use another terminator", sep)},
				{!near && !f.closed && f.seps > 0, fmt.Sprintf("input does not end with a %q line; if a content line equals the heredoc terminator, use another terminator", sep)},
				{f.closed && f.seps%2 == 1, fmt.Sprintf("found %d %q lines, expected an even number with --pairs, two for each pair; if a content line equals %q, pass -d '%s' and write %s on every separator line", f.seps, sep, sep, free, free)},
			}) {
				continue
			}
			// What is left to refuse is a pair, which names itself.
			if err != nil {
				if !strings.HasPrefix(err.Error(), "pair ") {
					t.Fatalf("%q: err = %v, want it to name a pair", input, err)
				}
				continue
			}
			accepted++
			if len(pairs) != f.seps/2 {
				t.Fatalf("%q: %d pairs from %d separators", input, len(pairs), f.seps)
			}
		}
	}
	if accepted == 0 {
		t.Fatal("no input was accepted")
	}
}

// With --range, an input is refused unless it holds exactly three separator
// lines, the last one closing it.
func TestSplitRangeSaysWhatIsWrongWithTheSeparators(t *testing.T) {
	accepted := 0
	for _, sep := range malformedSeps {
		for _, input := range malformedInputs(sep) {
			f := factsOf(input, sep)
			near := f.near > 0 && (!f.closed || f.seps < 3)
			free := suggested(f.lines, sep)
			got, err := SplitRange([]byte(input), []byte(sep))
			if checkMalformed(t, input, err, []kind{
				{input == "", "no input on stdin; pass the start, end and new blocks as a heredoc (see --help)"},
				{near, fmt.Sprintf("line %d looks like %q but has trailing whitespace; remove the spaces or tabs after it", f.near, sep)},
				{input != "" && !near && f.seps == 0, fmt.Sprintf("no %q line found; if a content line equals the heredoc terminator, use another terminator", sep)},
				{!near && !f.closed && f.seps > 0, fmt.Sprintf("input does not end with a %q line; if a content line equals the heredoc terminator, use another terminator", sep)},
				{!near && f.closed && f.seps < 3, fmt.Sprintf("found %d %q lines, expected 3 with --range: one after the start block, one after the end block, and one after the new block, even an empty one", f.seps, sep)},
				{f.closed && f.seps > 3, fmt.Sprintf("found %d %q lines, expected 3 with --range; if a content line equals %q, pass -d '%s' and write %s on every separator line", f.seps, sep, sep, free, free)},
			}) {
				continue
			}
			if err != nil {
				if !strings.Contains(err.Error(), "block is empty") {
					t.Fatalf("%q: err = %v, want it to name an empty block", input, err)
				}
				continue
			}
			accepted++
			for _, b := range [][]byte{got.Start, got.End, got.New} {
				if !bytes.Contains([]byte(input), b) || holdsLine(string(b), sep) {
					t.Fatalf("%q: SplitRange = %q", input, got)
				}
			}
		}
	}
	if accepted == 0 {
		t.Fatal("no input was accepted")
	}
}

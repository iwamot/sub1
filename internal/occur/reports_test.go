package occur

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// foundLines are lists of lines a block may be found on, with how a report
// writes them.
var foundLines = []struct {
	lines []int
	list  string
}{
	{nil, ""},
	{[]int{7}, "line 7"},
	{[]int{1, 3}, "lines 1, 3"},
	{[]int{1, 3, 4}, "lines 1, 3, 4"},
	{[]int{2, 2, 9, 10}, "lines 2, 2, 9, 10"},
}

// A pair has to be found once, so its report says how many times it was found
// instead and offers -n only for a call of its own. A hint to follow takes the
// place of reading the file again.
func TestPairMismatchOffersACallOfItsOwn(t *testing.T) {
	for _, f := range foundLines {
		n := len(f.lines)
		if n == 1 {
			continue
		}
		for _, hinted := range []bool{false, true} {
			want := "f.txt: pair 2: old block found 0 times, expected 1"
			switch {
			case n > 0:
				want = fmt.Sprintf("f.txt: pair 2: old block found %d times (%s), expected 1; widen the old block to match only 1, or replace all %d in a call of its own with -n %d", n, f.list, n, n)
			case !hinted:
				want += "; no similar text found, read the file again"
			}
			if got := PairMismatch("f.txt: pair 2", f.lines, hinted); got != want {
				t.Errorf("PairMismatch(%v, %v) = %q, want %q", f.lines, hinted, got, want)
			}
		}
	}
}

// A start block has to be found once, so its report says how many times it
// was found instead and never offers -n.
func TestStartMismatchOffersOnlyAWiderBlock(t *testing.T) {
	for _, f := range foundLines {
		n := len(f.lines)
		if n == 1 {
			continue
		}
		for _, hinted := range []bool{false, true} {
			want := "f.txt: start block found 0 times, expected 1"
			switch {
			case n > 0:
				want = fmt.Sprintf("f.txt: start block found %d times (%s), expected 1; widen the start block to match only 1", n, f.list)
			case !hinted:
				want += "; no similar text found, read the file again"
			}
			if got := StartMismatch("f.txt", f.lines, hinted); got != want {
				t.Errorf("StartMismatch(%v, %v) = %q, want %q", f.lines, hinted, got, want)
			}
		}
	}
}

// The report of an end block names the line of the start block, and then
// what is known: where the end block occurs above it, or that nothing like it
// was found when no hint follows.
func TestEndMismatchSaysWhereTheEndBlockIs(t *testing.T) {
	for _, start := range []int{1, 7, 120} {
		for _, f := range foundLines {
			for _, hinted := range []bool{false, true} {
				want := fmt.Sprintf("f.txt: end block found 0 times after the start block (line %d)", start)
				if f.list != "" {
					want += "; it occurs before the start block, at " + f.list
				} else if !hinted {
					want += "; no similar text found, read the file again"
				}
				if got := EndMismatch("f.txt", start, f.lines, hinted); got != want {
					t.Errorf("EndMismatch(%d, %v, %v) = %q, want %q", start, f.lines, hinted, got, want)
				}
			}
		}
	}
}

// noteLists are the notes a summary may carry, with how they are joined.
var noteLists = []struct {
	notes  []string
	joined string
}{
	{nil, ""},
	{[]string{"CRLF"}, "CRLF"},
	{[]string{"CRLF", "1 match ends inside an identifier"}, "CRLF; 1 match ends inside an identifier"},
	{[]string{"a", "b", "c"}, "a; b; c"},
}

// A summary names every line, and the notes in one pair of parentheses when
// there are any.
func TestSummaryNamesTheLinesAndTheNotes(t *testing.T) {
	for _, f := range foundLines[1:] {
		for _, n := range noteLists {
			want := "f.txt: replaced at " + f.list
			if n.joined != "" {
				want += " (" + n.joined + ")"
			}
			if got := Summary("f.txt", f.lines, n.notes); got != want {
				t.Errorf("Summary(%v, %q) = %q, want %q", f.lines, n.notes, got, want)
			}
		}
	}
}

// A range summary names the first and the last line and how many there are,
// ahead of the notes, which it leaves as they were given.
func TestRangeSummaryCountsTheLines(t *testing.T) {
	for _, first := range []int{1, 5, 41} {
		for _, count := range []int{1, 2, 48} {
			for _, n := range noteLists {
				where, lines := fmt.Sprintf("lines %d-%d", first, first+count-1), strconv.Itoa(count)+" lines"
				if count == 1 {
					where, lines = fmt.Sprintf("line %d", first), "1 line"
				}
				want := "f.txt: replaced " + where + " (" + lines
				if n.joined != "" {
					want += "; " + n.joined
				}
				want += ")"
				saved := slices.Clone(n.notes)
				if got := RangeSummary("f.txt", first, first+count-1, n.notes); got != want {
					t.Errorf("RangeSummary(%d, %d, %q) = %q, want %q", first, first+count-1, n.notes, got, want)
				}
				if !slices.Equal(n.notes, saved) {
					t.Errorf("RangeSummary changed %q", saved)
				}
			}
		}
	}
}

// unquote reads the quoted file line s starts with, and returns the text it
// stands for, whether it was cut short, and what follows it.
func unquote(t *testing.T, s string) (text string, cut bool, rest string) {
	t.Helper()
	quoted, err := strconv.QuotedPrefix(s)
	if err != nil {
		t.Fatalf("no quoted line at the start of %q", s)
	}
	text, err = strconv.Unquote(quoted)
	if err != nil {
		t.Fatalf("%s does not unquote: %v", quoted, err)
	}
	rest, cut = strings.CutPrefix(s[len(quoted):], "...")
	return text, cut, rest
}

// quotes reports whether text, as unquote read it, stands for line: all of
// it, or its first 120 bytes when it is longer.
func quotes(text string, cut bool, line string) bool {
	if len(line) > 120 {
		return cut && text == line[:120]
	}
	return !cut && text == line
}

// A quoted line reads back as the line, or as its first 120 bytes with an
// ellipsis when it is longer, and shows no raw tab or control character.
func TestQuoteLineReadsBackAsTheLine(t *testing.T) {
	for _, unit := range []string{"a", "\t", "\r", " ", `"`, `\`, "\x00", "\xff", "é", "日", "value := 1 "} {
		for _, size := range []int{0, 1, 10, 119, 120, 121, 122, 240, 500} {
			line := strings.Repeat(unit, size)
			if len(line) > size {
				line = line[:size]
			}
			got := quoteLine([]byte(line))
			text, cut, rest := unquote(t, got)
			if rest != "" || !quotes(text, cut, line) {
				t.Errorf("quoteLine(%q) = %s", line, got)
			}
			if strings.ContainsAny(got, "\t\r\n\x00") {
				t.Errorf("quoteLine(%q) = %q shows a control character as it is", line, got)
			}
		}
	}
}

// numbers reads "line 3 " or "lines 3, 4 " from the start of s.
func numbers(t *testing.T, s string) (nums []int, rest string) {
	t.Helper()
	word, rest, _ := strings.Cut(s, " ")
	for more := true; more; {
		var num string
		num, rest, _ = strings.Cut(rest, " ")
		num, more = strings.CutSuffix(num, ",")
		n, err := strconv.Atoi(num)
		if err != nil {
			t.Fatalf("no line number in %q", s)
		}
		nums = append(nums, n)
	}
	if (word == "line") != (len(nums) == 1) || word != "line" && word != "lines" {
		t.Fatalf("%q with %d line numbers", word, len(nums))
	}
	return nums, rest
}

// Surroundings says something true about every line an occurrence starts on:
// the line before it reads as quoted when the occurrence starts the line, the
// line itself does when it does not, and the first line starts the file. Each
// line is named once, lines of which the same is true are named together, and
// nothing is said when there is only one line.
func TestSurroundingsAreTrueOfEveryPlace(t *testing.T) {
	contents := oracleContents()
	long := strings.Repeat("z", 130)
	for _, s := range []string{
		"a\nfoo\nb\nfoo\n", "foo\nx\nfoo\n", "a\nfoo\na\nfoo\n", "\tv = f(1)\n\tv = f(1)\n", "x = f(1)\ny = f(2)\n",
		"foo foo\nx\nfoo\n", "foo foo\n", "a\r\nfoo\r\nb\r\nfoo\r\n", "foo\r\nx foo\r\nx foo\r\n\r\nfoo",
		long + "\nfoo\n" + long + "\nfoo\n" + long + "foo\n", "a, line 2 follows \"b\"\nfoo\na\nfoo\n",
	} {
		contents = append(contents, []byte(s))
	}
	said := 0
	for _, content := range contents {
		for _, old := range append(oracleOlds(), []byte("f("), []byte("oo")) {
			saved := bytes.Clone(content)
			got := Surroundings(content, old)
			if !bytes.Equal(content, saved) {
				t.Fatalf("Surroundings changed %q", saved)
			}
			lines := strings.Split(string(content), "\n")
			starts := map[int]bool{} // line to whether its first occurrence starts it
			var want []int
			for _, pos := range leftmost(content, old) {
				line := 1 + bytes.Count(content[:pos], newline)
				if _, ok := starts[line]; !ok {
					starts[line] = pos == 0 || content[pos-1] == '\n'
					want = append(want, line)
				}
			}
			if len(want) < 2 {
				if got != "" {
					t.Fatalf("Surroundings(%q, %q) = %q with one place", content, old, got)
				}
				continue
			}
			said++
			var named, firsts []int
			phrases := map[string]bool{}
			for rest := got; ; {
				var nums []int
				nums, rest = numbers(t, rest)
				named = append(named, nums...)
				firsts = append(firsts, nums[0])
				var verb, text string
				var cut bool
				verb, rest, _ = strings.Cut(rest, " ")
				switch {
				case verb == "starts":
					rest, _ = strings.CutPrefix(rest, "the file")
					if !slices.Equal(nums, []int{1}) || !starts[1] {
						t.Fatalf("Surroundings(%q, %q) = %q: lines %v do not start the file", content, old, got, nums)
					}
				case verb == "follows" && len(nums) == 1, verb == "follow" && len(nums) > 1:
					text, cut, rest = unquote(t, rest)
					for _, n := range nums {
						if !starts[n] || n == 1 || !quotes(text, cut, strings.TrimSuffix(lines[n-2], "\r")) {
							t.Fatalf("Surroundings(%q, %q) = %q: line %d does not follow %q", content, old, got, n, text)
						}
					}
				case (verb == "sits" && len(nums) == 1 || verb == "sit" && len(nums) > 1) && strings.HasPrefix(rest, "in "):
					text, cut, rest = unquote(t, rest[len("in "):])
					for _, n := range nums {
						if starts[n] || !quotes(text, cut, strings.TrimSuffix(lines[n-1], "\r")) {
							t.Fatalf("Surroundings(%q, %q) = %q: line %d does not sit in %q", content, old, got, n, text)
						}
					}
				default:
					t.Fatalf("Surroundings(%q, %q) = %q: %q of lines %v", content, old, got, verb, nums)
				}
				phrase := fmt.Sprintf("%.2s %q %v", verb, text, cut)
				if phrases[phrase] {
					t.Fatalf("Surroundings(%q, %q) = %q says %s twice", content, old, got, phrase)
				}
				phrases[phrase] = true
				var more bool
				if rest, more = strings.CutPrefix(rest, ", "); more {
					continue
				}
				near, ok := strings.CutPrefix(rest, " (near ")
				if !ok || !strings.HasSuffix(near, ")") {
					t.Fatalf("Surroundings(%q, %q) = %q ends with %q", content, old, got, rest)
				}
				nums, _ = numbers(t, strings.TrimSuffix(near, ")"))
				if !slices.Equal(nums, want) {
					t.Fatalf("Surroundings(%q, %q) = %q, want it near %v", content, old, got, want)
				}
				break
			}
			if !slices.IsSorted(firsts) {
				t.Fatalf("Surroundings(%q, %q) = %q: the places are out of order", content, old, got)
			}
			slices.Sort(named)
			if !slices.Equal(named, want) {
				t.Fatalf("Surroundings(%q, %q) = %q names %v, want %v", content, old, got, named, want)
			}
		}
	}
	if said == 0 {
		t.Fatal("no places were told apart")
	}
}

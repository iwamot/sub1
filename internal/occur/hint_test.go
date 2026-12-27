package occur

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// blanks are runs of spaces and tabs with the words a hint has for them.
var blanks = []struct{ run, words string }{
	{" ", "1 space"},
	{"  ", "2 spaces"},
	{"    ", "4 spaces"},
	{"\t", "1 tab"},
	{"\t\t", "2 tabs"},
	{"\t ", "mixed tabs and spaces"},
	{" \t ", "mixed tabs and spaces"},
}

// spacing is one kind of place in a line where whitespace can differ: how a
// line is written with a run there, what a hint says about two runs that
// differ, and its words for no run at all, empty where there has to be one.
type spacing struct {
	name  string
	write func(text, run string) string
	says  string
	none  string
}

var spacings = []spacing{
	{"trailing", func(text, run string) string { return text + run },
		"file line %d ends with %s, old block line %d with %s", "no trailing whitespace"},
	{"leading", func(text, run string) string { return run + text },
		"file line %d starts with %s, old block line %d with %s", "no indentation"},
	{"inner", func(text, run string) string { return text + " =" + run + text },
		"file line %[1]d has %[2]s where the old block has %[4]s", ""},
}

// When a block is in the file but for one kind of whitespace, the hint names
// the first line where the two differ, says what each side has there, and
// names every line such a match starts on, whatever surrounds it. Lines before
// it that carry the same whitespace on both sides are passed over.
func TestHintNamesTheFirstWhitespaceThatDiffers(t *testing.T) {
	texts := []string{"foo", "bar", "baz"}
	checked := 0
	for _, sp := range spacings {
		runs := slices.Clone(blanks)
		if sp.none != "" {
			runs = append(runs, struct{ run, words string }{"", sp.none})
		}
		for size := 1; size <= len(texts); size++ {
			for at := range size {
				for _, inFile := range runs {
					for _, inOld := range runs {
						if inFile.run == inOld.run {
							continue
						}
						for _, shared := range []string{" ", "\t\t"} {
							var fileLines, oldLines []string
							for i, text := range texts[:size] {
								f, o := shared, shared
								if i == at {
									f, o = inFile.run, inOld.run
								}
								fileLines = append(fileLines, sp.write(text, f))
								oldLines = append(oldLines, sp.write(text, o))
							}
							region, old := strings.Join(fileLines, "\n"), strings.Join(oldLines, "\n")
							for _, tt := range []struct {
								content string
								line    int
								near    string
							}{
								{region + "\n", 1, "line 1"},
								{region, 1, "line 1"},
								{"x\n\n" + region + "\nend\n", 3, "line 3"},
								{region + "\n\n" + region + "\n", 1, fmt.Sprintf("lines 1, %d", size+2)},
							} {
								if strings.Contains(tt.content, old) {
									continue
								}
								checked++
								want := fmt.Sprintf(sp.says+" (near %s)", tt.line+at, inFile.words, at+1, inOld.words, tt.near)
								if got := Hint([]byte(tt.content), []byte(old)); got != want {
									t.Fatalf("%s: Hint(%q, %q) = %q, want %q", sp.name, tt.content, old, got, want)
								}
							}
						}
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no whitespace differed")
	}
}

// One line with whitespace in three places, tried with every run in each: a
// difference in one place is reported as that place, differences in several
// as the first of them, and none is reported where one side has no whitespace
// inside a line or in several places at once, which no amount of spacing
// explains.
func TestHintOnOneLineTellsThePlacesApart(t *testing.T) {
	outer := []string{"", " ", "\t"}
	inner := []string{" ", "\t", "  "}
	words := map[string]string{" ": "1 space", "\t": "1 tab", "  ": "2 spaces"}
	or := func(run, none string) string {
		if run == "" {
			return none
		}
		return words[run]
	}
	type line struct{ lead, mid, trail string }
	var all []line
	for _, lead := range outer {
		for _, mid := range inner {
			for _, trail := range outer {
				all = append(all, line{lead, mid, trail})
			}
		}
	}
	for _, f := range all {
		for _, o := range all {
			content, old := f.lead+"k"+f.mid+"v"+f.trail+"\n", o.lead+"k"+o.mid+"v"+o.trail
			if strings.Contains(content, old) {
				continue
			}
			lead, mid, trail := f.lead != o.lead, f.mid != o.mid, f.trail != o.trail
			// The end of the line needs no match when old has nothing there,
			// and its start none when old has text there.
			trailFits := !trail || o.trail == ""
			want := ""
			switch {
			case !lead && !mid:
				want = fmt.Sprintf("file line 1 ends with %s, old block line 1 with %s", or(f.trail, "no trailing whitespace"), or(o.trail, "no trailing whitespace"))
			case !mid && trailFits:
				want = fmt.Sprintf("file line 1 starts with %s, old block line 1 with %s", or(f.lead, "no indentation"), or(o.lead, "no indentation"))
			case (f.lead == "") != (o.lead == ""), f.trail == "" && o.trail != "":
			case lead:
				want = fmt.Sprintf("file line 1 has %s where the old block has %s", words[f.lead], words[o.lead])
			default:
				want = fmt.Sprintf("file line 1 has %s where the old block has %s", words[f.mid], words[o.mid])
			}
			if want != "" {
				want += " (near line 1)"
			}
			if got := Hint([]byte(content), []byte(old)); got != want {
				t.Errorf("Hint(%q, %q) = %q, want %q", content, old, got, want)
			}
		}
	}
}

// A block of spaces and tabs alone that the file has only inside and after
// text gets no hint: it says nothing about what was meant.
func TestHintSaysNothingAboutABlankBlockInsideLines(t *testing.T) {
	for _, old := range []string{" ", "\t", "  ", "\t "} {
		for _, content := range []string{"]a]b\n", "00\t\n", "a b\n", "a \tb\n", "a\nb \n", ""} {
			if strings.Contains(content, old) {
				continue
			}
			if got := Hint([]byte(content), []byte(old)); got != "" {
				t.Errorf("Hint(%q, %q) = %q, want none", content, old, got)
			}
		}
	}
}

// lineSequences are every sequence of min to max of the given lines.
func lineSequences(lines []string, min, max int) [][]string {
	var out [][]string
	frontier := [][]string{nil}
	for size := 1; size <= max; size++ {
		var next [][]string
		for _, s := range frontier {
			for _, line := range lines {
				next = append(next, append(slices.Clone(s), line))
			}
		}
		if size >= min {
			out = append(out, next...)
		}
		frontier = next
	}
	return out
}

// longestRun tries every length from the longest, every place in the file,
// and every place in old, in that order, and returns the first run of lines
// that are the same in both.
func longestRun(file, old []string) (size, inFile, inOld int) {
	for size = len(old); size > 0; size-- {
		for inFile = 0; inFile+size <= len(file); inFile++ {
			for inOld = 0; inOld+size <= len(old); inOld++ {
				if slices.Equal(file[inFile:inFile+size], old[inOld:inOld+size]) {
					return size, inFile, inOld
				}
			}
		}
	}
	return 0, 0, 0
}

// When a block of several lines differs in what it says, the hint names the
// longest run of its lines the file has, whole and in a row, and the lines
// next to the run that must differ, quoting the file line that faces the only
// one. A run of one line is not worth naming.
func TestHintNamesTheLongestRunOfLines(t *testing.T) {
	files := lineSequences([]string{"a", "b", "xa", "ab"}, 1, 4)
	files = append(files, lineSequences([]string{"a", "b", ""}, 1, 4)...)
	files = append(files, []string{"a", "b", "X", "", "a", "b", "c", "X"}, []string{"a", "X", "b", "c", "d"})
	olds := lineSequences([]string{"a", "b", "c"}, 2, 4)
	olds = append(olds, []string{"a", "", "c"}, []string{"a", "b", "a", "b", "c"}, []string{"c", "a", "b", "a", "b", "c"}, []string{"a", "b", "c", "a", "b"})
	named, quoted := 0, 0
	for _, fileLines := range files {
		for _, oldLines := range olds {
			for _, ending := range []string{"\n", ""} {
				content, old := strings.Join(fileLines, "\n")+ending, strings.Join(oldLines, "\n")
				if strings.Contains(content, old) {
					continue
				}
				got := Hint([]byte(content), []byte(old))
				size, inFile, inOld := longestRun(strings.Split(content, "\n"), oldLines)
				if size < 2 {
					if got != "" {
						t.Fatalf("Hint(%q, %q) = %q, want none", content, old, got)
					}
					continue
				}
				named++
				// Lines of the file, the empty text after its last line break
				// not being one.
				lines := strings.SplitAfter(content, "\n")
				if lines[len(lines)-1] == "" {
					lines = lines[:len(lines)-1]
				}
				before, after := inOld > 0, inOld+size < len(oldLines)
				differ, facing := "", -1
				switch {
				case before && after:
					differ = fmt.Sprintf("lines %d and %d differ", inOld, inOld+size+1)
				case before:
					differ, facing = fmt.Sprintf("line %d differs", inOld), inFile-1
				default:
					differ, facing = fmt.Sprintf("line %d differs", inOld+size+1), inFile+size
				}
				if facing >= 0 && facing < len(lines) {
					quoted++
					differ += fmt.Sprintf(": file line %d is %s", facing+1, strconv.Quote(strings.TrimSuffix(lines[facing], "\n")))
				}
				want := fmt.Sprintf("lines %d-%d of the old block match file lines %d-%d; %s (near line %d)",
					inOld+1, inOld+size, inFile+1, inFile+size, differ, inFile+1)
				if got != want {
					t.Fatalf("Hint(%q, %q) = %q, want %q", content, old, got, want)
				}
			}
		}
	}
	if named == 0 || quoted == 0 {
		t.Fatalf("%d runs named, %d of them with a quoted line; want both", named, quoted)
	}
}

// When a block of one line differs in what it says, the hint quotes the first
// of the lines that carry most of it, if that is at least 8 bytes and half of
// the block.
func TestHintQuotesTheLineThatCarriesMostOfTheBlock(t *testing.T) {
	far := "return x; " + strings.Repeat("z", 160) + "; y := f(notes)"
	lines := []string{
		"", "x", "\treturn fmt.Sprintf(lines)", "return fmt.Sprintf(line)", "value := compute(alpha)", "valve := compute(beta) // beta",
		"  return  1", "\tprint(x)", "y = 2;", "aaaaaaaabbbbbbbb", "abababababababab", "value := compute(" + strings.Repeat("z", 9) + "gamma)",
		"value := compute(" + strings.Repeat("z", 24) + ")", "value := compute(" + strings.Repeat("z", 25) + ")", "value := compute(alpha)\r", far,
	}
	olds := []string{
		"return fmt.Sprintf(notes)", "fmt.Sprintf(notes)", "walue := compute(alpha)", "value := compute(beta)", "value := compute(alpha", "return 1",
		"x = 1;", "aaaaaaab", "aaaaaaaa", "abababbbab", "aaaaaaaacccccccc", "aaaaaaaaccccccccc", "aaaaaaaacccccccccc", "ccccccccbbbbbbbb", "value := compute(xbeta)", "abd", "return 100",
	}
	named, unnamed := 0, 0
	for _, old := range olds {
		scores := map[string]int{"x": bestOverlap("x", old), "": 0}
		for _, line := range lines {
			scores[line] = bestOverlap(line, old)
		}
		for _, first := range lines {
			for _, second := range lines {
				for _, content := range []string{first + "\n" + second + "\n", "x\n" + first + "\n" + second} {
					if strings.Contains(content, old) || strings.Contains(content, "\r\n") {
						continue
					}
					best, at := 0, 0
					fileLines := strings.Split(content, "\n")
					for i, line := range fileLines {
						if score := scores[line]; score > best {
							best, at = score, i+1
						}
					}
					got := Hint([]byte(content), []byte(old))
					if best < 8 || best < len(old)/2 {
						unnamed++
						if got != "" {
							t.Fatalf("Hint(%q, %q) = %q, want none", content, old, got)
						}
						continue
					}
					named++
					rest, ok := strings.CutPrefix(got, fmt.Sprintf("the closest line is file line %d: ", at))
					if !ok {
						t.Fatalf("Hint(%q, %q) = %q, want line %d", content, old, got, at)
					}
					text, cut, rest := unquote(t, rest)
					if !quotes(text, cut, fileLines[at-1]) || rest != fmt.Sprintf(" (near line %d)", at) {
						t.Fatalf("Hint(%q, %q) = %q, want it to quote line %d", content, old, got, at)
					}
				}
			}
		}
	}
	if named == 0 || unnamed == 0 {
		t.Fatalf("%d lines named and %d not; want both", named, unnamed)
	}
}

// A block of several lines is not compared with single lines of the file.
func TestHintDoesNotQuoteALineForABlockOfSeveral(t *testing.T) {
	for _, line := range []string{"aaaaaaaaaaaa", "value := compute(alpha)"} {
		for _, old := range []string{line + "x\nb", "b\n" + line + "x", line + "x\n" + line + "y"} {
			if got := Hint([]byte("c\n"+line+"\nd\n"), []byte(old)); got != "" {
				t.Errorf("Hint for %q = %q, want none", old, got)
			}
		}
	}
}

// endingCases are files with LF and blocks for them: blocks the file has,
// blocks it has but for whitespace, blocks some lines of which it has, one
// most of which a line has, and blocks nothing is like.
var endingCases = []struct{ content, old string }{
	{"a\nb\n", "a\nb"}, {"a\nb\nc\n", "a\nb\nc"}, {"x\na\nb\nc\ny\n", "a\nb\nc"}, {"a\nb\nc\nd\ne\n", "a\nb\nc\nd\ne"},
	{"a\nx\na\nx\na", "a\nx"}, {"abc\nd\n", "bc\nd"},
	{"x\n\tfoo\n\tbar\n", "  foo\n  bar"}, {"x\n\tfoo\n", "  foo"}, {"build:\n\tgo build\n", "build:\n    go build"},
	{"a \nb\n", "a\nb"}, {"a  b\nc\n", "a b\nc"}, {"\tfoo\nx\n\tfoo\n", "  foo"},
	{"a\nb\nc\n", "a\nb\nz"}, {"a\nb\nX\n", "a\nb\nc"}, {"p\nb\nc\nq\n", "a\nb\nc\nd"},
	{"x\nvalue := compute(alpha)\ny\n", "value := compute(beta)"},
	{"a\nb\n", "z"}, {"a\nx\n", "a\nb"},
}

// expand reads "line 2" or "lines 1, 3-4" as the numbers it stands for, and
// checks that runs are written as runs.
func expand(t *testing.T, s string) []int {
	t.Helper()
	word, list, _ := strings.Cut(s, " ")
	var nums []int
	for part := range strings.SplitSeq(list, ", ") {
		first, last, isRun := strings.Cut(part, "-")
		if !isRun {
			last = first
		}
		a, errA := strconv.Atoi(first)
		b, errB := strconv.Atoi(last)
		if errA != nil || errB != nil || isRun && a >= b || len(nums) > 0 && a <= nums[len(nums)-1]+1 {
			t.Fatalf("%q is not a list of runs", s)
		}
		for n := a; n <= b; n++ {
			nums = append(nums, n)
		}
	}
	if (word == "line") != (len(nums) == 1) || word != "line" && word != "lines" {
		t.Fatalf("%q names %d lines", s, len(nums))
	}
	return nums
}

// Line breaks that are CRLF in the file are stated in front of the hint the
// same file with LF gets. When all of them are, that is said of the file. When
// some are, the ones the block runs into are named, on both sides, or the file
// is said to have both when it is not known which lines the block covers.
func TestHintStatesTheLineEndingsFirst(t *testing.T) {
	named := 0
	for _, tt := range endingCases {
		parts := strings.SplitAfter(tt.content, "\n")
		breaks := strings.Count(tt.content, "\n")
		for mask := 1; mask < 1<<breaks; mask++ {
			var b strings.Builder
			for i, part := range parts {
				if mask>>i&1 == 1 {
					part = strings.TrimSuffix(part, "\n") + "\r\n"
				}
				b.WriteString(part)
			}
			content := b.String()
			if strings.Contains(content, tt.old) {
				continue
			}
			got := Hint([]byte(content), []byte(tt.old))
			uniform := mask == 1<<breaks-1
			// What the file with LF says, and the first line of the match when
			// the block is in it but for whitespace.
			var rest string
			match := 0
			if strings.Contains(tt.content, tt.old) {
				var lines []string
				for _, pos := range leftmost([]byte(tt.content), []byte(tt.old)) {
					lines = append(lines, strconv.Itoa(1+strings.Count(tt.content[:pos], "\n")))
				}
				noun := "line "
				if len(lines) > 1 {
					noun = "lines "
				}
				rest = " (near " + noun + strings.Join(lines, ", ") + ")"
				match, _ = strconv.Atoi(lines[0])
			} else if rest = Hint([]byte(tt.content), []byte(tt.old)); rest == "" {
				if got != "" {
					t.Fatalf("Hint(%q, %q) = %q, want none", content, tt.old, got)
				}
				continue
			} else {
				if !strings.HasPrefix(rest, "lines ") && !strings.HasPrefix(rest, "the closest") {
					_, near, _ := strings.Cut(rest, "(near line")
					match, _ = strconv.Atoi(strings.Trim(strings.Split(near, ",")[0], "s )"))
				}
				rest = "; " + rest
			}
			note, ok := strings.CutSuffix(got, rest)
			var covered []int
			for i := range strings.Count(tt.old, "\n") {
				if match > 0 && mask>>(match-1+i)&1 == 1 {
					covered = append(covered, i+1)
				}
			}
			switch {
			case uniform:
				if !ok || note != "the file uses CRLF line endings" {
					t.Fatalf("Hint(%q, %q) = %q, want the file's line endings and %q", content, tt.old, got, rest)
				}
			case match == 0:
				if !ok || note != "the file has mixed line endings" {
					t.Fatalf("Hint(%q, %q) = %q, want mixed line endings and %q", content, tt.old, got, rest)
				}
			case len(covered) == 0:
				if got != strings.TrimPrefix(rest, "; ") {
					t.Fatalf("Hint(%q, %q) = %q, want %q", content, tt.old, got, rest)
				}
			default:
				named++
				inFile, inOld, both := strings.Cut(note, " with CRLF, old block ")
				inFile, isFile := strings.CutPrefix(inFile, "file ")
				inOld, isLF := strings.CutSuffix(inOld, " with LF")
				verb := " end"
				if len(covered) == 1 {
					verb = " ends"
				}
				inFile, agrees := strings.CutSuffix(inFile, verb)
				if !ok || !both || !isFile || !isLF || !agrees {
					t.Fatalf("Hint(%q, %q) = %q, want lines %v named", content, tt.old, got, covered)
				}
				fileNums := expand(t, inFile)
				for i := range fileNums {
					fileNums[i] -= match - 1
				}
				if !slices.Equal(expand(t, inOld), covered) || !slices.Equal(fileNums, covered) {
					t.Fatalf("Hint(%q, %q) = %q, want lines %v named", content, tt.old, got, covered)
				}
			}
		}
	}
	if named == 0 {
		t.Fatal("no line with CRLF was named")
	}
}

// A block written with CRLF for a file with LF gets no hint: no line of it
// but the last is in the file.
func TestHintSaysNothingAboutABlockWithCRLF(t *testing.T) {
	for _, block := range []string{"a\nb", "a\nb\nc", "\na"} {
		if got := Hint([]byte(block+"\n"), []byte(strings.ReplaceAll(block, "\n", "\r\n"))); got != "" {
			t.Errorf("Hint for %q with CRLF = %q, want none", block, got)
		}
	}
}

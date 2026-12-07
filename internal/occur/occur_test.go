package occur

import (
	"bytes"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Deletion, which has rules of its own. Replace with a new block that is not
// empty is bytes.ReplaceAll, a property in oracle_test.go.
func TestReplace(t *testing.T) {
	tests := []struct {
		name    string
		content string
		old     string
		new     string
		want    string
	}{
		{"empty new deletes the whole line", "a\nb\nc\n", "b", "", "a\nc\n"},
		{"empty new deletes a CRLF line", "a\r\nb\r\nc\r\n", "b", "", "a\r\nc\r\n"},
		{"empty new deletes the line break the file has", "a\r\nb\nc\r\n", "b", "", "a\r\nc\r\n"},
		{"empty new deletes each occurrence on its own", "b\nab\nb\n", "b", "", "a\n"},
		{"empty new leaves the line break the next occurrence starts with to it", "\nb\nb\n", "\nb", "", "\n"},
		{"empty new leaves the CRLF the next occurrence starts with to it", "\r\nb\r\nb\r\n", "\r\nb", "", "\r\n"},

		{"empty new keeps the line break of a mid-line old", "ab\ncd\n", "b", "", "a\ncd\n"},
		{"empty new keeps a blank line after an old that ends with one", "a\nb\n\nc\n", "b\n", "", "a\n\nc\n"},
		{"empty new keeps a lone CR", "a\nb\rc\n", "b", "", "a\n\rc\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Replace([]byte(tt.content), []byte(tt.old), []byte(tt.new))
			if string(got) != tt.want {
				t.Errorf("Replace = %q, want %q", got, tt.want)
			}
		})
	}
}

// A masked occurrence must not be what a hint settles for: the ladder starts
// with the identity normalization, which would otherwise match the block
// that is already there and report it as the near thing.
func TestMask_hintLooksPastTheMaskedOccurrence(t *testing.T) {
	content := []byte("a\n  b\na\n\tb\n")
	old := []byte("a\n  b")
	want := "file line 4 starts with 1 tab, old block line 2 with 2 spaces (near line 3)"
	if got := Hint(Mask(content, old), old); got != want {
		t.Errorf("Hint = %q, want %q", got, want)
	}
}

// Mismatch says how many times the block was found and where, how many were
// expected, and the way out: widen the block or replace them all when there
// are too many, take the ones there are or read the file again when there
// are too few, and read it again when there are none. A hint to follow
// takes the place of reading the file again.
func TestMismatchSaysWhatWasFoundAndWhatToDo(t *testing.T) {
	found := []struct {
		lines []int
		where string
	}{
		{nil, "0 times"},
		{[]int{7}, "once (line 7)"},
		{[]int{1, 3}, "2 times (lines 1, 3)"},
		{[]int{1, 3, 4}, "3 times (lines 1, 3, 4)"},
		{[]int{2, 5, 9, 10}, "4 times (lines 2, 5, 9, 10)"},
	}
	for _, f := range found {
		n := len(f.lines)
		for expected := 1; expected <= 5; expected++ {
			if expected == n {
				continue
			}
			for _, hinted := range []bool{false, true} {
				var tail string
				switch {
				case n > expected:
					tail = fmt.Sprintf("; widen the old block to match only %d, or pass -n %d to replace all %d", expected, n, n)
				case n == 0 && hinted:
					tail = ""
				case n == 0:
					tail = "; no similar text found, read the file again"
				case hinted:
					tail = fmt.Sprintf("; pass -n %d", n)
				default:
					tail = fmt.Sprintf("; pass -n %d, or read the file again", n)
				}
				want := fmt.Sprintf("f.txt: old block found %s, expected %d%s", f.where, expected, tail)
				if got := Mismatch("f.txt", f.lines, expected, hinted); got != want {
					t.Errorf("Mismatch(%v, %d, %v) = %q, want %q", f.lines, expected, hinted, got, want)
				}
			}
		}
	}
}

func TestSurroundings(t *testing.T) {
	tests := []struct {
		name    string
		content string
		old     string
		want    string
	}{
		{"each place named by the line before it", "a\nfoo\nb\nfoo\n", "foo", `line 2 follows "a", line 4 follows "b" (near lines 2, 4)`},
		{"a place at the start of the file has no line before it", "foo\nx\nfoo\n", "foo", `line 1 starts the file, line 3 follows "x" (near lines 1, 3)`},
		{"places that read the same are named together", "a\nfoo\na\nfoo\n", "foo", `lines 2, 4 follow "a" (near lines 2, 4)`},
		{"a block inside a line is named by the line it sits in", "x = f(1)\ny = f(2)\n", "f(", `line 1 sits in "x = f(1)", line 2 sits in "y = f(2)" (near lines 1, 2)`},
		{"places inside lines that read the same are named together", "\tv = f(1)\n\tv = f(1)\n", "f(", `lines 1, 2 sit in "\tv = f(1)" (near lines 1, 2)`},
		{"occurrences sharing a line are named once", "foo foo\nx\nfoo\n", "foo", `line 1 starts the file, line 3 follows "x" (near lines 1, 3)`},
		{"one place is nothing to tell apart", "foo foo\n", "foo", ""},
		{"a line ending is not part of the line it quotes", "a\r\nfoo\r\nb\r\nfoo\r\n", "foo", `line 2 follows "a", line 4 follows "b" (near lines 2, 4)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Surroundings([]byte(tt.content), []byte(tt.old)); got != tt.want {
				t.Errorf("Surroundings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestHint(t *testing.T) {
	tests := []struct {
		name    string
		content string
		old     string
		want    string
	}{
		{"nothing close", "a\nb\n", "z", ""},
		{"file uses CRLF", "a\r\nb\r\n", "a\nb", "the file uses CRLF line endings (near line 1)"},
		{"file mixes CRLF and LF", "a\r\nb\nc\r\n", "a\nb\nc", "file line 1 ends with CRLF, old block line 1 with LF (near line 1)"},
		{"a CRLF run inside an LF file", "x\na\r\nb\r\nc\r\ny\n", "a\nb\nc", "file lines 2-3 end with CRLF, old block lines 1-2 with LF (near line 2)"},
		{"CRLF lines apart", "a\r\nb\nc\r\nd\r\ne\n", "a\nb\nc\nd\ne", "file lines 1, 3-4 end with CRLF, old block lines 1, 3-4 with LF (near line 1)"},
		{"mixed line endings and tabs", "x\n\tfoo\r\n\tbar\n", "  foo\n  bar", "file line 2 ends with CRLF, old block line 1 with LF; file line 2 starts with 1 tab, old block line 1 with 2 spaces (near line 2)"},
		{"CRLF outside the covered lines", "x\r\n\tfoo\n", "  foo", "file line 2 starts with 1 tab, old block line 1 with 2 spaces (near line 2)"},
		{"mixed line endings with no whitespace match", "a\r\nb\nc\r\n", "a\nb\nz", "the file has mixed line endings; lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is \"c\" (near line 1)"},
		{"old block CRLF gets no hint", "a\nb\n", "a\r\nb", ""},
		{"file has trailing whitespace", "x\na \nb\n", "a\nb", "file line 2 ends with 1 space, old block line 1 with no trailing whitespace (near line 2)"},
		{"old block has trailing whitespace", "x\na\nb\n", "a\nb\t", "file line 3 ends with no trailing whitespace, old block line 2 with 1 tab (near line 2)"},
		{"trailing whitespace later in the block", "a\nb\t\nc\n", "a\nb\nc", "file line 2 ends with 1 tab, old block line 2 with no trailing whitespace (near line 1)"},
		{"both ends carry trailing whitespace, in different amounts", "a  \nb\n", "a \nb", "file line 1 ends with 2 spaces, old block line 1 with 1 space (near line 1)"},
		{"a line whose trailing whitespace matches is passed over", "a  \nb  \nc\n", "a  \nb\nc", "file line 2 ends with 2 spaces, old block line 2 with no trailing whitespace (near line 1)"},
		{"tabs versus spaces", "x\n\tfoo\n\tbar\n", "  foo\n  bar", "file line 2 starts with 1 tab, old block line 1 with 2 spaces (near line 2)"},
		{"indentation differs later in the block", "foo\n    bar\n", "foo\n  bar", "file line 2 starts with 4 spaces, old block line 2 with 2 spaces (near line 1)"},
		{"mixed and none", "\t  foo\n  bar\n", "foo\nbar", "file line 1 starts with mixed tabs and spaces, old block line 1 with no indentation (near line 1)"},
		{"several tabs", "\t\tfoo\n\t\tbar\n", "\tfoo\n\tbar", "file line 1 starts with 2 tabs, old block line 1 with 1 tab (near line 1)"},
		{"whitespace hint reports every match", "\tfoo\nx\n\tfoo\n", "  foo", "file line 1 starts with 1 tab, old block line 1 with 2 spaces (near lines 1, 3)"},
		{"inner spaces", "a  b\nc\n", "a b\nc", "file line 1 has 2 spaces where the old block has 1 space (near line 1)"},
		{"inner tab versus space", "x\na\tb\n", "a b", "file line 2 has 1 tab where the old block has 1 space (near line 2)"},
		{"inner difference later in the block", "x\na b\n", "x\na  b", "file line 2 has 1 space where the old block has 2 spaces (near line 1)"},
		{"inner difference after an equal run", "a b  c\n", "a b c", "file line 1 has 2 spaces where the old block has 1 space (near line 1)"},
		{"inner mixed run", "a \t b\n", "a b", "file line 1 has mixed tabs and spaces where the old block has 1 space (near line 1)"},
		{"leading and inner together", "\ta  b\n", "  a b", "file line 1 has 1 tab where the old block has 2 spaces (near line 1)"},
		{"a whitespace match mid-line is quoted, not described", "  return  1\n", "return 1", "the closest line is file line 1: \"  return  1\" (near line 1)"},
		{"an old block of whitespace alone gets no hint", "]a]b\n", " ", ""},
		{"an old block of whitespace alone against a tab mid-line gets no hint", "00\t\n", " ", ""},
		{"inner whitespace cannot be absent on one side", "a b\n", "ab", ""},
		{"CRLF and tabs", "build:\r\n\tgo build\r\n", "build:\n    go build", "the file uses CRLF line endings; file line 2 starts with 1 tab, old block line 2 with 4 spaces (near line 1)"},
		{"CRLF and trailing whitespace", "a \r\nb\r\n", "a\nb", "the file uses CRLF line endings; file line 1 ends with 1 space, old block line 1 with no trailing whitespace (near line 1)"},

		{"run at the start of old", "x\na\nb\nc\nd\n", "a\nb\nC\nd", "lines 1-2 of the old block match file lines 2-3; line 3 differs: file line 4 is \"c\" (near line 2)"},
		{"run keeps the longest", "a\nb\nX\n\na\nb\nc\nX\n", "a\nb\nc\nd", "lines 1-3 of the old block match file lines 5-7; line 4 differs: file line 8 is \"X\" (near line 5)"},
		{"run keeps the earliest file place on a tie", "a\nb\nX\na\nb\nY\n", "a\nb\nc", "lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is \"X\" (near line 1)"},
		{"run line must match whole", "a\nb\ncd\n", "a\nb\nc\ne", "lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is \"cd\" (near line 1)"},
		{"run first line must match whole too", "xfoo\nbar\nbaz\n", "foo\nbar\nqux", ""},
		{"run skips a first line that only ends a file line", "xa\nb\nX\na\nb\nY\n", "a\nb\nc", "lines 1-2 of the old block match file lines 4-5; line 3 differs: file line 6 is \"Y\" (near line 4)"},
		{"run stops at end of file", "a\nb", "a\nb\nc", "lines 1-2 of the old block match file lines 1-2; line 3 differs (near line 1)"},
		{"run in a CRLF file", "a\r\nb\r\nX\r\n", "a\nb\nc", "the file uses CRLF line endings; lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is \"X\" (near line 1)"},
		{"run of one line says nothing", "a\nx\n", "a\nb", ""},
		{"run first line absent and nothing else in a row", "x\ny\n", "a\nb", ""},
		{"single-line old has no run", "abc\n", "abd", ""},
		{"run at the end of old: first line differs", "a\nb\nc\nd\n", "x\nb\nc\nd", "lines 2-4 of the old block match file lines 2-4; line 1 differs: file line 1 is \"a\" (near line 2)"},
		{"run in the middle of old", "p\nb\nc\nq\n", "a\nb\nc\nd", "lines 2-3 of the old block match file lines 2-3; lines 1 and 4 differ (near line 2)"},
		{"run in the middle of old with more lines after", "p\nb\nc\nq\nr\n", "a\nb\nc\nd\ne\nf", "lines 2-3 of the old block match file lines 2-3; lines 1 and 4 differ (near line 2)"},
		{"longer run later in old beats a shorter one at its start", "a\nX\nb\nc\nd\n", "a\nb\nc\nd\ne", "lines 2-4 of the old block match file lines 3-5; lines 1 and 5 differ (near line 3)"},
		{"earliest file place wins a tie even when later in old", "b\nc\nX\na\nb\nX\n", "a\nb\nc", "lines 2-3 of the old block match file lines 1-2; line 1 differs (near line 1)"},
		{"same file place, earliest old place wins", "a\nb\nX\n", "a\nb\nY\na\nb", "lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is \"X\" (near line 1)"},
		{"run near the top of the file with old lines before it", "b\nc\nX\n", "a\nb\nc\nd", "lines 2-3 of the old block match file lines 1-2; lines 1 and 4 differ (near line 1)"},
		{"run quotes the file line facing the one that differs", "x\n\tdef handle(self):\n    a\n    b\n", "def handle(self, req):\n    a\n    b", "lines 2-3 of the old block match file lines 3-4; line 1 differs: file line 2 is \"\\tdef handle(self):\" (near line 3)"},
		{"run quotes nothing when the file has no line before it", "b\nc\n", "a\nb\nc", "lines 2-3 of the old block match file lines 1-2; line 1 differs (near line 1)"},
		{"run quotes nothing when the file ends where old goes on", "a\nb\n", "a\nb\nc", "lines 1-2 of the old block match file lines 1-2; line 3 differs (near line 1)"},

		{"closest line to a one-line block", "x\n\treturn fmt.Sprintf(lines)\n", "return fmt.Sprintf(notes)", "the closest line is file line 2: \"\\treturn fmt.Sprintf(lines)\" (near line 2)"},
		{"closest line when the start was mistyped", "x\nvalue := compute(alpha)\n", "walue := compute(alpha)", "the closest line is file line 2: \"value := compute(alpha)\" (near line 2)"},
		{"a line sharing less than half is not close", "\tprint(x)\n", "fmt.Sprintf(notes)", ""},
		{"a short block is not scored at all", "y = 2;\n", "x = 1;", ""},
		{"a multi-line block is left to the run step", "a\nqqqqqqqqqqqq\n", "aaaaaaaaaaaa\nbbbbbbbbbbbb", ""},
		{"a carriage return the file really has is shown", "value := compute(alpha)\r", "value := compute(beta)", `the closest line is file line 1: "value := compute(alpha)\r" (near line 1)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if Lines([]byte(tt.content), []byte(tt.old)) != nil {
				t.Fatal("test case must not match as is")
			}
			if got := Hint([]byte(tt.content), []byte(tt.old)); got != tt.want {
				t.Errorf("Hint = %q, want %q", got, tt.want)
			}
		})
	}
}

// The head and the tail of a one-line old block have to sit about as far
// apart in the line as they do in the block. Without that, a long line that
// begins like the block and happens to end like it too would be named, and
// the reader would learn nothing from looking at it.
func TestHint_closestLineWantsTheEndsCloseTogether(t *testing.T) {
	old := []byte("return fmt.Sprintf(notes)")
	typo := []byte("x\n\treturn fmt.Sprintf(lines)\n")
	apart := []byte("x\n\treturn x; " + strings.Repeat("z", 160) + "; y := f(notes)\n")
	if got := Hint(typo, old); got == "" {
		t.Error("Hint = \"\", want the line with the typo named")
	}
	if got := Hint(apart, old); got != "" {
		t.Errorf("Hint = %q, want \"\"", got)
	}
}

// The quoting is the same wherever a hint carries a line of the file, so it
// is settled here rather than in each of the hints that use it.
func TestQuoteLine(t *testing.T) {
	tests := []struct {
		name string
		line string
		want string
	}{
		{"plain", "value := 1", `"value := 1"`},
		{"whitespace is visible", "\tvalue := 1 ", `"\tvalue := 1 "`},
		{"empty", "", `""`},
		{"at the limit", strings.Repeat("a", quoteMax), `"` + strings.Repeat("a", quoteMax) + `"`},
		{"past the limit", strings.Repeat("a", quoteMax+1), `"` + strings.Repeat("a", quoteMax) + `"...`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := quoteLine([]byte(tt.line)); got != tt.want {
				t.Errorf("quoteLine = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestSummary(t *testing.T) {
	tests := []struct {
		name  string
		lines []int
		notes []string
		want  string
	}{
		{"one", []int{7}, nil, "f.txt: replaced at line 7"},
		{"many", []int{1, 3, 4}, nil, "f.txt: replaced at lines 1, 3, 4"},
		{"one note", []int{7}, []string{"CRLF"}, "f.txt: replaced at line 7 (CRLF)"},
		{"several notes", []int{7}, []string{"CRLF", "1 match ends inside an identifier"}, "f.txt: replaced at line 7 (CRLF; 1 match ends inside an identifier)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Summary("f.txt", tt.lines, tt.notes); got != tt.want {
				t.Errorf("Summary = %q, want %q", got, tt.want)
			}
		})
	}
}

// The places an old block may sit: what comes before it on its line, and
// what follows it. A digit, a letter of either case, and an underscore
// touch an identifier; a space, punctuation, and a line break do not.
var (
	notePrefixes = []string{"", "a", "1", "_", " ", ".", "\t", "x = ", "zzz\n"}
	noteSuffixes = []string{"", "d", "D", "9", "_", " ", "(", "\n", "\r\n", "\nzzz", "_bar"}
	// Olds that start or end with an identifier, punctuation, or a space,
	// on one line or two.
	noteOlds = []string{"foo", "foo(", "(x)", "  foo", "foo\nbar", "_a1"}
)

// noteNews is what an old block may be replaced with: one line, several
// (with either line break), nothing, and old itself with a line after or
// before it or a longer name, which a file that has had the edit made
// already contains.
func noteNews(old string) []string {
	return []string{"bar", "bar\nbaz", "bar\r\nbaz", "", "\n", old + "\nzzz", "zzz\n" + old, old + "_bar"}
}

func identByte(c byte) bool {
	return strings.IndexByte("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_", c) >= 0
}

func counted(n int, singular, plural, rest string) string {
	if n == 1 {
		return "1 match " + singular + rest
	}
	return strconv.Itoa(n) + " matches " + plural + rest
}

// Notes counts, for each kind, the occurrences whose surroundings are of
// that kind, read from how the content was put together.
func TestNotesCountWhatSurroundsEachOccurrence(t *testing.T) {
	type place struct{ before, after string }
	var places []place
	for _, before := range notePrefixes {
		for _, after := range noteSuffixes {
			places = append(places, place{before, after})
		}
	}
	for _, old := range noteOlds {
		for _, new := range noteNews(old) {
			for _, first := range places {
				for _, second := range append([]place{{"", ""}}, places...) {
					occurrences := []place{first}
					if second != (place{"", ""}) {
						occurrences = append(occurrences, second)
					}
					var parts []string
					for _, p := range occurrences {
						parts = append(parts, p.before+old+p.after)
					}
					// Occurrences are a line apart.
					content := strings.Join(parts, "\n")
					if len(offsets([]byte(content), []byte(old))) != len(occurrences) {
						t.Fatalf("%q holds %q other than %d times", content, old, len(occurrences))
					}
					startsInside, endsInside, midLine := 0, 0, 0
					for i, p := range occurrences {
						before, hasBefore := byte(0), p.before != "" || i > 0
						if p.before != "" {
							before = p.before[len(p.before)-1]
						} else if i > 0 {
							before = '\n'
						}
						after, hasAfter := byte(0), p.after != "" || i < len(occurrences)-1
						if p.after != "" {
							after = p.after[0]
						} else if i < len(occurrences)-1 {
							after = '\n'
						}
						if hasBefore && identByte(before) && identByte(old[0]) {
							startsInside++
						}
						if hasAfter && identByte(after) && identByte(old[len(old)-1]) {
							endsInside++
						}
						if hasBefore && before != '\n' && strings.Contains(new, "\n") {
							midLine++
						}
					}
					var want []string
					if startsInside > 0 {
						want = append(want, counted(startsInside, "starts", "start", " inside an identifier"))
					}
					if endsInside > 0 {
						want = append(want, counted(endsInside, "ends", "end", " inside an identifier"))
					}
					if midLine > 0 {
						want = append(want, counted(midLine, "starts", "start", " mid-line with a multi-line new block"))
					}
					if strings.Contains(new, old) && strings.Contains(content, new) {
						want = append(want, "the file already contained the new block")
					}
					got := Notes([]byte(content), []byte(old), []byte(new))
					if !reflect.DeepEqual(got, want) {
						t.Fatalf("Notes(%q, %q, %q) = %q, want %q", content, old, new, got, want)
					}
				}
			}
		}
	}
}

// FuzzReplace compares literal replacement with the standard library and
// checks that deletion takes at most one extra line break per occurrence.
// Run it with -fuzz to search beyond the seeds.
func FuzzReplace(f *testing.F) {
	f.Add([]byte("a\nb\nc\n"), []byte("b"), []byte(""))
	f.Add([]byte("\nb\nb\n"), []byte("\nb"), []byte(""))
	f.Add([]byte("\r\nb\r\nb\r\n"), []byte("\r\nb"), []byte(""))
	f.Add([]byte("x(1)\ny\nx(2)\n"), []byte("x("), []byte("z("))
	f.Add([]byte("a\nb\nc\n\nd\n"), []byte("b\nc\n"), []byte(""))
	f.Add([]byte("a\r\nb\r\n\r\nc\r\n"), []byte("b\r\n"), []byte(""))
	f.Add([]byte{0, 255, 0, 255}, []byte{0, 255}, []byte{254})
	f.Fuzz(func(t *testing.T, content, old, new []byte) {
		if len(old) == 0 {
			return // the block parser rejects an empty old block
		}
		savedContent, savedOld, savedNew := bytes.Clone(content), bytes.Clone(old), bytes.Clone(new)
		n := len(Lines(content, old))
		out := Replace(content, old, new)
		if !bytes.Equal(content, savedContent) || !bytes.Equal(old, savedOld) || !bytes.Equal(new, savedNew) {
			t.Fatal("Replace mutated its inputs")
		}
		if len(new) > 0 || bytes.HasSuffix(old, newline) {
			if want := bytes.ReplaceAll(content, old, new); !bytes.Equal(out, want) {
				t.Fatalf("Replace(%q, %q, %q) = %q, want %q", content, old, new, out, want)
			}
			return
		}
		removed := len(content) - len(out)
		if removed < n*len(old) || removed > n*(len(old)+2) {
			t.Fatalf("deleting %d occurrences of %d bytes removed %d bytes", n, len(old), removed)
		}
	})
}

// FuzzHint checks that the hints and notes return for any file and old
// block, instead of panicking or looping. Run it with -fuzz to search
// beyond the seeds.
func FuzzHint(f *testing.F) {
	f.Add([]byte("  return  1\n"), []byte("return 1"), []byte("return 2"))
	f.Add([]byte("]a]b\n"), []byte(" "), []byte("x"))
	f.Add([]byte("00\t\n"), []byte(" "), []byte("0"))
	f.Add([]byte("x\r\n\tfoo\r\n"), []byte("  foo"), []byte("  bar"))
	f.Fuzz(func(t *testing.T, content, old, new []byte) {
		if len(old) == 0 {
			return // the block parser rejects an empty old block
		}
		Hint(content, old)
		Hint(Mask(content, old), old)
		Surroundings(content, old)
		Notes(content, old, new)
	})
}

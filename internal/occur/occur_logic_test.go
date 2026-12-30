package occur

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

const (
	tenLines  = "\n\n\n\n\n\n\n\n\n\n"
	tenBytes  = "zzzzzzzzzz"
	longBytes = tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes + tenBytes // 120 of them
)

// handlers is the file the README renames a function in.
const handlers = tenLines + "\ndef _tool_chunks(chunks):\n" + tenLines + "\n\n\n\n    chunks = _tool_chunks(raw)\n" + tenLines + "\n\n    return _tool_chunks(c)\n    return _tool_chunks(c)\n"

// Lines as the functions that take them split are given them.
var (
	a     = []byte("a")
	b     = []byte("b")
	c     = []byte("c")
	d     = []byte("d")
	x     = []byte("x")
	y     = []byte("y")
	empty = []byte{}
)

func TestLines(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		want         []int
	}{
		{nil, nil, nil},
		{nil, a, nil},
		{[]byte("a\nb\n"), nil, nil},
		{[]byte("a\nb\n"), c, nil},
		{[]byte("a"), a, []int{1}},
		{[]byte("a\nb\nc\nb\n"), b, []int{2, 4}},
		// An occurrence is named by the line it starts on.
		{[]byte("\n\nb\nc"), []byte("\nb\nc"), []int{2}},
		{[]byte("a\nb\nc\nb\nc\n"), []byte("b\nc"), []int{2, 4}},
		// One line with several has its number several times.
		{[]byte("aa ba\na"), a, []int{1, 1, 1, 2}},
		// Occurrences do not overlap.
		{[]byte("aaa\naaaa"), []byte("aa"), []int{1, 2, 2}},
		{[]byte("\n\n\n\n"), []byte("\n\n"), []int{1, 3}},
		// Tabs and spaces, and letters of either case, are different bytes.
		{[]byte("\tfoo\n    Foo\n"), []byte("    foo"), nil},
		// A CR alone starts no line.
		{[]byte("a\rb\r\nb"), b, []int{1, 2}},
		{[]byte("\x00\xff\n\xff"), []byte("\xff"), []int{1, 2}},
		{[]byte(handlers), []byte("_tool_chunks("), []int{12, 27, 40, 41}},
	} {
		if got := Lines(tt.content, tt.old); !slices.Equal(got, tt.want) {
			t.Errorf("Lines(%q, %q) = %v, want %v", tt.content, tt.old, got, tt.want)
		}
	}
}

func TestReplace(t *testing.T) {
	for _, tt := range []struct{ content, old, new, want []byte }{
		{nil, a, x, nil},
		{[]byte("a\nb\n"), c, x, []byte("a\nb\n")},
		{[]byte("a\nb\n"), nil, x, []byte("a\nb\n")},
		{[]byte("a\nb\nc\n"), b, x, []byte("a\nx\nc\n")},
		{[]byte("a\nb\nc\n"), []byte("a\nb"), []byte("x\ny\nz"), []byte("x\ny\nz\nc\n")},
		{[]byte("x(1)\ny\nx(2)\n"), []byte("x("), []byte("z("), []byte("z(1)\ny\nz(2)\n")},
		{[]byte("aaa"), []byte("aa"), []byte("aab"), []byte("aaba")},
		{[]byte("a.b$1&\\1\n"), []byte("$1&\\1"), []byte("/$&\\0"), []byte("a.b/$&\\0\n")},
		// An empty new block deletes whole lines with the line break after them.
		{[]byte("import os\nimport re\n"), []byte("import os"), nil, []byte("import re\n")},
		{[]byte("a\nb\nc\n"), b, empty, []byte("a\nc\n")},
		{[]byte("a\nb\nc\nd\n"), []byte("b\nc"), nil, []byte("a\nd\n")},
		{[]byte("a\r\nb\r\nc\r\n"), b, nil, []byte("a\r\nc\r\n")},
		{[]byte("a\nb\nb\nc\n"), b, nil, []byte("a\nc\n")},
		{[]byte("a\nb\n"), b, nil, []byte("a\n")},
		// A last line without a line break leaves the one before it.
		{[]byte("a\nb"), b, nil, []byte("a\n")},
		{[]byte("a"), a, nil, nil},
		// A part of a line leaves the line break.
		{[]byte("ab\ncd\n"), b, nil, []byte("a\ncd\n")},
		{[]byte("ab\ncd\n"), a, nil, []byte("b\ncd\n")},
		{[]byte("ab\ncd\n"), []byte("b\ncd"), nil, []byte("a\n")},
		// A block that ends with a blank line takes nothing beyond it.
		{[]byte("a\nb\n\nc\n"), []byte("b\n"), nil, []byte("a\n\nc\n")},
		{[]byte("a\r\nb\r\n\r\nc\r\n"), []byte("b\r\n"), nil, []byte("a\r\n\r\nc\r\n")},
		// Each occurrence is judged by itself.
		{[]byte("b\nab\nb\n"), b, nil, []byte("a\n")},
		// A line break the next occurrence starts with goes with that one.
		{[]byte("\nb\nb\n"), []byte("\nb"), nil, []byte("\n")},
		{[]byte("\r\nb\r\nb\r\n"), []byte("\r\nb"), nil, []byte("\r\n")},
	} {
		if got := Replace(tt.content, tt.old, tt.new); !slices.Equal(got, tt.want) {
			t.Errorf("Replace(%q, %q, %q) = %q, want %q", tt.content, tt.old, tt.new, got, tt.want)
		}
	}
}

func TestEdits(t *testing.T) {
	for _, tt := range []struct {
		content, old, new []byte
		want              []Edit
	}{
		{nil, a, x, []Edit{}},
		{[]byte("a\n"), nil, x, []Edit{}},
		{[]byte("a\nb\na\n"), a, x, []Edit{{Start: 0, OldEnd: 1, End: 1, New: x}, {Start: 4, OldEnd: 5, End: 5, New: x}}},
		{[]byte("a\nb\na"), a, nil, []Edit{{Start: 0, OldEnd: 1, End: 2}, {Start: 4, OldEnd: 5, End: 5}}},
		{[]byte("a\r\nba\n"), a, empty, []Edit{{Start: 0, OldEnd: 1, End: 3, New: empty}, {Start: 4, OldEnd: 5, End: 5, New: empty}}},
		{[]byte("a\nb\n"), []byte("\nb"), nil, []Edit{{Start: 1, OldEnd: 3, End: 3}}},
		{[]byte("a\n\n"), []byte("a\n"), nil, []Edit{{Start: 0, OldEnd: 2, End: 2}}},
	} {
		if got := Edits(tt.content, tt.old, tt.new); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Edits(%q, %q, %q) = %v, want %v", tt.content, tt.old, tt.new, got, tt.want)
		}
	}
}

func TestBreakTaken(t *testing.T) {
	for _, tt := range []struct {
		before, old, new, after []byte
		want                    int
	}{
		{nil, a, nil, []byte("\nb"), 1},
		{nil, a, nil, []byte("\r\nb"), 2},
		{[]byte("x\n"), a, empty, []byte("\n"), 1},
		{[]byte("x\n"), a, nil, nil, 0},
		{[]byte("x\n"), a, nil, b, 0},
		// The old block starts inside a line, ends one itself, or is replaced.
		{x, a, nil, []byte("\n"), 0},
		{[]byte("x\r"), a, nil, []byte("\n"), 0},
		{nil, []byte("a\n"), nil, []byte("\n"), 0},
		{nil, a, x, []byte("\n"), 0},
		{nil, a, []byte("\n"), []byte("\n"), 0},
		{nil, nil, nil, nil, 0},
	} {
		if got := breakTaken(tt.before, tt.old, tt.new, tt.after); got != tt.want {
			t.Errorf("breakTaken(%q, %q, %q, %q) = %d, want %d", tt.before, tt.old, tt.new, tt.after, got, tt.want)
		}
	}
}

func TestStartsLine(t *testing.T) {
	for _, tt := range []struct {
		before []byte
		want   bool
	}{
		{nil, true},
		{empty, true},
		{[]byte("a\n"), true},
		{[]byte("a\r\n"), true},
		{[]byte("\n\n"), true},
		{a, false},
		{[]byte("a\nb"), false},
		{[]byte("a\n "), false},
		{[]byte("a\r"), false},
	} {
		if got := startsLine(tt.before); got != tt.want {
			t.Errorf("startsLine(%q) = %v, want %v", tt.before, got, tt.want)
		}
	}
}

func TestApply(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		edits   []Edit
		want    []byte
	}{
		{nil, nil, nil},
		{[]byte("abcde"), nil, []byte("abcde")},
		{[]byte("abcde"), []Edit{{Start: 1, OldEnd: 2, End: 2, New: []byte("XYZ")}}, []byte("aXYZcde")},
		{[]byte("abcde"), []Edit{{Start: 0, OldEnd: 5, End: 5, New: x}}, []byte("x")},
		{[]byte("abcde"), []Edit{{Start: 0, OldEnd: 1, End: 1, New: x}, {Start: 1, OldEnd: 2, End: 2}, {Start: 4, OldEnd: 5, End: 5, New: y}}, []byte("xcdy")},
		{[]byte("a\nb\nc"), []Edit{{Start: 0, OldEnd: 1, End: 2}, {Start: 2, OldEnd: 3, End: 4}}, []byte("c")},
		// The next old block starts with the line break this one would take.
		{[]byte("a\nb\nc"), []Edit{{Start: 0, OldEnd: 1, End: 2}, {Start: 1, OldEnd: 3, End: 3, New: x}}, []byte("x\nc")},
		// Edits that do not fit the content are made on the part inside.
		{nil, []Edit{{Start: 2, OldEnd: 3, End: 3, New: x}}, []byte("x")},
		{[]byte("abcde"), []Edit{{Start: -1, OldEnd: 1, End: 1, New: x}}, []byte("xbcde")},
		{[]byte("abcde"), []Edit{{Start: 4, OldEnd: 9, End: math.MaxInt, New: x}}, []byte("abcdx")},
		{[]byte("abcde"), []Edit{{Start: 3, OldEnd: 1, End: math.MinInt, New: x}}, []byte("abcxde")},
		{[]byte("abcde"), []Edit{{Start: 2, OldEnd: 4, End: 4, New: x}, {Start: 0, OldEnd: 1, End: 1, New: y}}, []byte("abxye")},
	} {
		if got := Apply(tt.content, tt.edits); !slices.Equal(got, tt.want) {
			t.Errorf("Apply(%q, %v) = %q, want %q", tt.content, tt.edits, got, tt.want)
		}
	}
}

// Edits in "a\nb\nc\n", by the letter they rewrite, and one that has a part
// of two.
var (
	editA  = Edit{Start: 0, OldEnd: 1, End: 2}
	editB  = Edit{Start: 2, OldEnd: 3, End: 3, New: x}
	editC  = Edit{Start: 4, OldEnd: 5, End: 5, New: y}
	editAB = Edit{Start: 0, OldEnd: 3, End: 3, New: y}
	editNB = Edit{Start: 1, OldEnd: 3, End: 3, New: y}
	editBC = Edit{Start: 2, OldEnd: 5, End: 5, New: y}
)

func TestMerge(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		sets    [][]Edit
		want    []Edit
		overlap *Overlap
	}{
		{nil, nil, []Edit{}, nil},
		{[]byte("a\nb\nc\n"), [][]Edit{nil, {editA}, nil}, []Edit{editA}, nil},
		{[]byte("a\nb\nc\n"), [][]Edit{{editC}, {editA}, {editB}}, []Edit{editA, editB, editC}, nil},
		{[]byte("a\nb\nc\n"), [][]Edit{{editA, editC}, {editB}}, []Edit{editA, editB, editC}, nil},
		// The line break an edit takes along is not a part of its old block.
		{[]byte("a\nb\nc\n"), [][]Edit{{editA}, {editNB}}, []Edit{editA, editNB}, nil},
		{[]byte("a\nb\nc\n"), [][]Edit{{editAB}, {editB}}, nil, &Overlap{First: 0, Second: 1, Line: 2}},
		{[]byte("a\nb\nc\n"), [][]Edit{{editB}, {editAB}}, nil, &Overlap{First: 0, Second: 1, Line: 2}},
		{[]byte("a\nb\nc\n"), [][]Edit{{editA}, {editBC}, {editB}}, nil, &Overlap{First: 1, Second: 2, Line: 2}},
		{[]byte("a\nb\nc\n"), [][]Edit{{editC}, nil, {editBC}}, nil, &Overlap{First: 0, Second: 2, Line: 3}},
		// Of several, the first in the file is reported.
		{[]byte("a\nb\nc\n"), [][]Edit{{editC}, {editBC}, {editAB}}, nil, &Overlap{First: 1, Second: 2, Line: 2}},
	} {
		if got, overlap := Merge(tt.content, tt.sets); !reflect.DeepEqual(got, tt.want) || !reflect.DeepEqual(overlap, tt.overlap) {
			t.Errorf("Merge(%q, %v) = %v, %v; want %v, %v", tt.content, tt.sets, got, overlap, tt.want, tt.overlap)
		}
	}
}

func TestInFileOrder(t *testing.T) {
	for _, tt := range []struct {
		sets [][]Edit
		want []owned
	}{
		{nil, nil},
		{[][]Edit{nil, {}}, nil},
		{[][]Edit{{editA, editC}, {editB}}, []owned{{editA, 0}, {editB, 1}, {editC, 0}}},
		{[][]Edit{{editC}, nil, {editA}}, []owned{{editA, 2}, {editC, 0}}},
		{[][]Edit{{editBC}, {editB}, {editA}}, []owned{{editA, 2}, {editBC, 0}, {editB, 1}}},
	} {
		if got := inFileOrder(tt.sets); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("inFileOrder(%v) = %v, want %v", tt.sets, got, tt.want)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, tt := range []struct{ n, low, high, want int }{
		{2, 1, 3, 2},
		{1, 1, 3, 1},
		{3, 1, 3, 3},
		{0, 1, 3, 1},
		{4, 1, 3, 3},
		{5, 0, 0, 0},
		{math.MinInt, -2, 3, -2},
		{math.MaxInt, -2, 3, 3},
	} {
		if got := within(tt.n, tt.low, tt.high); got != tt.want {
			t.Errorf("within(%d, %d, %d) = %d, want %d", tt.n, tt.low, tt.high, got, tt.want)
		}
	}
}

func TestLineAt(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		pos     int
		want    int
	}{
		{nil, 0, 1},
		{[]byte("a\nb\n"), 0, 1},
		// A line break is on the line it ends.
		{[]byte("a\nb\n"), 1, 1},
		{[]byte("a\nb\n"), 2, 2},
		{[]byte("a\nb\n"), 3, 2},
		{[]byte("a\nb\n"), 4, 3},
		{[]byte("a\rb\r\nc"), 5, 2},
		{[]byte("a\nb\n"), -1, 1},
		{[]byte("a\nb\n"), math.MinInt, 1},
		{[]byte("a\nb\n"), math.MaxInt, 3},
	} {
		if got := lineAt(tt.content, tt.pos); got != tt.want {
			t.Errorf("lineAt(%q, %d) = %d, want %d", tt.content, tt.pos, got, tt.want)
		}
	}
}

func TestLineBreakLen(t *testing.T) {
	for _, tt := range []struct {
		b    []byte
		want int
	}{
		{nil, 0},
		{[]byte("\n"), 1},
		{[]byte("\n\n"), 1},
		{[]byte("\r\n"), 2},
		{[]byte("\r\na"), 2},
		// A CR alone is no line break, and neither is one further on.
		{[]byte("\r"), 0},
		{[]byte("\ra"), 0},
		{[]byte("\r\r\n"), 0},
		{[]byte("a\n"), 0},
		{[]byte(" \n"), 0},
	} {
		if got := lineBreakLen(tt.b); got != tt.want {
			t.Errorf("lineBreakLen(%q) = %d, want %d", tt.b, got, tt.want)
		}
	}
}

func TestOffsets(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		want         []int
	}{
		{nil, nil, nil},
		{nil, a, nil},
		{a, nil, nil},
		{a, empty, nil},
		{a, []byte("ab"), nil},
		{a, a, []int{0}},
		{[]byte("abcab"), []byte("ab"), []int{0, 3}},
		{[]byte("aaaaa"), []byte("aa"), []int{0, 2}},
		{[]byte("ababa"), []byte("aba"), []int{0}},
		{[]byte("a\nb\na\nb"), []byte("\nb"), []int{1, 5}},
		{[]byte("日本日"), []byte("日"), []int{0, 6}},
	} {
		if got := offsets(tt.content, tt.old); !slices.Equal(got, tt.want) {
			t.Errorf("offsets(%q, %q) = %v, want %v", tt.content, tt.old, got, tt.want)
		}
	}
}

func TestMask(t *testing.T) {
	for _, tt := range []struct{ content, old, want []byte }{
		{nil, a, nil},
		{[]byte("a\nb\n"), nil, []byte("a\nb\n")},
		{[]byte("a\nb\n"), c, []byte("a\nb\n")},
		{[]byte("foo\nbar\nfoo"), []byte("foo"), []byte("\x00\x00\x00\nbar\n\x00\x00\x00")},
		{[]byte("a\nbc\n"), []byte("a\nb"), []byte("\x00\n\x00c\n")},
		{[]byte("a\r\nb\r\n"), []byte("a\r\nb"), []byte("\x00\r\n\x00\r\n")},
		{[]byte("aaa"), []byte("aa"), []byte("\x00\x00a")},
	} {
		if got := Mask(tt.content, tt.old); !slices.Equal(got, tt.want) {
			t.Errorf("Mask(%q, %q) = %q, want %q", tt.content, tt.old, got, tt.want)
		}
	}
}

func TestMaskBefore(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		n       int
		want    []byte
	}{
		{nil, 3, nil},
		{[]byte("ab\r\ncd\n"), 0, []byte("ab\r\ncd\n")},
		{[]byte("ab\r\ncd\n"), 1, []byte("\x00b\r\ncd\n")},
		{[]byte("ab\r\ncd\n"), 5, []byte("\x00\x00\r\n\x00d\n")},
		{[]byte("ab\r\ncd\n"), 7, []byte("\x00\x00\r\n\x00\x00\n")},
		{[]byte("ab\r\ncd\n"), math.MaxInt, []byte("\x00\x00\r\n\x00\x00\n")},
		{[]byte("ab\r\ncd\n"), -1, []byte("ab\r\ncd\n")},
	} {
		if got := MaskBefore(tt.content, tt.n); !slices.Equal(got, tt.want) {
			t.Errorf("MaskBefore(%q, %d) = %q, want %q", tt.content, tt.n, got, tt.want)
		}
	}
}

func TestMaskByte(t *testing.T) {
	for _, tt := range []struct{ c, want byte }{
		{'\n', '\n'},
		{'\r', '\r'},
		{'a', 0},
		{' ', 0},
		{'\t', 0},
		{0, 0},
		{0xff, 0},
	} {
		if got := maskByte(tt.c); got != tt.want {
			t.Errorf("maskByte(%q) = %q, want %q", tt.c, got, tt.want)
		}
	}
}

func TestSummary(t *testing.T) {
	for _, tt := range []struct {
		path  string
		lines []int
		notes []string
		want  string
	}{
		{"app.py", []int{42}, nil, "app.py: replaced at line 42"},
		{"handlers.py", []int{27, 40, 41}, nil, "handlers.py: replaced at lines 27, 40, 41"},
		{"f", []int{3, 3}, nil, "f: replaced at lines 3, 3"},
		{"../a b", []int{1}, []string{"CRLF"}, "../a b: replaced at line 1 (CRLF)"},
		{"f: pair 2", []int{7}, []string{"CRLF", "1 match ends inside an identifier"}, "f: pair 2: replaced at line 7 (CRLF; 1 match ends inside an identifier)"},
	} {
		if got := Summary(tt.path, tt.lines, tt.notes); got != tt.want {
			t.Errorf("Summary(%q, %v, %q) = %q, want %q", tt.path, tt.lines, tt.notes, got, tt.want)
		}
	}
}

func TestNotes(t *testing.T) {
	for _, tt := range []struct {
		content, old, new []byte
		want              []string
	}{
		{nil, a, x, nil},
		{[]byte("a\n"), nil, x, nil},
		{[]byte("x = 1\n"), []byte("x = 1"), []byte("x = 2"), nil},
		// The examples of the README and of the comments.
		{[]byte("max = 1\n"), []byte("x = 1"), []byte("x = 2"), []string{"1 match starts inside an identifier"}},
		{[]byte("returned\n"), []byte("return"), []byte("yield"), []string{"1 match ends inside an identifier"}},
		{[]byte("def f():\n    return 1\n"), []byte("return 1"), []byte("x = 1\nreturn x"), []string{"1 match starts mid-line with a multi-line new block"}},
		{[]byte("import sys\nimport json\n"), []byte("import sys"), []byte("import sys\nimport json"), []string{"the file already contained the new block"}},
		{[]byte("    chunks = _tool_chunks(raw)\n"), []byte("_tool_chunks("), []byte("tool_chunks("), nil},
		{[]byte("max max xs\n"), x, y, []string{"2 matches start inside an identifier", "1 match ends inside an identifier"}},
		{[]byte("axb\naxb\n"), x, []byte("x\n"), []string{"2 matches start inside an identifier", "2 matches end inside an identifier", "2 matches start mid-line with a multi-line new block"}},
		{[]byte("axb\nb\n"), x, []byte("xb\nb"), []string{"1 match starts inside an identifier", "1 match ends inside an identifier", "1 match starts mid-line with a multi-line new block", "the file already contained the new block"}},
		// A deletion has nothing to insert mid-line, nor to be there already.
		{[]byte("a b\n"), b, nil, nil},
		// The file has the new block, which is not the old one and more.
		{[]byte("a\nb\n"), a, b, nil},
	} {
		if got := Notes(tt.content, tt.old, tt.new); !slices.Equal(got, tt.want) {
			t.Errorf("Notes(%q, %q, %q) = %q, want %q", tt.content, tt.old, tt.new, got, tt.want)
		}
	}
}

func TestCountInside(t *testing.T) {
	for _, tt := range []struct {
		content, old                      []byte
		startsInside, endsInside, midLine int
	}{
		{nil, a, 0, 0, 0},
		{a, nil, 0, 0, 0},
		{[]byte("a\na"), a, 0, 0, 0},
		{[]byte("xa\n"), a, 1, 0, 1},
		{[]byte("ax\n"), a, 0, 1, 0},
		{[]byte(" a.\n"), a, 0, 0, 1},
		{[]byte("aaa"), a, 2, 2, 2},
		{[]byte("x(1)\nf(1)\n"), []byte("(1)"), 0, 0, 2},
		{[]byte("f(x)y\n"), []byte("(x)"), 0, 0, 1},
		{[]byte("a\nb_\n"), []byte("a\nb"), 0, 1, 0},
	} {
		if startsInside, endsInside, midLine := countInside(tt.content, tt.old); startsInside != tt.startsInside || endsInside != tt.endsInside || midLine != tt.midLine {
			t.Errorf("countInside(%q, %q) = %d, %d, %d; want %d, %d, %d", tt.content, tt.old, startsInside, endsInside, midLine, tt.startsInside, tt.endsInside, tt.midLine)
		}
	}
}

func TestSplitsIdent(t *testing.T) {
	for _, tt := range []struct {
		before, after []byte
		want          bool
	}{
		{nil, nil, false},
		{a, nil, false},
		{nil, a, false},
		{a, b, true},
		{[]byte(".a"), []byte("1("), true},
		{[]byte("a."), b, false},
		{a, []byte("(b"), false},
		{[]byte("a\n"), b, false},
	} {
		if got := splitsIdent(tt.before, tt.after); got != tt.want {
			t.Errorf("splitsIdent(%q, %q) = %v, want %v", tt.before, tt.after, got, tt.want)
		}
	}
}

func TestIsIdent(t *testing.T) {
	for _, tt := range []struct {
		c    byte
		want bool
	}{
		{'a', true}, {'m', true}, {'z', true}, {'A', true}, {'M', true}, {'Z', true}, {'0', true}, {'5', true}, {'9', true}, {'_', true},
		// Their neighbours in ASCII.
		{'`', false}, {'{', false}, {'@', false}, {'[', false}, {'/', false}, {':', false}, {'^', false},
		{'-', false}, {'$', false}, {' ', false}, {'\n', false}, {0, false}, {0x80, false}, {0xff, false},
	} {
		if got := isIdent(tt.c); got != tt.want {
			t.Errorf("isIdent(%q) = %v, want %v", tt.c, got, tt.want)
		}
	}
}

func TestMatches(t *testing.T) {
	for _, tt := range []struct {
		n                      int
		singular, plural, want string
	}{
		{0, "starts", "start", "0 matches start"},
		{1, "starts", "start", "1 match starts"},
		{2, "ends", "end", "2 matches end"},
		{11, "ends", "end", "11 matches end"},
	} {
		if got := matches(tt.n, tt.singular, tt.plural); got != tt.want {
			t.Errorf("matches(%d, %q, %q) = %q, want %q", tt.n, tt.singular, tt.plural, got, tt.want)
		}
	}
}

func TestMismatch(t *testing.T) {
	for _, tt := range []struct {
		path     string
		lines    []int
		expected int
		hinted   bool
		want     string
	}{
		{"config.go", nil, 1, false, "config.go: old block found 0 times, expected 1; no similar text found, read the file again"},
		{"Makefile", nil, 1, true, "Makefile: old block found 0 times, expected 1"},
		{"handlers.py", []int{27, 40, 41}, 1, true, "handlers.py: old block found 3 times (lines 27, 40, 41), expected 1; widen the old block to match only 1, or pass -n 3 to replace all 3"},
		{"f", []int{5, 5}, 1, false, "f: old block found 2 times (lines 5, 5), expected 1; widen the old block to match only 1, or pass -n 2 to replace all 2"},
		{"handlers.py", []int{27, 40}, 3, true, "handlers.py: old block found 2 times (lines 27, 40), expected 3; pass -n 2"},
		{"f", []int{7}, 2, false, "f: old block found once (line 7), expected 2; pass -n 1, or read the file again"},
	} {
		if got := Mismatch(tt.path, tt.lines, tt.expected, tt.hinted); got != tt.want {
			t.Errorf("Mismatch(%q, %v, %d, %v) = %q, want %q", tt.path, tt.lines, tt.expected, tt.hinted, got, tt.want)
		}
	}
}

func TestPairMismatch(t *testing.T) {
	for _, tt := range []struct {
		label  string
		lines  []int
		hinted bool
		want   string
	}{
		{"handlers.py: pair 2", nil, true, "handlers.py: pair 2: old block found 0 times, expected 1"},
		{"f: pair 1", nil, false, "f: pair 1: old block found 0 times, expected 1; no similar text found, read the file again"},
		{"f: pair 1", []int{1, 3}, false, "f: pair 1: old block found 2 times (lines 1, 3), expected 1; widen the old block to match only 1, or replace all 2 in a call of its own with -n 2"},
		{"f: pair 10", []int{1, 3, 4}, true, "f: pair 10: old block found 3 times (lines 1, 3, 4), expected 1; widen the old block to match only 1, or replace all 3 in a call of its own with -n 3"},
	} {
		if got := PairMismatch(tt.label, tt.lines, tt.hinted); got != tt.want {
			t.Errorf("PairMismatch(%q, %v, %v) = %q, want %q", tt.label, tt.lines, tt.hinted, got, tt.want)
		}
	}
}

func TestStartMismatch(t *testing.T) {
	for _, tt := range []struct {
		path   string
		lines  []int
		hinted bool
		want   string
	}{
		{"f", nil, true, "f: start block found 0 times, expected 1"},
		{"f", nil, false, "f: start block found 0 times, expected 1; no similar text found, read the file again"},
		{"f", []int{1, 3}, false, "f: start block found 2 times (lines 1, 3), expected 1; widen the start block to match only 1"},
		{"f", []int{1, 3}, true, "f: start block found 2 times (lines 1, 3), expected 1; widen the start block to match only 1"},
	} {
		if got := StartMismatch(tt.path, tt.lines, tt.hinted); got != tt.want {
			t.Errorf("StartMismatch(%q, %v, %v) = %q, want %q", tt.path, tt.lines, tt.hinted, got, tt.want)
		}
	}
}

func TestEndMismatch(t *testing.T) {
	for _, tt := range []struct {
		path   string
		start  int
		before []int
		hinted bool
		want   string
	}{
		{"README.md", 8, []int{3}, false, "README.md: end block found 0 times after the start block (line 8); it occurs before the start block, at line 3"},
		{"f", 8, []int{3, 5}, true, "f: end block found 0 times after the start block (line 8); it occurs before the start block, at lines 3, 5"},
		{"f", 1, nil, true, "f: end block found 0 times after the start block (line 1)"},
		{"f", 1, nil, false, "f: end block found 0 times after the start block (line 1); no similar text found, read the file again"},
	} {
		if got := EndMismatch(tt.path, tt.start, tt.before, tt.hinted); got != tt.want {
			t.Errorf("EndMismatch(%q, %d, %v, %v) = %q, want %q", tt.path, tt.start, tt.before, tt.hinted, got, tt.want)
		}
	}
}

// The line that Mismatch and the others like it share.
func TestMismatchLine(t *testing.T) {
	for _, tt := range []struct {
		path, noun string
		lines      []int
		expected   int
		tail       string
		want       string
	}{
		{"f", "old block", nil, 1, "", "f: old block found 0 times, expected 1"},
		{"f", "start block", []int{7}, 3, "", "f: start block found once (line 7), expected 3"},
		{"a%d b", "old block", []int{1, 3}, 1, "; do this", "a%d b: old block found 2 times (lines 1, 3), expected 1; do this"},
	} {
		if got := mismatch(tt.path, tt.noun, tt.lines, tt.expected, tt.tail); got != tt.want {
			t.Errorf("mismatch(%q, %q, %v, %d, %q) = %q, want %q", tt.path, tt.noun, tt.lines, tt.expected, tt.tail, got, tt.want)
		}
	}
}

func TestFindStretch(t *testing.T) {
	for _, tt := range []struct {
		content, start, end []byte
		want                Stretch
	}{
		{nil, a, b, Stretch{End: -1}},
		{[]byte("a\nb\nc\n"), a, c, Stretch{Starts: []int{1}, Begin: 0, End: 5}},
		{[]byte("x\na\nb\nc\n"), []byte("a\nb"), []byte("c\n"), Stretch{Starts: []int{2}, Begin: 2, End: 8}},
		// The first end block after the start block ends the stretch.
		{[]byte("c\na\nc\nc\n"), a, c, Stretch{Starts: []int{2}, Begin: 2, End: 5}},
		{[]byte("(ab)"), a, b, Stretch{Starts: []int{1}, Begin: 1, End: 3}},
		// The two blocks do not share text.
		{[]byte("aba b"), []byte("ab"), []byte("ba"), Stretch{Starts: []int{1}, Begin: 0, End: -1}},
		{[]byte("a\nb\n"), a, a, Stretch{Starts: []int{1}, Begin: 0, End: -1}},
		{[]byte("c\nc\nb\na\n"), a, c, Stretch{Starts: []int{4}, Begin: 6, End: -1, Before: []int{1, 2}}},
		// There is no stretch without one start block.
		{[]byte("a\na\nc\n"), a, c, Stretch{Starts: []int{1, 2}, End: -1}},
		{[]byte("b\nc\n"), a, c, Stretch{End: -1}},
		{[]byte("b\nc\n"), nil, c, Stretch{End: -1}},
	} {
		if got := FindStretch(tt.content, tt.start, tt.end); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("FindStretch(%q, %q, %q) = %+v, want %+v", tt.content, tt.start, tt.end, got, tt.want)
		}
	}
}

func TestLinesOfAStretch(t *testing.T) {
	for _, tt := range []struct {
		stretch     Stretch
		content     []byte
		first, last int
	}{
		{Stretch{Begin: 0, End: 1}, []byte("a\nb\nc\n"), 1, 1},
		{Stretch{Begin: 0, End: 5}, []byte("a\nb\nc\n"), 1, 3},
		// The line break a stretch ends with is on its last line.
		{Stretch{Begin: 2, End: 4}, []byte("a\nb\nc\n"), 2, 2},
		{Stretch{Begin: 1, End: 3}, []byte("a\nb\nc\n"), 1, 2},
		{Stretch{Begin: 0, End: -1}, []byte("a\nb\nc\n"), 1, 1},
		{Stretch{}, nil, 1, 1},
	} {
		if first, last := tt.stretch.Lines(tt.content); first != tt.first || last != tt.last {
			t.Errorf("%+v.Lines(%q) = %d, %d; want %d, %d", tt.stretch, tt.content, first, last, tt.first, tt.last)
		}
	}
}

func TestRangeSummary(t *testing.T) {
	for _, tt := range []struct {
		path        string
		first, last int
		notes       []string
		want        string
	}{
		{"README.md", 3, 8, nil, "README.md: replaced lines 3-8 (6 lines)"},
		{"f", 5, 5, nil, "f: replaced line 5 (1 line)"},
		{"f", 1, 2, []string{"CRLF", "1 match starts inside an identifier"}, "f: replaced lines 1-2 (2 lines; CRLF; 1 match starts inside an identifier)"},
		{"f", 7, 7, []string{"CRLF"}, "f: replaced line 7 (1 line; CRLF)"},
	} {
		if got := RangeSummary(tt.path, tt.first, tt.last, tt.notes); got != tt.want {
			t.Errorf("RangeSummary(%q, %d, %d, %q) = %q, want %q", tt.path, tt.first, tt.last, tt.notes, got, tt.want)
		}
	}
}

func TestRemedy(t *testing.T) {
	for _, tt := range []struct {
		found, expected int
		hinted          bool
		want            string
	}{
		{0, 1, false, "; no similar text found, read the file again"},
		{0, 1, true, ""},
		{0, 5, true, ""},
		{2, 1, false, "; widen the old block to match only 1, or pass -n 2 to replace all 2"},
		{2, 1, true, "; widen the old block to match only 1, or pass -n 2 to replace all 2"},
		{5, 3, false, "; widen the old block to match only 3, or pass -n 5 to replace all 5"},
		{1, 2, false, "; pass -n 1, or read the file again"},
		{2, 3, true, "; pass -n 2"},
	} {
		if got := remedy(tt.found, tt.expected, tt.hinted); got != tt.want {
			t.Errorf("remedy(%d, %d, %v) = %q, want %q", tt.found, tt.expected, tt.hinted, got, tt.want)
		}
	}
}

func TestSurroundings(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		want         string
	}{
		{nil, a, ""},
		{[]byte("a\nb\n"), a, ""},
		{[]byte("a\nb\n"), nil, ""},
		// Several on one line are one place.
		{[]byte("foo foo\n"), []byte("foo"), ""},
		{
			[]byte("\n\n    chunks = _tool_chunks(raw)\n\n    return _tool_chunks(c)\n    return _tool_chunks(c)\n"), []byte("_tool_chunks("),
			`line 3 sits in "    chunks = _tool_chunks(raw)", lines 5, 6 sit in "    return _tool_chunks(c)" (near lines 3, 5, 6)`,
		},
		{[]byte("a\nfoo\nb\nfoo\n"), []byte("foo"), `line 2 follows "a", line 4 follows "b" (near lines 2, 4)`},
		{[]byte("foo\nx\nfoo\nx\nfoo\n"), []byte("foo"), `line 1 starts the file, lines 3, 5 follow "x" (near lines 1, 3, 5)`},
		{[]byte("a\r\nfoo\r\nx foo\r\n"), []byte("foo"), `line 2 follows "a", line 3 sits in "x foo" (near lines 2, 3)`},
		{[]byte("foo foo\nx\nfoo\n"), []byte("foo"), `line 1 starts the file, line 3 follows "x" (near lines 1, 3)`},
		// Following a line and sitting in the same one are different things.
		{[]byte("a b\nb\n"), b, `line 1 sits in "a b", line 2 follows "a b" (near lines 1, 2)`},
	} {
		if got := Surroundings(tt.content, tt.old); got != tt.want {
			t.Errorf("Surroundings(%q, %q) = %q, want %q", tt.content, tt.old, got, tt.want)
		}
	}
}

func TestPlacesOf(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		want         []place
	}{
		{nil, a, nil},
		{a, nil, nil},
		{[]byte("a\nxa\n\na"), a, []place{
			{1, phrases{"starts the file", "starts the file"}},
			{2, phrases{`sits in "xa"`, `sit in "xa"`}},
			{4, phrases{`follows ""`, `follow ""`}},
		}},
		// The first on a line is the one that says what is next to it.
		{[]byte("x\na a\n"), a, []place{{2, phrases{`follows "x"`, `follow "x"`}}}},
	} {
		if got := placesOf(tt.content, tt.old); !slices.Equal(got, tt.want) {
			t.Errorf("placesOf(%q, %q) = %v, want %v", tt.content, tt.old, got, tt.want)
		}
	}
}

func TestSurrounding(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		pos     int
		want    phrases
	}{
		{nil, 0, phrases{"starts the file", "starts the file"}},
		{[]byte("a\nb"), 0, phrases{"starts the file", "starts the file"}},
		{[]byte("a\nb"), 2, phrases{`follows "a"`, `follow "a"`}},
		{[]byte("\nb"), 1, phrases{`follows ""`, `follow ""`}},
		{[]byte("a\r\nb"), 3, phrases{`follows "a"`, `follow "a"`}},
		{[]byte("a\n\tb\r\nc"), 3, phrases{`sits in "\tb"`, `sit in "\tb"`}},
		// An old block that starts with a line break sits in the line it ends.
		{[]byte("ab\nc"), 2, phrases{`sits in "ab"`, `sit in "ab"`}},
		{[]byte(longBytes + "zb"), 121, phrases{`sits in "` + longBytes + `"...`, `sit in "` + longBytes + `"...`}},
		{[]byte("a\nb"), -1, phrases{"starts the file", "starts the file"}},
		{[]byte("a\nb"), math.MaxInt, phrases{`sits in "b"`, `sit in "b"`}},
	} {
		if got := surrounding(tt.content, tt.pos); got != tt.want {
			t.Errorf("surrounding(%q, %d) = %q, want %q", tt.content, tt.pos, got, tt.want)
		}
	}
}

func TestLineHolding(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		pos     int
		want    []byte
	}{
		{nil, 0, nil},
		{[]byte("ab\ncd\r\n\ne"), 0, []byte("ab")},
		{[]byte("ab\ncd\r\n\ne"), 1, []byte("ab")},
		{[]byte("ab\ncd\r\n\ne"), 2, []byte("ab")},
		{[]byte("ab\ncd\r\n\ne"), 3, []byte("cd\r")},
		{[]byte("ab\ncd\r\n\ne"), 6, []byte("cd\r")},
		{[]byte("ab\ncd\r\n\ne"), 7, nil},
		{[]byte("ab\ncd\r\n\ne"), 8, []byte("e")},
		{[]byte("ab\ncd\r\n\ne"), math.MaxInt, []byte("e")},
		{[]byte("ab\ncd\r\n\ne"), -1, []byte("ab")},
		{[]byte("ab\n"), 3, nil},
	} {
		if got := lineHolding(tt.content, tt.pos); !slices.Equal(got, tt.want) {
			t.Errorf("lineHolding(%q, %d) = %q, want %q", tt.content, tt.pos, got, tt.want)
		}
	}
}

func TestGroupPlaces(t *testing.T) {
	for _, tt := range []struct {
		places []place
		want   []placeGroup
	}{
		{nil, nil},
		{[]place{{3, phrases{"p", "ps"}}}, []placeGroup{{[]int{3}, phrases{"p", "ps"}}}},
		{
			[]place{{1, phrases{"q", "qs"}}, {2, phrases{"p", "ps"}}, {5, phrases{"q", "qs"}}, {9, phrases{"p", "ps"}}, {10, phrases{"r", "rs"}}},
			[]placeGroup{{[]int{1, 5}, phrases{"q", "qs"}}, {[]int{2, 9}, phrases{"p", "ps"}}, {[]int{10}, phrases{"r", "rs"}}},
		},
	} {
		if got := groupPlaces(tt.places); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("groupPlaces(%v) = %v, want %v", tt.places, got, tt.want)
		}
	}
}

func TestPlaceLines(t *testing.T) {
	for _, tt := range []struct {
		places []place
		want   []int
	}{
		{nil, nil},
		{[]place{{line: 1}, {line: 4}, {line: 9}}, []int{1, 4, 9}},
	} {
		if got := placeLines(tt.places); !slices.Equal(got, tt.want) {
			t.Errorf("placeLines(%v) = %v, want %v", tt.places, got, tt.want)
		}
	}
}

func TestWithoutLineEnding(t *testing.T) {
	for _, tt := range []struct{ line, want []byte }{
		{nil, nil},
		{a, a},
		{[]byte("a\r"), a},
		{[]byte("\r"), nil},
		{[]byte("a\r\r"), []byte("a\r")},
		{[]byte("\ra "), []byte("\ra ")},
	} {
		if got := withoutLineEnding(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("withoutLineEnding(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestHint(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		noun         string
		want         string
	}{
		// The examples of the README.
		{[]byte("\n\nbuild:\n\tgo build ./...\n"), []byte("build:\n    go build ./..."), "old block", "file line 4 starts with 1 tab, old block line 2 with 4 spaces (near line 3)"},
		{[]byte("\n\n\n\n\treturn describeRun(ws)\n"), []byte("\treturn describeRun(notes)"), "old block", `the closest line is file line 5: "\treturn describeRun(ws)" (near line 5)`},
		{[]byte("package config\n"), []byte("timeout = 30"), "old block", ""},
		{nil, a, "old block", ""},
		{[]byte("a\n"), nil, "old block", ""},
		// Whitespace explains more than the lines around it do.
		{[]byte("a\nb\nc \nd\n"), []byte("a\nb\nc\nd"), "old block", "file line 3 ends with 1 space, old block line 3 with no trailing whitespace (near line 1)"},
		{[]byte("a\nb\nX\nd\n"), []byte("a\nb\nc\nd"), "start block", `lines 1-2 of the start block match file lines 1-2; line 3 differs: file line 3 is "X" (near line 1)`},
		{[]byte("x\r\na\r\nb\r\n"), []byte("a\nb"), "end block", "the file uses CRLF line endings (near line 2)"},
		{[]byte("a\r\nb\nX\n"), []byte("a\nb\nc"), "old block", `the file has mixed line endings; lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is "X" (near line 1)`},
	} {
		if got := Hint(tt.content, tt.old, tt.noun); got != tt.want {
			t.Errorf("Hint(%q, %q, %q) = %q, want %q", tt.content, tt.old, tt.noun, got, tt.want)
		}
	}
}

func TestWhitespaceHint(t *testing.T) {
	for _, tt := range []struct {
		raw, old []byte
		noun     string
		want     string
	}{
		{nil, a, "old block", ""},
		{[]byte("a\nb\n"), c, "old block", ""},
		{[]byte("foo  \nbar\n"), []byte("foo\nbar"), "old block", "file line 1 ends with 2 spaces, old block line 1 with no trailing whitespace (near line 1)"},
		{[]byte("x\n\tfoo\nx\n\tfoo\n"), []byte("  foo"), "end block", "file line 2 starts with 1 tab, end block line 1 with 2 spaces (near lines 2, 4)"},
		{[]byte("a  =\tb\n"), []byte("a  = b"), "old block", "file line 1 has 1 tab where the old block has 1 space (near line 1)"},
		// Whitespace in more than one place is told by the first of them.
		{[]byte("\ta  b \n"), []byte("  a b"), "old block", "file line 1 has 1 tab where the old block has 2 spaces (near line 1)"},
		// A match that starts inside a line is not described.
		{[]byte("x foo  y\n"), []byte("foo y"), "old block", ""},
		// Nothing can be said about a block of blanks.
		{[]byte("a b\n"), []byte("  "), "old block", ""},
		// Whitespace on one side only, inside a line, is another text.
		{[]byte("ab\n"), []byte("a b"), "old block", ""},
		// Line endings come first, and may be all there is.
		{[]byte("a\r\nb\r\n"), []byte("a\nb"), "old block", "the file uses CRLF line endings (near line 1)"},
		{[]byte("a \r\nb\r\n"), []byte("a\nb"), "old block", "the file uses CRLF line endings; file line 1 ends with 1 space, old block line 1 with no trailing whitespace (near line 1)"},
		{[]byte("x\na\r\nb\r\nc\n"), []byte("a\nb\nc"), "old block", "file lines 2-3 end with CRLF, old block lines 1-2 with LF (near line 2)"},
		{[]byte("a\r\n\tb\nc\r\n"), []byte("a\n  b"), "old block", "file line 1 ends with CRLF, old block line 1 with LF; file line 2 starts with 1 tab, old block line 2 with 2 spaces (near line 1)"},
		// CRLF where the block does not run into it is not mentioned.
		{[]byte("x\r\n\ta\nb\n"), []byte("  a\nb"), "old block", "file line 2 starts with 1 tab, old block line 1 with 2 spaces (near line 2)"},
		// A block with CRLF for a file with LF.
		{[]byte("a\nb\n"), []byte("a\r\nb"), "old block", ""},
	} {
		if got := whitespaceHint(tt.raw, tt.old, tt.noun); got != tt.want {
			t.Errorf("whitespaceHint(%q, %q, %q) = %q, want %q", tt.raw, tt.old, tt.noun, got, tt.want)
		}
	}
}

func TestMatchingLines(t *testing.T) {
	for _, tt := range []struct {
		d            difference
		content, old []byte
		want         []int
	}{
		{noDifference, []byte("a\nxa\n"), a, []int{1, 2}},
		{noDifference, []byte("a \n"), []byte("a\n"), nil},
		{trailingDifference, []byte("a \nb\na\t\nb"), []byte("a\nb"), []int{1, 3}},
		{trailingDifference, []byte("\ta \nb"), []byte("a\nb"), nil},
		{leadingDifference, []byte("\ta\n  a\n"), []byte("    a"), []int{1, 2}},
		{leadingDifference, []byte("x\ta\n"), []byte("  a"), nil},
		{innerDifference, []byte("x\na  b\n"), []byte("a\tb"), []int{2}},
		{innerDifference, []byte("xa  b\n"), []byte("a\tb"), nil},
		{leadingDifference, []byte("a\n"), []byte("  "), nil},
		{trailingDifference, []byte("a\n"), nil, nil},
		{leadingDifference, nil, a, nil},
	} {
		if got := matchingLines(tt.d, tt.content, tt.old); !slices.Equal(got, tt.want) {
			t.Errorf("matchingLines(%d, %q, %q) = %v, want %v", tt.d, tt.content, tt.old, got, tt.want)
		}
	}
}

func TestDescribeEndings(t *testing.T) {
	for _, tt := range []struct {
		raw, old []byte
		line     int
		noun     string
		want     string
	}{
		{[]byte("a\nb\n"), []byte("a\nb"), 1, "old block", ""},
		{[]byte("a\r\nb\r\n"), []byte("a\nb"), 1, "old block", "the file uses CRLF line endings"},
		{[]byte("a\r\nb\r\n"), a, 1, "old block", "the file uses CRLF line endings"},
		{[]byte("a\r\nb\n"), []byte("a\nb"), 1, "end block", "file line 1 ends with CRLF, end block line 1 with LF"},
		{[]byte("a\r\nb\n"), b, 2, "old block", ""},
	} {
		if got := describeEndings(tt.raw, tt.old, tt.line, tt.noun); got != tt.want {
			t.Errorf("describeEndings(%q, %q, %d, %q) = %q, want %q", tt.raw, tt.old, tt.line, tt.noun, got, tt.want)
		}
	}
}

func TestTextHint(t *testing.T) {
	for _, tt := range []struct {
		raw, old []byte
		noun     string
		want     string
	}{
		{nil, a, "old block", ""},
		{[]byte("a\nb\n"), c, "old block", ""},
		{[]byte("x\na\nb\nX\n"), []byte("a\nb\nc"), "end block", `lines 1-2 of the end block match file lines 2-3; line 3 differs: file line 4 is "X" (near line 2)`},
		{[]byte("x\nreturn 100;\n"), []byte("return 10;"), "old block", `the closest line is file line 2: "return 100;" (near line 2)`},
		{[]byte("a\r\nb\r\nX\r\n"), []byte("a\nb\nc"), "old block", `the file uses CRLF line endings; lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is "X" (near line 1)`},
		{[]byte("a\r\nreturn 100;\n"), []byte("return 10;"), "old block", `the file has mixed line endings; the closest line is file line 2: "return 100;" (near line 2)`},
		// One line of several in the file is not enough, however long it is.
		{[]byte("return 100;\nb\n"), []byte("return 100;\nc"), "old block", ""},
	} {
		if got := textHint(tt.raw, tt.old, tt.noun); got != tt.want {
			t.Errorf("textHint(%q, %q, %q) = %q, want %q", tt.raw, tt.old, tt.noun, got, tt.want)
		}
	}
}

func TestEndingsNote(t *testing.T) {
	for _, tt := range []struct {
		raw  []byte
		want string
	}{
		{nil, ""},
		{a, ""},
		{[]byte("a\nb\n"), ""},
		{[]byte("a\rb\n"), ""},
		{[]byte("a\r\nb\r\n"), "the file uses CRLF line endings"},
		{[]byte("a\r\nb"), "the file uses CRLF line endings"},
		{[]byte("a\r\nb\n"), "the file has mixed line endings"},
		{[]byte("a\nb\r\n"), "the file has mixed line endings"},
	} {
		if got := endingsNote(tt.raw); got != tt.want {
			t.Errorf("endingsNote(%q) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestJoinNotes(t *testing.T) {
	for _, tt := range []struct{ first, second, want string }{
		{"", "", ""},
		{"one", "", "one"},
		{"", "two", "two"},
		{"one", "two", "one; two"},
	} {
		if got := joinNotes(tt.first, tt.second); got != tt.want {
			t.Errorf("joinNotes(%q, %q) = %q, want %q", tt.first, tt.second, got, tt.want)
		}
	}
}

func TestNormalize(t *testing.T) {
	for _, tt := range []struct {
		d       difference
		b, want []byte
	}{
		{noDifference, []byte(" a  b \n\tc"), []byte(" a  b \n\tc")},
		{trailingDifference, []byte(" a  b \n\tc"), []byte(" a  b\n\tc")},
		{leadingDifference, []byte(" a  b \n\tc"), []byte("a  b \nc")},
		{innerDifference, []byte(" a  b \n\tc"), []byte(" a b \n c")},
		{innerDifference, nil, nil},
		{-1, []byte(" a "), []byte(" a ")},
		{99, []byte(" a "), []byte(" a ")},
	} {
		if got := normalize(tt.d, tt.b); !slices.Equal(got, tt.want) {
			t.Errorf("normalize(%d, %q) = %q, want %q", tt.d, tt.b, got, tt.want)
		}
	}
}

func TestDescribe(t *testing.T) {
	for _, tt := range []struct {
		d            difference
		content, old []byte
		line         int
		noun         string
		want         string
	}{
		{noDifference, []byte("x\n  a =  b\t\n"), []byte("\ta = b "), 2, "old block", ""},
		{trailingDifference, []byte("x\n  a =  b\t\n"), []byte("\ta = b "), 2, "old block", "file line 2 ends with 1 tab, old block line 1 with 1 space"},
		{leadingDifference, []byte("x\n  a =  b\t\n"), []byte("\ta = b "), 2, "end block", "file line 2 starts with 2 spaces, end block line 1 with 1 tab"},
		{innerDifference, []byte("x\n  a =  b\t\n"), []byte("\ta = b "), 2, "old block", "file line 2 has 2 spaces where the old block has 1 tab"},
		{-1, a, b, 1, "old block", ""},
		{99, a, b, 1, "old block", ""},
	} {
		if got := describe(tt.d, tt.content, tt.old, tt.line, tt.noun); got != tt.want {
			t.Errorf("describe(%d, %q, %q, %d, %q) = %q, want %q", tt.d, tt.content, tt.old, tt.line, tt.noun, got, tt.want)
		}
	}
}

func TestTrailingWhitespace(t *testing.T) {
	for _, tt := range []struct{ b, want []byte }{
		{nil, nil},
		{[]byte(" \t "), nil},
		{[]byte("a \t\n b  c\t\n\nd"), []byte("a\n b  c\n\nd")},
		// A CR is no blank, and those before it are not at the end.
		{[]byte("a \r\nb\r "), []byte("a \r\nb\r")},
	} {
		if got := trailingWhitespace(tt.b); !slices.Equal(got, tt.want) {
			t.Errorf("trailingWhitespace(%q) = %q, want %q", tt.b, got, tt.want)
		}
	}
}

func TestDescribeTrailingWhitespace(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		line         int
		noun         string
		want         string
	}{
		{[]byte("a \n"), a, 1, "old block", "file line 1 ends with 1 space, old block line 1 with no trailing whitespace"},
		{[]byte("a\n"), []byte("a\t\t"), 1, "old block", "file line 1 ends with no trailing whitespace, old block line 1 with 2 tabs"},
		// Lines with the same whitespace on both sides are passed over.
		{[]byte("x\na \nb  \nc\n"), []byte("a \nb \nc "), 2, "start block", "file line 3 ends with 2 spaces, start block line 2 with 1 space"},
		{[]byte("a\nb\n"), []byte("a\nb\nc "), 1, "old block", "file line 3 ends with no trailing whitespace, old block line 3 with 1 space"},
		{nil, []byte("a "), 7, "old block", "file line 7 ends with no trailing whitespace, old block line 1 with 1 space"},
	} {
		if got := describeTrailingWhitespace(tt.content, tt.old, tt.line, tt.noun); got != tt.want {
			t.Errorf("describeTrailingWhitespace(%q, %q, %d, %q) = %q, want %q", tt.content, tt.old, tt.line, tt.noun, got, tt.want)
		}
	}
}

func TestTrailing(t *testing.T) {
	for _, tt := range []struct{ line, want []byte }{
		{nil, nil},
		{a, nil},
		{[]byte(" a b"), nil},
		{[]byte(" a \t "), []byte(" \t ")},
		{[]byte("  "), []byte("  ")},
		{[]byte("a \r"), nil},
	} {
		if got := trailing(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("trailing(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestDescribeTrailing(t *testing.T) {
	for _, tt := range []struct {
		ws   []byte
		want string
	}{
		{nil, "no trailing whitespace"},
		{[]byte(" "), "1 space"},
		{[]byte("\t\t"), "2 tabs"},
	} {
		if got := describeTrailing(tt.ws); got != tt.want {
			t.Errorf("describeTrailing(%q) = %q, want %q", tt.ws, got, tt.want)
		}
	}
}

func TestLeadingWhitespace(t *testing.T) {
	for _, tt := range []struct{ b, want []byte }{
		{nil, nil},
		{[]byte(" \t "), nil},
		{[]byte(" \ta \n\n  b  c\nd"), []byte("a \n\nb  c\nd")},
		{[]byte("\r a"), []byte("\r a")},
	} {
		if got := leadingWhitespace(tt.b); !slices.Equal(got, tt.want) {
			t.Errorf("leadingWhitespace(%q) = %q, want %q", tt.b, got, tt.want)
		}
	}
}

func TestDescribeLeadingWhitespace(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		line         int
		noun         string
		want         string
	}{
		{[]byte("\ta\n"), a, 1, "old block", "file line 1 starts with 1 tab, old block line 1 with no indentation"},
		{[]byte("a\n"), []byte("  a"), 1, "old block", "file line 1 starts with no indentation, old block line 1 with 2 spaces"},
		{[]byte("x\n a\n\t b\nc\n"), []byte(" a\n  b\n c"), 2, "end block", "file line 3 starts with mixed tabs and spaces, end block line 2 with 2 spaces"},
		{[]byte("a\n b\n"), []byte("a\nb"), 1, "old block", "file line 2 starts with 1 space, old block line 2 with no indentation"},
		{nil, []byte("\ta"), 7, "old block", "file line 7 starts with no indentation, old block line 1 with 1 tab"},
	} {
		if got := describeLeadingWhitespace(tt.content, tt.old, tt.line, tt.noun); got != tt.want {
			t.Errorf("describeLeadingWhitespace(%q, %q, %d, %q) = %q, want %q", tt.content, tt.old, tt.line, tt.noun, got, tt.want)
		}
	}
}

func TestIndent(t *testing.T) {
	for _, tt := range []struct{ line, want []byte }{
		{nil, nil},
		{[]byte("a  "), nil},
		{[]byte("\t a b"), []byte("\t ")},
		{[]byte("  "), []byte("  ")},
		{[]byte("\r  a"), nil},
	} {
		if got := indent(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("indent(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestDescribeIndent(t *testing.T) {
	for _, tt := range []struct {
		ws   []byte
		want string
	}{
		{nil, "no indentation"},
		{[]byte("    "), "4 spaces"},
		{[]byte("\t"), "1 tab"},
	} {
		if got := describeIndent(tt.ws); got != tt.want {
			t.Errorf("describeIndent(%q) = %q, want %q", tt.ws, got, tt.want)
		}
	}
}

func TestDescribeRun(t *testing.T) {
	for _, tt := range []struct {
		ws   []byte
		want string
	}{
		{[]byte(" "), "1 space"},
		{[]byte("    "), "4 spaces"},
		{[]byte("\t"), "1 tab"},
		{[]byte("\t\t"), "2 tabs"},
		{[]byte("\t "), "mixed tabs and spaces"},
		{[]byte(" \t"), "mixed tabs and spaces"},
		{nil, "0 spaces"},
	} {
		if got := describeRun(tt.ws); got != tt.want {
			t.Errorf("describeRun(%q) = %q, want %q", tt.ws, got, tt.want)
		}
	}
}

func TestInnerWhitespace(t *testing.T) {
	for _, tt := range []struct{ b, want []byte }{
		{nil, nil},
		{[]byte("a\t\tb  c\n \t d \n\ne"), []byte("a b c\n d \n\ne")},
		// Blanks on either side of a line break are two runs.
		{[]byte("a  \n  b"), []byte("a \n b")},
	} {
		if got := innerWhitespace(tt.b); !slices.Equal(got, tt.want) {
			t.Errorf("innerWhitespace(%q) = %q, want %q", tt.b, got, tt.want)
		}
	}
}

func TestCollapse(t *testing.T) {
	for _, tt := range []struct{ line, want []byte }{
		{nil, nil},
		{[]byte("abc"), []byte("abc")},
		{[]byte("a b"), []byte("a b")},
		{[]byte("a\tb"), []byte("a b")},
		{[]byte("  a \t b\t"), []byte(" a b ")},
		{[]byte(" \t "), []byte(" ")},
		{[]byte("日  \r"), []byte("日 \r")},
	} {
		if got := collapse(tt.line); !slices.Equal(got, tt.want) {
			t.Errorf("collapse(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestDescribeInnerWhitespace(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		line         int
		noun         string
		want         string
	}{
		{[]byte("a  b\n"), []byte("a b"), 1, "old block", "file line 1 has 2 spaces where the old block has 1 space"},
		{[]byte("x\na b\nc\td e\n"), []byte("a b\nc d  e"), 2, "end block", "file line 3 has 1 tab where the end block has 1 space"},
		{[]byte("a b\tc\n"), []byte("a b  c"), 1, "old block", "file line 1 has 1 tab where the old block has 2 spaces"},
	} {
		if got := describeInnerWhitespace(tt.content, tt.old, tt.line, tt.noun); got != tt.want {
			t.Errorf("describeInnerWhitespace(%q, %q, %d, %q) = %q, want %q", tt.content, tt.old, tt.line, tt.noun, got, tt.want)
		}
	}
}

func TestDifferingRuns(t *testing.T) {
	for _, tt := range []struct{ a, b, runA, runB []byte }{
		{nil, nil, nil, nil},
		{[]byte("a b"), []byte("a b"), nil, nil},
		{[]byte("a  b"), []byte("a b"), []byte("  "), []byte(" ")},
		{[]byte("a b\tc"), []byte("a b c"), []byte("\t"), []byte(" ")},
		{[]byte(" a"), []byte("\ta"), []byte(" "), []byte("\t")},
		// The first of two that differ.
		{[]byte("a  b c"), []byte("a\tb  c"), []byte("  "), []byte("\t")},
		// One line ends where the other goes on with a run.
		{a, []byte("a \t"), nil, []byte(" \t")},
		{[]byte("a "), a, []byte(" "), nil},
		{[]byte("a b "), []byte("a b"), []byte(" "), nil},
	} {
		if runA, runB := differingRuns(tt.a, tt.b); !slices.Equal(runA, tt.runA) || !slices.Equal(runB, tt.runB) {
			t.Errorf("differingRuns(%q, %q) = %q, %q; want %q, %q", tt.a, tt.b, runA, runB, tt.runA, tt.runB)
		}
	}
}

func TestIsBlank(t *testing.T) {
	for _, tt := range []struct {
		c    byte
		want bool
	}{
		{' ', true}, {'\t', true},
		{'\n', false}, {'\r', false}, {'\v', false}, {'\f', false}, {'a', false}, {0, false}, {0xa0, false},
	} {
		if got := isBlank(tt.c); got != tt.want {
			t.Errorf("isBlank(%q) = %v, want %v", tt.c, got, tt.want)
		}
	}
}

func TestRegion(t *testing.T) {
	for _, tt := range []struct {
		content, old        []byte
		line                int
		oldLines, fileLines [][]byte
	}{
		{[]byte("a\nb\nc\n"), x, 1, [][]byte{x}, [][]byte{a}},
		{[]byte("a\nb\nc\n"), []byte("x\ny"), 2, [][]byte{x, y}, [][]byte{b, c}},
		// A line the file does not have is empty.
		{[]byte("a\nb"), []byte("x\ny"), 2, [][]byte{x, y}, [][]byte{b, nil}},
		{[]byte("a\nb"), x, math.MaxInt, [][]byte{x}, [][]byte{nil}},
		{[]byte("a\nb"), x, math.MinInt, [][]byte{x}, [][]byte{a}},
		{nil, []byte("x\ny"), 5, [][]byte{x, y}, [][]byte{nil, nil}},
	} {
		if oldLines, fileLines := region(tt.content, tt.old, tt.line); !reflect.DeepEqual(oldLines, tt.oldLines) || !reflect.DeepEqual(fileLines, tt.fileLines) {
			t.Errorf("region(%q, %q, %d) = %q, %q; want %q, %q", tt.content, tt.old, tt.line, oldLines, fileLines, tt.oldLines, tt.fileLines)
		}
	}
}

func TestLinesFrom(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		line  int
		want  [][]byte
	}{
		{[][]byte{a, b, c}, 1, [][]byte{a, b, c}},
		{[][]byte{a, b, c}, 3, [][]byte{c}},
		{[][]byte{a, b, c}, 4, [][]byte{}},
		{[][]byte{a, b, c}, math.MaxInt, [][]byte{}},
		{[][]byte{a, b, c}, 0, [][]byte{a, b, c}},
		{[][]byte{a, b, c}, math.MinInt, [][]byte{a, b, c}},
		{nil, 1, nil},
		{nil, 2, nil},
	} {
		if got := linesFrom(tt.lines, tt.line); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("linesFrom(%q, %d) = %q, want %q", tt.lines, tt.line, got, tt.want)
		}
	}
}

func TestDescribeCRLF(t *testing.T) {
	for _, tt := range []struct {
		raw, old []byte
		line     int
		noun     string
		want     string
	}{
		{nil, []byte("a\nb"), 1, "old block", ""},
		{[]byte("a\nb\n"), []byte("a\nb"), 1, "old block", ""},
		{[]byte("a\r\nb\n"), []byte("a\nb"), 1, "old block", "file line 1 ends with CRLF, old block line 1 with LF"},
		{[]byte("x\na\r\nb\r\nc\nd\r\ne"), []byte("a\nb\nc\nd\ne"), 2, "end block", "file lines 2-3, 5 end with CRLF, end block lines 1-2, 4 with LF"},
		// The break after the last line the block covers is not in it, and
		// those above are not either.
		{[]byte("a\nb\r\n"), []byte("a\nb"), 1, "old block", ""},
		{[]byte("x\r\na\nb\n"), []byte("a\nb"), 2, "old block", ""},
		{[]byte("a\r\nb\n"), []byte("a\nb"), 9, "old block", ""},
	} {
		if got := describeCRLF(tt.raw, tt.old, tt.line, tt.noun); got != tt.want {
			t.Errorf("describeCRLF(%q, %q, %d, %q) = %q, want %q", tt.raw, tt.old, tt.line, tt.noun, got, tt.want)
		}
	}
}

func TestCrlfLines(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		n     int
		want  []int
	}{
		{nil, 3, nil},
		{[][]byte{[]byte("a\r\n"), []byte("b\n"), []byte("\r\n"), []byte("d\r\n")}, 4, []int{1, 3, 4}},
		{[][]byte{[]byte("a\r\n"), []byte("b\n"), []byte("\r\n"), []byte("d\r\n")}, 3, []int{1, 3}},
		{[][]byte{[]byte("a\r\n"), []byte("b\r\n")}, 9, []int{1, 2}},
		{[][]byte{[]byte("a\r\n")}, 0, nil},
		{[][]byte{[]byte("a\r\n")}, -1, nil},
		{[][]byte{[]byte("a\r"), []byte("a\r\nb"), []byte("\n")}, 3, nil},
	} {
		if got := crlfLines(tt.lines, tt.n); !slices.Equal(got, tt.want) {
			t.Errorf("crlfLines(%q, %d) = %v, want %v", tt.lines, tt.n, got, tt.want)
		}
	}
}

func TestLineRuns(t *testing.T) {
	for _, tt := range []struct {
		lines []int
		want  string
	}{
		{[]int{7}, "line 7"},
		{[]int{1, 2}, "lines 1-2"},
		{[]int{2, 3, 4, 7}, "lines 2-4, 7"},
		{[]int{1, 3, 5}, "lines 1, 3, 5"},
		{[]int{1, 3, 4, 9, 10, 11}, "lines 1, 3-4, 9-11"},
		{nil, "lines "},
	} {
		if got := lineRuns(tt.lines); got != tt.want {
			t.Errorf("lineRuns(%v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestRunHint(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		noun         string
		line         int
		note         string
	}{
		{nil, []byte("a\nb"), "old block", 0, ""},
		{[]byte("a\nb\n"), a, "old block", 0, ""},
		{[]byte("a\nb\nX\n"), []byte("a\nb\nc"), "old block", 1, `lines 1-2 of the old block match file lines 1-2; line 3 differs: file line 3 is "X"`},
		{[]byte("X\nb\nc\n"), []byte("a\nb\nc"), "end block", 2, `lines 2-3 of the end block match file lines 2-3; line 1 differs: file line 1 is "X"`},
		{[]byte("x\nX\nb\nc\nY\n"), []byte("a\nb\nc\nd"), "old block", 3, "lines 2-3 of the old block match file lines 3-4; lines 1 and 4 differ"},
		// The file ends, or starts, where the line that differs would be.
		{[]byte("a\nb\n"), []byte("a\nb\nc"), "old block", 1, "lines 1-2 of the old block match file lines 1-2; line 3 differs"},
		{[]byte("b\nc\n"), []byte("a\nb\nc"), "old block", 1, "lines 2-3 of the old block match file lines 1-2; line 1 differs"},
		// One line that is the same says nothing, and all of them that none differs.
		{[]byte("a\nX\n"), []byte("a\nb"), "old block", 0, ""},
		{[]byte("a\nb\n"), []byte("a\nb"), "old block", 0, ""},
	} {
		if line, note := runHint(tt.content, tt.old, tt.noun); line != tt.line || note != tt.note {
			t.Errorf("runHint(%q, %q, %q) = %d, %q; want %d, %q", tt.content, tt.old, tt.noun, line, note, tt.line, tt.note)
		}
	}
}

func TestLongestRun(t *testing.T) {
	for _, tt := range []struct {
		fileLines, oldLines [][]byte
		want                run
	}{
		{nil, nil, run{}},
		{[][]byte{a}, nil, run{}},
		{nil, [][]byte{a}, run{}},
		{[][]byte{x, y}, [][]byte{a, b}, run{}},
		{[][]byte{x, b}, [][]byte{a, b}, run{size: 1, file: 1, old: 1}},
		{[][]byte{a, b, x, a, b, c}, [][]byte{a, b, c, d}, run{size: 3, file: 3, old: 0}},
		{[][]byte{x, b, c, d}, [][]byte{a, b, c, d}, run{size: 3, file: 1, old: 1}},
		// The first in the file, and then the first in the old block.
		{[][]byte{c, d, x, a, b}, [][]byte{a, b, y, c, d}, run{size: 2, file: 0, old: 3}},
		{[][]byte{x, a, b}, [][]byte{a, b, y, a, b}, run{size: 2, file: 1, old: 0}},
		{[][]byte{a, a, a}, [][]byte{a, a}, run{size: 2, file: 0, old: 0}},
		// A run may start inside another that is shorter.
		{[][]byte{a, b, a, b, c}, [][]byte{a, b, c}, run{size: 3, file: 2, old: 0}},
		// Lines are compared whole.
		{[][]byte{[]byte("xa"), b, []byte("a ")}, [][]byte{a, b, a}, run{size: 1, file: 1, old: 1}},
	} {
		if got := longestRun(tt.fileLines, tt.oldLines); got != tt.want {
			t.Errorf("longestRun(%q, %q) = %+v, want %+v", tt.fileLines, tt.oldLines, got, tt.want)
		}
	}
}

func TestSameLines(t *testing.T) {
	for _, tt := range []struct {
		a, b [][]byte
		want int
	}{
		{nil, nil, 0},
		{[][]byte{a}, nil, 0},
		{[][]byte{a, b}, [][]byte{a, b}, 2},
		{[][]byte{a, b}, [][]byte{a, b, c}, 2},
		{[][]byte{a, b, c}, [][]byte{a, x, c}, 1},
		{[][]byte{a, b}, [][]byte{b, a}, 0},
	} {
		if got := sameLines(tt.a, tt.b); got != tt.want {
			t.Errorf("sameLines(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestLinesBeside(t *testing.T) {
	for _, tt := range []struct {
		run  run
		size int
		want []int
	}{
		{run{size: 2, old: 0}, 2, nil},
		{run{size: 2, old: 0}, 3, []int{3}},
		{run{size: 2, old: 0}, 9, []int{3}},
		{run{size: 2, old: 1}, 3, []int{1}},
		{run{size: 2, old: 4}, 6, []int{4}},
		{run{size: 2, old: 1}, 4, []int{1, 4}},
		{run{}, 0, nil},
	} {
		if got := linesBeside(tt.run, tt.size); !slices.Equal(got, tt.want) {
			t.Errorf("linesBeside(%+v, %d) = %v, want %v", tt.run, tt.size, got, tt.want)
		}
	}
}

func TestFacingLine(t *testing.T) {
	for _, tt := range []struct {
		fileLines [][]byte
		run       run
		differs   []int
		want      string
	}{
		{[][]byte{a, b, []byte("\tX"), {}}, run{size: 2, file: 0, old: 0}, []int{3}, `: file line 3 is "\tX"`},
		{[][]byte{x, y, b, c}, run{size: 2, file: 2, old: 1}, []int{1}, `: file line 2 is "y"`},
		// An empty line is one, the end of the file is not.
		{[][]byte{a, b, {}, c}, run{size: 2, file: 0, old: 0}, []int{3}, `: file line 3 is ""`},
		{[][]byte{a, b, {}}, run{size: 2, file: 0, old: 0}, []int{3}, ""},
		{[][]byte{b, c}, run{size: 2, file: 0, old: 1}, []int{1}, ""},
		{[][]byte{x, b, c, y}, run{size: 2, file: 1, old: 1}, []int{1, 4}, ""},
		{[][]byte{a, b}, run{size: 2, file: 0, old: 0}, nil, ""},
		{nil, run{}, []int{1}, ""},
	} {
		if got := facingLine(tt.fileLines, tt.run, tt.differs); got != tt.want {
			t.Errorf("facingLine(%q, %+v, %v) = %q, want %q", tt.fileLines, tt.run, tt.differs, got, tt.want)
		}
	}
}

func TestFileLine(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		i     int
		want  []byte
		ok    bool
	}{
		{nil, 0, nil, false},
		{[][]byte{a, {}, b}, 0, a, true},
		{[][]byte{a, {}, b}, 1, empty, true},
		{[][]byte{a, {}, b}, 2, b, true},
		{[][]byte{a, {}, b}, 3, nil, false},
		{[][]byte{a, {}, b}, -1, nil, false},
		// What follows the last line break is no line.
		{[][]byte{a, {}}, 1, nil, false},
		{[][]byte{{}}, 0, nil, false},
	} {
		if got, ok := fileLine(tt.lines, tt.i); !slices.Equal(got, tt.want) || ok != tt.ok {
			t.Errorf("fileLine(%q, %d) = %q, %v; want %q, %v", tt.lines, tt.i, got, ok, tt.want, tt.ok)
		}
	}
}

func TestClosestLine(t *testing.T) {
	for _, tt := range []struct {
		content, old []byte
		line         int
		note         string
	}{
		{nil, []byte("return 10;"), 0, ""},
		{[]byte("x\nreturn 100;\nreturn 101;\n"), []byte("return 10;"), 2, `the closest line is file line 2: "return 100;"`},
		{[]byte("return 1\nreturn 109;\n"), []byte("return 10;"), 2, `the closest line is file line 2: "return 109;"`},
		// A short block, or one of several lines, is like too many lines.
		{[]byte("return;\n"), []byte("return"), 0, ""},
		{[]byte("aaaaaaaa"), []byte("aaaaaaa"), 0, ""},
		{[]byte("aaaaaaaa"), []byte("aaaaaaaab"), 1, `the closest line is file line 1: "aaaaaaaa"`},
		{[]byte("return 100;\n"), []byte("return 100;\nx"), 0, ""},
		// The line has to carry 8 bytes, and half of the block rounded down.
		{[]byte("aaaaaaa"), []byte("aaaaaaab"), 0, ""},
		{[]byte("aaaaaaaa"), []byte("aaaaaaaacccccccc"), 1, `the closest line is file line 1: "aaaaaaaa"`},
		{[]byte("aaaaaaaa"), []byte("aaaaaaaaccccccccc"), 1, `the closest line is file line 1: "aaaaaaaa"`},
		{[]byte("aaaaaaaa"), []byte("aaaaaaaacccccccccc"), 0, ""},
		{[]byte("aaaaaaaa" + longBytes), []byte("aaaaaaaab"), 1, `the closest line is file line 1: "aaaaaaaa` + longBytes[:112] + `"...`},
	} {
		if line, note := closestLine(tt.content, tt.old); line != tt.line || note != tt.note {
			t.Errorf("closestLine(%q, %q) = %d, %q; want %d, %q", tt.content, tt.old, line, note, tt.line, tt.note)
		}
	}
}

func TestMostCarrying(t *testing.T) {
	for _, tt := range []struct {
		lines  [][]byte
		old    []byte
		number int
		text   []byte
		score  int
	}{
		{nil, a, 0, nil, 0},
		{[][]byte{a, b}, nil, 0, nil, 0},
		{[][]byte{x, y, {}}, a, 0, nil, 0},
		{[][]byte{x, []byte("ab"), []byte("abc"), []byte("abcd")}, []byte("abc"), 3, []byte("abc"), 3},
		{[][]byte{[]byte("xb"), []byte("ax")}, []byte("ab"), 1, []byte("xb"), 1},
	} {
		if number, text, score := mostCarrying(tt.lines, tt.old); number != tt.number || !slices.Equal(text, tt.text) || score != tt.score {
			t.Errorf("mostCarrying(%q, %q) = %d, %q, %d; want %d, %q, %d", tt.lines, tt.old, number, text, score, tt.number, tt.text, tt.score)
		}
	}
}

func TestOverlap(t *testing.T) {
	for _, tt := range []struct {
		line, old []byte
		want      int
	}{
		{nil, nil, 0},
		{nil, []byte("abcd"), 0},
		{[]byte("abcd"), nil, 0},
		{[]byte("xyz"), []byte("abcd"), 0},
		{[]byte("abcd"), []byte("abcd"), 4},
		{[]byte("xabcdx"), []byte("abcd"), 4},
		// A head or a tail alone.
		{[]byte("xabx"), []byte("abcd"), 2},
		{[]byte("xbcdx"), []byte("abcd"), 3},
		{[]byte("xbcx"), []byte("abcd"), 0},
		// The tail counts after the head only.
		{[]byte("cdab"), []byte("abcd"), 2},
		// A typo costs the bytes it changed.
		{[]byte("valve := compute(alpha)"), []byte("value := compute(alpha)"), 22},
		{[]byte("return fmt.Sprintf(lines)"), []byte("return fmt.Sprintf(notes)"), 22},
		{[]byte("abab"), []byte("abXab"), 4},
		// The longest head is not always a part of the best two.
		{[]byte("abc abxyz"), []byte("abc-xyz"), 6},
		// No byte of the line counts twice, and none of the block does.
		{[]byte("aba"), []byte("ababa"), 3},
		{[]byte("aaaa"), []byte("aa"), 2},
		// The two may be 16 bytes farther apart than in the block.
		{[]byte("ab" + "----------------" + "cd"), []byte("abcd"), 4},
		{[]byte("ab" + "-----------------" + "cd"), []byte("abcd"), 2},
		{[]byte("ab" + "-------------------" + "cd"), []byte("abxyzcd"), 4},
		{[]byte("ab" + "--------------------" + "cd"), []byte("abxyzcd"), 2},
	} {
		if got := overlap(tt.line, tt.old); got != tt.want {
			t.Errorf("overlap(%q, %q) = %d, want %d", tt.line, tt.old, got, tt.want)
		}
	}
}

func TestCommonPrefix(t *testing.T) {
	for _, tt := range []struct {
		a, b []byte
		want int
	}{
		{nil, nil, 0},
		{a, nil, 0},
		{a, b, 0},
		{[]byte("ab"), []byte("ab"), 2},
		{[]byte("ab"), []byte("abc"), 2},
		{[]byte("abc"), []byte("ab"), 2},
		{[]byte("abxd"), []byte("abyd"), 2},
	} {
		if got := commonPrefix(tt.a, tt.b); got != tt.want {
			t.Errorf("commonPrefix(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestCommonSuffix(t *testing.T) {
	for _, tt := range []struct {
		a, b []byte
		want int
	}{
		{nil, nil, 0},
		{nil, a, 0},
		{a, b, 0},
		{[]byte("ab"), []byte("ab"), 2},
		{[]byte("bc"), []byte("abc"), 2},
		{[]byte("abc"), []byte("bc"), 2},
		{[]byte("axcd"), []byte("aycd"), 2},
	} {
		if got := commonSuffix(tt.a, tt.b); got != tt.want {
			t.Errorf("commonSuffix(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestDifferLines(t *testing.T) {
	for _, tt := range []struct {
		lines []int
		want  string
	}{
		{nil, "no line differs"},
		{[]int{3}, "line 3 differs"},
		{[]int{1, 4}, "lines 1 and 4 differ"},
		{[]int{1, 2, 5}, "lines 1, 2, 5 differ"},
	} {
		if got := differLines(tt.lines); got != tt.want {
			t.Errorf("differLines(%v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestQuoteLine(t *testing.T) {
	for _, tt := range []struct {
		line []byte
		want string
	}{
		{nil, `""`},
		{[]byte("a b"), `"a b"`},
		// What cannot be seen, and what quotes, is escaped as in Go.
		{[]byte("\treturn x\r"), `"\treturn x\r"`},
		{[]byte(`say "\n"`), `"say \"\\n\""`},
		{[]byte("\x00\x1b\x7f\xff"), `"\x00\x1b\x7f\xff"`},
		{[]byte("é日本"), `"é日本"`},
		{[]byte("a\u00a0b"), `"a\u00a0b"`},
		// 120 bytes are shown, and no more.
		{[]byte(longBytes), `"` + longBytes + `"`},
		{[]byte(longBytes + "a"), `"` + longBytes + `"...`},
		{[]byte("aa" + longBytes[:117] + "日"), `"aa` + longBytes[:117] + `\xe6"...`},
	} {
		if got := quoteLine(tt.line); got != tt.want {
			t.Errorf("quoteLine(%q) = %s, want %s", tt.line, got, tt.want)
		}
	}
}

func TestLineList(t *testing.T) {
	for _, tt := range []struct {
		lines []int
		want  string
	}{
		{[]int{7}, "line 7"},
		{[]int{1, 3}, "lines 1, 3"},
		{[]int{2, 2, 9, 10}, "lines 2, 2, 9, 10"},
		{nil, "lines "},
	} {
		if got := lineList(tt.lines); got != tt.want {
			t.Errorf("lineList(%v) = %q, want %q", tt.lines, got, tt.want)
		}
	}
}

func TestTimes(t *testing.T) {
	for _, tt := range []struct {
		n    int
		want string
	}{
		{0, "0 times"},
		{1, "once"},
		{2, "2 times"},
		{11, "11 times"},
	} {
		if got := times(tt.n); got != tt.want {
			t.Errorf("times(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestPlural(t *testing.T) {
	for _, tt := range []struct {
		n    int
		noun string
		want string
	}{
		{0, "space", "0 spaces"},
		{1, "tab", "1 tab"},
		{2, "space", "2 spaces"},
		{11, "line", "11 lines"},
	} {
		if got := plural(tt.n, tt.noun); got != tt.want {
			t.Errorf("plural(%d, %q) = %q, want %q", tt.n, tt.noun, got, tt.want)
		}
	}
}

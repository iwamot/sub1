package block

import (
	"reflect"
	"slices"
	"testing"
)

// The separators tried, and the lines of inputs.
var (
	equals  = []byte("====")
	dashes  = []byte("——")
	percent = []byte("%%%%")
	at      = []byte("@@@@")
	hashes  = []byte("####")
	near    = []byte("==== ")
	a       = []byte("a")
	b       = []byte("b")
	c       = []byte("c")
)

func TestSplit(t *testing.T) {
	for _, tt := range []struct {
		input, sep []byte
		want       Blocks
	}{
		// The first example of --help, and the one that deletes a line.
		{[]byte("old line\n====\nnew line\n====\n"), equals, Blocks{Old: []byte("old line"), New: []byte("new line")}},
		{[]byte("import os\n====\n====\n"), equals, Blocks{Old: []byte("import os"), New: []byte{}}},
		// Only the last line break of each block is dropped.
		{[]byte("  if x:\n    return\n====\n  if x:\n    return None\n====\n"), equals, Blocks{Old: []byte("  if x:\n    return"), New: []byte("  if x:\n    return None")}},
		{[]byte("a\n\n====\n\nb\n====\n"), equals, Blocks{Old: []byte("a\n"), New: []byte("\nb")}},
		{[]byte("\n\n====\na\n====\n"), equals, Blocks{Old: []byte("\n"), New: a}},
		{[]byte("a\n\nb\n====\n\n\n====\n"), equals, Blocks{Old: []byte("a\n\nb"), New: []byte("\n")}},
		// The input need not end with a line break.
		{[]byte("a\n====\nb\n===="), equals, Blocks{Old: a, New: b}},
		// Another separator lets a block hold "====".
		{[]byte("Title\n====\n%%\nTitle\n----\n%%\n"), []byte("%%"), Blocks{Old: []byte("Title\n===="), New: []byte("Title\n----")}},
		{[]byte("a\n——\nb\n——\n"), dashes, Blocks{Old: a, New: b}},
		{[]byte("a\n--\nb\n--\n"), []byte("--"), Blocks{Old: a, New: b}},
		// Only a line that is exactly the separator is one.
		{[]byte("=====\n====\n ====\n====\n"), equals, Blocks{Old: []byte("====="), New: []byte(" ====")}},
		{[]byte("==== \n====\n====\t\n====\n"), equals, Blocks{Old: near, New: []byte("====\t")}},
		{[]byte("a ====\n====\n==== a\n====\n"), equals, Blocks{Old: []byte("a ===="), New: []byte("==== a")}},
		// What the lines hold is taken byte by byte.
		{[]byte("a\r\n====\nb\r\n====\n"), equals, Blocks{Old: []byte("a\r"), New: []byte("b\r")}},
		{[]byte("\x00\xff\n====\n日本語\n====\n"), equals, Blocks{Old: []byte("\x00\xff"), New: []byte("日本語")}},
		{[]byte("a\n====\na \n====\n"), equals, Blocks{Old: a, New: []byte("a ")}},
	} {
		if got, err := Split(tt.input, tt.sep); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("Split(%q, %q) = %q, %v; want %q", tt.input, tt.sep, got, err, tt.want)
		}
	}
}

func TestSplitRefuses(t *testing.T) {
	for _, tt := range []struct {
		input, sep []byte
		want       string
	}{
		{nil, equals, `no input on stdin; pass the old and new blocks as a heredoc (see --help)`},
		{[]byte(""), equals, `no input on stdin; pass the old and new blocks as a heredoc (see --help)`},
		{[]byte("\n"), equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		// The shell ended the heredoc early.
		{[]byte("a\nb\n"), equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[]byte("a\n====\nb\n"), equals, `input ended before the second "====" line; write a "====" line after the new block, or if a content line equals the heredoc terminator, use another terminator`},
		{[]byte("a\n====\n"), equals, `only one "====" line; an empty new block still takes two "====" lines after the old block`},
		{[]byte("a\n==== \nb\n====\n"), equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[]byte("a\n——\nb\n——\t\n"), dashes, `line 4 looks like "——" but has trailing whitespace; remove the spaces or tabs after it`},
		{[]byte("a\n====\nb\n====\nc\n"), equals, `content after the closing "====" line; remove the 1 line after it`},
		{[]byte("a\n====\nb\n====\nc\n====\n"), equals, `found 3 "====" lines, expected 2; a content line equals "====", so pass -d '%%%%' and write %%%% on both separator lines`},
		{[]byte("\n====\nb\n====\n"), equals, `old block is empty; put at least one line before the first "====" line`},
		{[]byte("====\nb\n====\n"), equals, `old block is empty; put at least one line before the first "====" line`},
		{[]byte("====\n====\n"), equals, `old block is empty; put at least one line before the first "====" line`},
		{[]byte("a\nb\n——\na\nb\n——\n"), dashes, `old and new blocks are identical`},
	} {
		if got, err := Split(tt.input, tt.sep); !reflect.DeepEqual(got, Blocks{}) || err == nil || err.Error() != tt.want {
			t.Errorf("Split(%q, %q) = %q, %v; want %q", tt.input, tt.sep, got, err, tt.want)
		}
	}
}

func TestInputLines(t *testing.T) {
	for _, tt := range []struct {
		input []byte
		want  [][]byte
	}{
		{nil, [][]byte{nil}},
		{[]byte("\n"), [][]byte{{}}},
		{[]byte("a"), [][]byte{a}},
		{[]byte("a\n"), [][]byte{a}},
		{[]byte("a\n\n"), [][]byte{a, {}}},
		{[]byte("\na\r\nb"), [][]byte{{}, []byte("a\r"), b}},
	} {
		if got := inputLines(tt.input); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("inputLines(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestCut(t *testing.T) {
	for _, tt := range []struct {
		lines       [][]byte
		sep         []byte
		texts, rest [][]byte
	}{
		{nil, equals, nil, nil},
		{[][]byte{a, b}, equals, nil, [][]byte{a, b}},
		{[][]byte{equals}, equals, [][]byte{{}}, [][]byte{}},
		{[][]byte{a, equals}, equals, [][]byte{a}, [][]byte{}},
		{[][]byte{a, b, equals, c}, equals, [][]byte{[]byte("a\nb")}, [][]byte{c}},
		{[][]byte{a, equals, equals, b, equals}, equals, [][]byte{a, {}, b}, [][]byte{}},
		{[][]byte{a, {}, equals, near, b}, equals, [][]byte{[]byte("a\n")}, [][]byte{near, b}},
		{[][]byte{a, dashes, equals}, dashes, [][]byte{a}, [][]byte{equals}},
		{[][]byte{a, {}, b}, nil, [][]byte{a}, [][]byte{b}},
	} {
		if texts, rest := cut(tt.lines, tt.sep); !reflect.DeepEqual(texts, tt.texts) || !reflect.DeepEqual(rest, tt.rest) {
			t.Errorf("cut(%q, %q) = %q, %q; want %q, %q", tt.lines, tt.sep, texts, rest, tt.texts, tt.rest)
		}
	}
}

func TestCheckTwo(t *testing.T) {
	for _, tt := range []struct {
		lines        [][]byte
		found, after int
		sep          []byte
	}{
		{[][]byte{a, equals, b, equals}, 2, 0, equals},
		{[][]byte{a, equals, equals}, 2, 0, equals},
		// With both separators there, a line like one is text.
		{[][]byte{near, equals, b, equals}, 2, 0, equals},
	} {
		if got := checkTwo(tt.lines, tt.found, tt.after, tt.sep); got != nil {
			t.Errorf("checkTwo(%q, %d, %d) = %v, want nil", tt.lines, tt.found, tt.after, got)
		}
	}
}

func TestCheckTwoRefuses(t *testing.T) {
	for _, tt := range []struct {
		lines        [][]byte
		found, after int
		sep          []byte
		want         string
	}{
		{nil, 0, 0, equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, b}, 0, 2, dashes, `no "——" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, equals, b}, 1, 1, equals, `input ended before the second "====" line; write a "====" line after the new block, or if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, equals}, 1, 0, equals, `only one "====" line; an empty new block still takes two "====" lines after the old block`},
		{[][]byte{a, equals, b, equals, c}, 2, 1, equals, `content after the closing "====" line; remove the 1 line after it`},
		{[][]byte{a, equals, b, equals, c, {}}, 2, 2, equals, `content after the closing "====" line; remove the 2 lines after it`},
		{[][]byte{a, equals, equals, equals}, 3, 0, equals, `found 3 "====" lines, expected 2; a content line equals "====", so pass -d '%%%%' and write %%%% on both separator lines`},
		{[][]byte{a, equals, equals, equals, percent}, 3, 1, equals, `found 3 "====" lines, expected 2; a content line equals "====", so pass -d '@@@@' and write @@@@ on both separator lines`},
		// A line that is a separator but for blanks is named first, as long as
		// a separator is missing or the last one does not close the input.
		{[][]byte{a, near, b, near}, 0, 4, equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{a, near, b, equals}, 1, 0, equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{a, equals, b, near}, 1, 2, equals, `line 4 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{a, equals, equals, near}, 2, 1, equals, `line 4 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{equals, equals, equals, near}, 3, 1, equals, `line 4 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{near, equals, equals, equals}, 3, 0, equals, `found 3 "====" lines, expected 2; a content line equals "====", so pass -d '%%%%' and write %%%% on both separator lines`},
	} {
		if got := checkTwo(tt.lines, tt.found, tt.after, tt.sep); got == nil || got.Error() != tt.want {
			t.Errorf("checkTwo(%q, %d, %d, %q) = %v, want %q", tt.lines, tt.found, tt.after, tt.sep, got, tt.want)
		}
	}
}

func TestSplitPairs(t *testing.T) {
	for _, tt := range []struct {
		input, sep []byte
		want       []Blocks
	}{
		{[]byte("a\n====\nb\n====\n"), equals, []Blocks{{Old: a, New: b}}},
		// The example of the README.
		{
			[]byte("def _tool_chunks(chunks):\n====\ndef tool_chunks(chunks):\n====\n    return _tool_chunks(sys.argv)\n====\n    return tool_chunks(sys.argv)\n====\nimport os\n====\n====\n"), equals,
			[]Blocks{
				{Old: []byte("def _tool_chunks(chunks):"), New: []byte("def tool_chunks(chunks):")},
				{Old: []byte("    return _tool_chunks(sys.argv)"), New: []byte("    return tool_chunks(sys.argv)")},
				{Old: []byte("import os"), New: []byte{}},
			},
		},
		{[]byte("a\n——\n——\n====\n——\nb\n\nc\n——"), dashes, []Blocks{{Old: a, New: []byte{}}, {Old: equals, New: []byte("b\n\nc")}}},
		// Two pairs may have the same new block, or each other's.
		{[]byte("a\n====\nc\n====\nb\n====\nc\n====\n"), equals, []Blocks{{Old: a, New: c}, {Old: b, New: c}}},
		{[]byte("a\n====\nb\n====\nb\n====\na\n====\n"), equals, []Blocks{{Old: a, New: b}, {Old: b, New: a}}},
		// An even number of separators is read as pairs.
		{[]byte("==== \n====\nb\n====\n"), equals, []Blocks{{Old: near, New: b}}},
	} {
		if got, err := SplitPairs(tt.input, tt.sep); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("SplitPairs(%q, %q) = %q, %v; want %q", tt.input, tt.sep, got, err, tt.want)
		}
	}
}

func TestSplitPairsRefuses(t *testing.T) {
	for _, tt := range []struct {
		input, sep []byte
		want       string
	}{
		{nil, equals, `no input on stdin; pass the old and new blocks as a heredoc (see --help)`},
		{[]byte("\n"), equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[]byte("a\n====\nb\n====\nc\n====\nd\n"), equals, `input does not end with a "====" line; if a content line equals the heredoc terminator, use another terminator`},
		{[]byte("a\n====\nb\n====\t\n"), equals, `line 4 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[]byte("a\n====\n"), equals, `found 1 "====" lines, expected an even number with --pairs, two for each pair; if a content line equals "====", pass -d '%%%%' and write %%%% on every separator line`},
		{[]byte("a\n——\n%%%%\n——\nc\n——\n"), dashes, `found 3 "——" lines, expected an even number with --pairs, two for each pair; if a content line equals "——", pass -d '@@@@' and write @@@@ on every separator line`},
		{[]byte("a\n==== \nb\n====\n"), equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[]byte("a\n====\nb\n====\n====\nc\n====\n"), equals, `pair 2: old block is empty; put at least one line before its first "====" line`},
		{[]byte("a\n====\na\n====\n"), equals, `pair 1: old and new blocks are identical`},
		{[]byte("a\n====\nb\n====\na\n====\nc\n====\n"), equals, `pair 1 and pair 2 have the same old block; remove one of them`},
	} {
		if got, err := SplitPairs(tt.input, tt.sep); got != nil || err == nil || err.Error() != tt.want {
			t.Errorf("SplitPairs(%q, %q) = %q, %v; want %q", tt.input, tt.sep, got, err, tt.want)
		}
	}
}

func TestCheckClosed(t *testing.T) {
	for _, tt := range []struct {
		lines        [][]byte
		found, after int
		sep          []byte
	}{
		{[][]byte{equals}, 1, 0, equals},
		{[][]byte{near, equals}, 1, 0, equals},
		{[][]byte{a, equals, b, equals, c, equals}, 3, 0, equals},
	} {
		if got := checkClosed(tt.lines, tt.found, tt.after, tt.sep); got != nil {
			t.Errorf("checkClosed(%q, %d, %d) = %v, want nil", tt.lines, tt.found, tt.after, got)
		}
	}
}

func TestCheckClosedRefuses(t *testing.T) {
	for _, tt := range []struct {
		lines        [][]byte
		found, after int
		sep          []byte
		want         string
	}{
		{nil, 0, 0, equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, b}, 0, 2, dashes, `no "——" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, equals, b}, 1, 1, equals, `input does not end with a "====" line; if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, equals, b, equals, {}}, 2, 1, equals, `input does not end with a "====" line; if a content line equals the heredoc terminator, use another terminator`},
		{[][]byte{a, near}, 0, 2, equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{a, equals, b, near}, 1, 2, equals, `line 4 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
	} {
		if got := checkClosed(tt.lines, tt.found, tt.after, tt.sep); got == nil || got.Error() != tt.want {
			t.Errorf("checkClosed(%q, %d, %d, %q) = %v, want %q", tt.lines, tt.found, tt.after, tt.sep, got, tt.want)
		}
	}
}

func TestCheckEven(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		found int
		sep   []byte
	}{
		{nil, 0, equals},
		{[][]byte{a, equals, b, equals}, 2, equals},
		{[][]byte{a, dashes, b, dashes, c, dashes, dashes}, 4, dashes},
		// An even number of separators is read as pairs.
		{[][]byte{near, equals, b, equals}, 2, equals},
	} {
		if got := checkEven(tt.lines, tt.found, tt.sep); got != nil {
			t.Errorf("checkEven(%q, %d) = %v, want nil", tt.lines, tt.found, got)
		}
	}
}

func TestCheckEvenRefuses(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		found int
		sep   []byte
		want  string
	}{
		{[][]byte{a, equals}, 1, equals, `found 1 "====" lines, expected an even number with --pairs, two for each pair; if a content line equals "====", pass -d '%%%%' and write %%%% on every separator line`},
		{[][]byte{a, dashes, percent, dashes, c, dashes}, 3, dashes, `found 3 "——" lines, expected an even number with --pairs, two for each pair; if a content line equals "——", pass -d '@@@@' and write @@@@ on every separator line`},
		{[][]byte{a, near, b, equals}, 1, equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{a, equals, b, equals, c, []byte("====\t"), equals}, 3, equals, `line 6 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
	} {
		if got := checkEven(tt.lines, tt.found, tt.sep); got == nil || got.Error() != tt.want {
			t.Errorf("checkEven(%q, %d, %q) = %v, want %q", tt.lines, tt.found, tt.sep, got, tt.want)
		}
	}
}

func TestPairUp(t *testing.T) {
	for _, tt := range []struct {
		texts [][]byte
		want  []Blocks
	}{
		{nil, []Blocks{}},
		{[][]byte{a}, []Blocks{}},
		{[][]byte{a, b}, []Blocks{{Old: a, New: b}}},
		{[][]byte{a, b, c}, []Blocks{{Old: a, New: b}}},
		{[][]byte{a, {}, c, a}, []Blocks{{Old: a, New: []byte{}}, {Old: c, New: a}}},
	} {
		if got := pairUp(tt.texts); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("pairUp(%q) = %q, want %q", tt.texts, got, tt.want)
		}
	}
}

func TestCheckPairs(t *testing.T) {
	for _, tt := range []struct {
		pairs []Blocks
		sep   []byte
	}{
		{nil, equals},
		{[]Blocks{{Old: a}}, equals},
		{[]Blocks{{Old: a, New: b}, {Old: b, New: a}}, equals},
		{[]Blocks{{Old: a, New: c}, {Old: b, New: c}, {Old: []byte("a "), New: c}}, equals},
	} {
		if got := checkPairs(tt.pairs, tt.sep); got != nil {
			t.Errorf("checkPairs(%q) = %v, want nil", tt.pairs, got)
		}
	}
}

func TestCheckPairsRefuses(t *testing.T) {
	for _, tt := range []struct {
		pairs []Blocks
		sep   []byte
		want  string
	}{
		{[]Blocks{{New: b}}, equals, `pair 1: old block is empty; put at least one line before its first "====" line`},
		{[]Blocks{{}}, equals, `pair 1: old block is empty; put at least one line before its first "====" line`},
		{[]Blocks{{Old: a, New: b}, {Old: []byte{}, New: b}}, dashes, `pair 2: old block is empty; put at least one line before its first "——" line`},
		{[]Blocks{{Old: a, New: b}, {Old: b, New: b}}, equals, `pair 2: old and new blocks are identical`},
		{[]Blocks{{Old: a, New: b}, {Old: a, New: b}}, equals, `pair 1 and pair 2 have the same old block; remove one of them`},
		{[]Blocks{{Old: a, New: b}, {Old: b, New: c}, {Old: c, New: a}, {Old: b, New: a}}, equals, `pair 2 and pair 4 have the same old block; remove one of them`},
		// The first pair with something wrong is the one named.
		{[]Blocks{{Old: a, New: b}, {Old: a, New: a}, {}}, equals, `pair 2: old and new blocks are identical`},
		{[]Blocks{{Old: a, New: b}, {Old: a, New: c}, {}}, equals, `pair 1 and pair 2 have the same old block; remove one of them`},
	} {
		if got := checkPairs(tt.pairs, tt.sep); got == nil || got.Error() != tt.want {
			t.Errorf("checkPairs(%q, %q) = %v, want %q", tt.pairs, tt.sep, got, tt.want)
		}
	}
}

func TestSplitRange(t *testing.T) {
	for _, tt := range []struct {
		input, sep []byte
		want       Range
	}{
		// The examples of --help and of the README.
		{[]byte("## Old\n====\n## Next\n====\n## Next\n====\n"), equals, Range{Start: []byte("## Old"), End: []byte("## Next"), New: []byte("## Next")}},
		{
			[]byte("## Install\n====\n## Usage\n====\n## Install\n\nInstall it with Homebrew.\n\n## Usage\n====\n"), equals,
			Range{Start: []byte("## Install"), End: []byte("## Usage"), New: []byte("## Install\n\nInstall it with Homebrew.\n\n## Usage")},
		},
		{[]byte("a\nb\n——\nc\n====\n——\n——"), dashes, Range{Start: []byte("a\nb"), End: []byte("c\n===="), New: []byte{}}},
		// The same block may start and end the stretch, or replace it.
		{[]byte("a\n====\na\n====\na\n====\n"), equals, Range{Start: a, End: a, New: a}},
		{[]byte("==== \n====\n\n\n====\nb\n====\n"), equals, Range{Start: near, End: []byte("\n"), New: b}},
	} {
		if got, err := SplitRange(tt.input, tt.sep); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("SplitRange(%q, %q) = %q, %v; want %q", tt.input, tt.sep, got, err, tt.want)
		}
	}
}

func TestSplitRangeRefuses(t *testing.T) {
	for _, tt := range []struct {
		input, sep []byte
		want       string
	}{
		{nil, equals, `no input on stdin; pass the start, end and new blocks as a heredoc (see --help)`},
		{[]byte("a\n"), equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[]byte("a\n====\nb\n====\nc\n"), equals, `input does not end with a "====" line; if a content line equals the heredoc terminator, use another terminator`},
		{[]byte("a\n====\nb\n====\n"), equals, `found 2 "====" lines, expected 3 with --range: one after the start block, one after the end block, and one after the new block, even an empty one`},
		{[]byte("a\n====\nb\n==== \nc\n====\n"), equals, `line 4 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[]byte("a\n——\nb\n——\nc\n——\nd\n——\n"), dashes, `found 4 "——" lines, expected 3 with --range; if a content line equals "——", pass -d '%%%%' and write %%%% on every separator line`},
		{[]byte("====\nb\n====\nc\n====\n"), equals, `start block is empty; put the first lines of the stretch before the first "====" line`},
		{[]byte("a\n====\n====\nc\n====\n"), equals, `end block is empty; put the last lines of the stretch between the first and second "====" lines`},
		{[]byte("====\n====\n====\n"), equals, `start block is empty; put the first lines of the stretch before the first "====" line`},
	} {
		if got, err := SplitRange(tt.input, tt.sep); !reflect.DeepEqual(got, Range{}) || err == nil || err.Error() != tt.want {
			t.Errorf("SplitRange(%q, %q) = %q, %v; want %q", tt.input, tt.sep, got, err, tt.want)
		}
	}
}

func TestCheckThree(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		found int
		sep   []byte
	}{
		{[][]byte{a, equals, b, equals, c, equals}, 3, equals},
		{[][]byte{a, equals, near, equals, equals}, 3, equals},
	} {
		if got := checkThree(tt.lines, tt.found, tt.sep); got != nil {
			t.Errorf("checkThree(%q, %d) = %v, want nil", tt.lines, tt.found, got)
		}
	}
}

func TestCheckThreeRefuses(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		found int
		sep   []byte
		want  string
	}{
		{nil, 0, equals, `found 0 "====" lines, expected 3 with --range: one after the start block, one after the end block, and one after the new block, even an empty one`},
		{[][]byte{a, dashes, b, dashes}, 2, dashes, `found 2 "——" lines, expected 3 with --range: one after the start block, one after the end block, and one after the new block, even an empty one`},
		{[][]byte{a, near, b, equals, equals}, 2, equals, `line 2 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{[][]byte{a, equals, equals, equals, equals}, 4, equals, `found 4 "====" lines, expected 3 with --range; if a content line equals "====", pass -d '%%%%' and write %%%% on every separator line`},
		{[][]byte{near, equals, equals, equals, percent, equals}, 4, equals, `found 4 "====" lines, expected 3 with --range; if a content line equals "====", pass -d '@@@@' and write @@@@ on every separator line`},
	} {
		if got := checkThree(tt.lines, tt.found, tt.sep); got == nil || got.Error() != tt.want {
			t.Errorf("checkThree(%q, %d, %q) = %v, want %q", tt.lines, tt.found, tt.sep, got, tt.want)
		}
	}
}

func TestNoSeparator(t *testing.T) {
	for _, tt := range []struct {
		sep  []byte
		want string
	}{
		{equals, `no "====" line found; if a content line equals the heredoc terminator, use another terminator`},
		{dashes, `no "——" line found; if a content line equals the heredoc terminator, use another terminator`},
		{[]byte(`"`), `no "\"" line found; if a content line equals the heredoc terminator, use another terminator`},
	} {
		if got := noSeparator(tt.sep); got.Error() != tt.want {
			t.Errorf("noSeparator(%q) = %q, want %q", tt.sep, got, tt.want)
		}
	}
}

func TestTrailingWhitespace(t *testing.T) {
	for _, tt := range []struct {
		n    int
		sep  []byte
		want string
	}{
		{1, equals, `line 1 looks like "====" but has trailing whitespace; remove the spaces or tabs after it`},
		{40, dashes, `line 40 looks like "——" but has trailing whitespace; remove the spaces or tabs after it`},
		{2, []byte(`"`), `line 2 looks like "\"" but has trailing whitespace; remove the spaces or tabs after it`},
	} {
		if got := trailingWhitespace(tt.n, tt.sep); got.Error() != tt.want {
			t.Errorf("trailingWhitespace(%d, %q) = %q, want %q", tt.n, tt.sep, got, tt.want)
		}
	}
}

func TestTooManySeparators(t *testing.T) {
	for _, tt := range []struct {
		n     int
		lines [][]byte
		sep   []byte
		want  string
	}{
		{3, [][]byte{a, equals, equals, equals}, equals, `found 3 "====" lines, expected 2; a content line equals "====", so pass -d '%%%%' and write %%%% on both separator lines`},
		{5, [][]byte{percent, at, hashes, dashes}, dashes, `found 5 "——" lines, expected 2; a content line equals "——", so pass -d '———' and write ——— on both separator lines`},
	} {
		if got := tooManySeparators(tt.n, tt.lines, tt.sep); got.Error() != tt.want {
			t.Errorf("tooManySeparators(%d, %q, %q) = %q, want %q", tt.n, tt.lines, tt.sep, got, tt.want)
		}
	}
}

func TestFreeSeparator(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		sep   []byte
		want  []byte
	}{
		{nil, equals, percent},
		{[][]byte{a, equals}, equals, percent},
		{[][]byte{[]byte("a%%%%"), []byte("%%%"), []byte("%%%% ")}, equals, percent},
		{[][]byte{percent}, equals, at},
		{[][]byte{at, percent}, equals, hashes},
		{[][]byte{at, hashes}, equals, percent},
		// With all three taken, the current one grows by its last character.
		{[][]byte{percent, at, hashes, equals}, equals, []byte("=====")},
		{[][]byte{percent, at, hashes, equals, []byte("====="), []byte("======")}, equals, []byte("=======")},
		{[][]byte{percent, at, hashes, []byte("======")}, equals, []byte("=====")},
		{[][]byte{percent, at, hashes}, dashes, []byte("———")},
		{[][]byte{percent, at, hashes}, []byte("ab"), []byte("abb")},
		{[][]byte{percent, at, hashes}, []byte("%%%"), []byte("%%%%%")},
		// One that holds a single quote cannot stand between two, and an empty
		// one has no last character.
		{[][]byte{percent, at, hashes}, []byte("'"), []byte("=====")},
		{[][]byte{percent, at, hashes, []byte("=====")}, []byte("don't"), []byte("======")},
		{[][]byte{percent, at, hashes}, nil, []byte("=====")},
	} {
		if got := freeSeparator(tt.lines, tt.sep); !slices.Equal(got, tt.want) {
			t.Errorf("freeSeparator(%q, %q) = %q, want %q", tt.lines, tt.sep, got, tt.want)
		}
	}
}

func TestHolds(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		s     []byte
		want  bool
	}{
		{nil, a, false},
		{nil, nil, false},
		{[][]byte{a}, a, true},
		{[][]byte{b, c, a}, a, true},
		{[][]byte{b, {}}, nil, true},
		{[][]byte{b, c}, nil, false},
		// Lines are compared whole.
		{[][]byte{[]byte("ab"), []byte("a "), []byte(" a"), []byte("A")}, a, false},
	} {
		if got := holds(tt.lines, tt.s); got != tt.want {
			t.Errorf("holds(%q, %q) = %v, want %v", tt.lines, tt.s, got, tt.want)
		}
	}
}

func TestPlural(t *testing.T) {
	for _, tt := range []struct {
		n    int
		noun string
		want string
	}{
		{0, "line", "0 lines"},
		{1, "line", "1 line"},
		{2, "line", "2 lines"},
		{11, "tab", "11 tabs"},
	} {
		if got := plural(tt.n, tt.noun); got != tt.want {
			t.Errorf("plural(%d, %q) = %q, want %q", tt.n, tt.noun, got, tt.want)
		}
	}
}

func TestNearlySep(t *testing.T) {
	for _, tt := range []struct {
		lines [][]byte
		sep   []byte
		want  int
	}{
		{nil, equals, 0},
		{[][]byte{a, {}, equals}, equals, 0},
		{[][]byte{near}, equals, 1},
		{[][]byte{a, []byte("====\t")}, equals, 2},
		{[][]byte{a, equals, []byte("==== \t ")}, equals, 3},
		{[][]byte{a, near, near}, equals, 2},
		{[][]byte{near, []byte("—— ")}, dashes, 2},
		{[][]byte{[]byte(" ===="), []byte("====="), []byte("==== a"), []byte("===="), []byte("===")}, equals, 0},
		// Only spaces and tabs are looked past.
		{[][]byte{[]byte("====\r"), []byte("====\u00a0")}, equals, 0},
	} {
		if got := nearlySep(tt.lines, tt.sep); got != tt.want {
			t.Errorf("nearlySep(%q, %q) = %d, want %d", tt.lines, tt.sep, got, tt.want)
		}
	}
}

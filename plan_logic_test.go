package main

import (
	"reflect"
	"slices"
	"testing"

	"github.com/iwamot/sub1/internal/block"
	"github.com/iwamot/sub1/internal/occur"
)

const tenLines = "\n\n\n\n\n\n\n\n\n\n"

// The files of the README, with nothing but line breaks where it does not say
// what they hold.
const (
	callSites = tenLines + tenLines + "\n\n\n\n\n\n" +
		"    chunks = _tool_chunks(raw)\n" + tenLines + "\n\n" +
		"    return _tool_chunks(c)\n    return _tool_chunks(c)\n"
	loops = tenLines + tenLines + "\n\n\n\n\n\n" +
		"    if chunk is None:\n        continue\n" + tenLines + "\n" +
		"    if chunk is None:\n        continue\n" + tenLines +
		"\tif chunk is None:\n\t\tcontinue\n"
	script = "import os\nimport sys\n\n\ndef _tool_chunks(chunks):\n    return chunks\n\n\ndef main():\n    return _tool_chunks(sys.argv)\n"
	readme = "# tool\n\n## Install\n\nDownload it.\nUnpack it.\n\n## Usage\n\nRun it.\n"
)

var (
	a = []byte("a")
	b = []byte("b")
	c = []byte("c")
	x = []byte("x")
	y = []byte("y")
)

func TestRefusal(t *testing.T) {
	for _, tt := range []struct {
		lines []string
		want  plan
	}{
		{[]string{"one"}, plan{report: "one", refused: true}},
		{[]string{"one", "  two", "one"}, plan{report: "one\n  two\none", refused: true}},
		{nil, plan{refused: true}},
	} {
		if got := refusal(tt.lines...); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("refusal(%q) = %+v, want %+v", tt.lines, got, tt.want)
		}
	}
}

func TestParseEdit(t *testing.T) {
	for _, tt := range []struct {
		args  cliArgs
		input []byte
		want  edit
	}{
		{cliArgs{expected: 1, separator: "===="}, []byte("a\n====\nb\n====\n"), countedEdit{block.Blocks{Old: a, New: b}, 1}},
		{cliArgs{expected: 3, separator: "%%"}, []byte("a\n%%\n====\n%%\n"), countedEdit{block.Blocks{Old: a, New: []byte("====")}, 3}},
		{cliArgs{expected: 1, pairs: true, separator: "===="}, []byte("a\n====\nb\n====\nb\n====\nc\n====\n"), pairsEdit{{Old: a, New: b}, {Old: b, New: c}}},
		{cliArgs{expected: 1, rangeMode: true, separator: "===="}, []byte("a\n====\nb\n====\nc\n====\n"), rangeEdit{Start: a, End: b, New: c}},
	} {
		if got, err := parseEdit(tt.args, tt.input); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseEdit(%+v, %q) = %q, %v; want %q", tt.args, tt.input, got, err, tt.want)
		}
	}
}

func TestParseEditRefuses(t *testing.T) {
	for _, tt := range []struct {
		args  cliArgs
		input []byte
		want  string
	}{
		{cliArgs{expected: 1, separator: "===="}, nil, "no input on stdin; pass the old and new blocks as a heredoc (see --help)"},
		{cliArgs{expected: 1, separator: "%%"}, []byte("a\n%%\n"), `only one "%%" line; an empty new block still takes two "%%" lines after the old block`},
		{cliArgs{pairs: true, separator: "===="}, []byte("a\n====\na\n====\n"), "pair 1: old and new blocks are identical"},
		{cliArgs{rangeMode: true, separator: "===="}, nil, "no input on stdin; pass the start, end and new blocks as a heredoc (see --help)"},
	} {
		if _, err := parseEdit(tt.args, tt.input); err == nil || err.Error() != tt.want {
			t.Errorf("parseEdit(%+v, %q) = %v, want %q", tt.args, tt.input, err, tt.want)
		}
	}
}

func TestEditsAsCRLF(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		blocks  [][]byte
		want    bool
	}{
		{[]byte("a\r\nb\r\n"), [][]byte{a, []byte("b\nc")}, true},
		{[]byte("a\r\nb\r\n"), nil, true},
		{[]byte("a\r\nb\n"), [][]byte{a}, false},
		{[]byte("a\nb\n"), [][]byte{a}, false},
		{a, [][]byte{a}, false},
		{nil, nil, false},
		// A block that holds a CR says itself what it means.
		{[]byte("a\r\nb\r\n"), [][]byte{a, []byte("b\r\nc")}, false},
		{[]byte("a\r\nb\r\n"), [][]byte{[]byte("\r"), a, b}, false},
	} {
		if got := editsAsCRLF(tt.content, tt.blocks...); got != tt.want {
			t.Errorf("editsAsCRLF(%q, %q) = %v, want %v", tt.content, tt.blocks, got, tt.want)
		}
	}
}

func TestInFile(t *testing.T) {
	for _, tt := range []struct {
		block  []byte
		asCRLF bool
		want   []byte
	}{
		{[]byte("a\nb"), false, []byte("a\nb")},
		{[]byte("a\nb"), true, []byte("a\r\nb")},
		{a, true, a},
		{nil, true, nil},
	} {
		if got := inFile(tt.block, tt.asCRLF); !slices.Equal(got, tt.want) {
			t.Errorf("inFile(%q, %v) = %q, want %q", tt.block, tt.asCRLF, got, tt.want)
		}
	}
}

func TestNotesOn(t *testing.T) {
	for _, tt := range []struct {
		content, old, new []byte
		asCRLF            bool
		want              []string
	}{
		{[]byte("a\n"), a, b, false, nil},
		{[]byte("a\r\n"), a, b, true, []string{"CRLF"}},
		{[]byte("max = 1\n"), []byte("x = 1"), []byte("x = 2"), false, []string{"1 match starts inside an identifier"}},
		{[]byte("ab\r\n"), a, b, true, []string{"CRLF", "1 match ends inside an identifier"}},
	} {
		if got := notesOn(tt.content, tt.old, tt.new, tt.asCRLF); !slices.Equal(got, tt.want) {
			t.Errorf("notesOn(%q, %q, %q, %v) = %q, want %q", tt.content, tt.old, tt.new, tt.asCRLF, got, tt.want)
		}
	}
}

func TestPlanCounted(t *testing.T) {
	for _, tt := range []struct {
		edit    countedEdit
		path    string
		content []byte
		want    plan
	}{
		// The examples of the README.
		{
			countedEdit{block.Blocks{Old: []byte("_tool_chunks("), New: []byte("tool_chunks(")}, 1}, "handlers.py", []byte(callSites),
			plan{refused: true, report: `sub1: handlers.py: old block found 3 times (lines 27, 40, 41), expected 1; widen the old block to match only 1, or pass -n 3 to replace all 3
  hint: line 27 sits in "    chunks = _tool_chunks(raw)", lines 40, 41 sit in "    return _tool_chunks(c)" (near lines 27, 40, 41)`},
		},
		{
			countedEdit{block.Blocks{Old: []byte("_tool_chunks("), New: []byte("tool_chunks(")}, 3}, "handlers.py", []byte(callSites),
			plan{content: []byte(tenLines + tenLines + "\n\n\n\n\n\n    chunks = tool_chunks(raw)\n" + tenLines + "\n\n    return tool_chunks(c)\n    return tool_chunks(c)\n"), report: "handlers.py: replaced at lines 27, 40, 41"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("build:\n    go build ./..."), New: []byte("build:\n    go build -trimpath ./...")}, 1}, "Makefile", []byte("all: build\n\nbuild:\n\tgo build ./...\n"),
			plan{refused: true, report: "sub1: Makefile: old block found 0 times, expected 1\n  hint: file line 4 starts with 1 tab, old block line 2 with 4 spaces (near line 3)"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("\treturn describeRun(notes)"), New: []byte("\treturn describeRun(ws.trimmed())")}, 1}, "occur.go", []byte("\n\n\n\n\treturn describeRun(ws)\n}\n"),
			plan{refused: true, report: "sub1: occur.go: old block found 0 times, expected 1\n  hint: the closest line is file line 5: \"\\treturn describeRun(ws)\" (near line 5)"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("timeout = 30"), New: []byte("timeout = 60")}, 1}, "config.go", []byte("package config\n"),
			plan{refused: true, report: "sub1: config.go: old block found 0 times, expected 1; no similar text found, read the file again"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("    if chunk is None:\n        continue"), New: []byte("    if chunk is None:\n        break")}, 3}, "handlers.py", []byte(loops),
			plan{refused: true, report: "sub1: handlers.py: old block found 2 times (lines 27, 40), expected 3; pass -n 2\n  hint: file line 52 starts with 1 tab, old block line 1 with 4 spaces (near line 52)"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("import os")}, 1}, "handlers.py", []byte("import os\nimport re\n"),
			plan{content: []byte("import re\n"), report: "handlers.py: replaced at line 1"},
		},
		// A file with CRLF is edited as one, and what is said of it is what
		// would be said of one with LF.
		{
			countedEdit{block.Blocks{Old: []byte("a\nb"), New: []byte("x\ny")}, 1}, "f", []byte("a\r\nb\r\nc\r\n"),
			plan{content: []byte("x\r\ny\r\nc\r\n"), report: "f: replaced at line 1 (CRLF)"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("a\n  b"), New: x}, 1}, "f", []byte("a\r\n\tb\r\n"),
			plan{refused: true, report: "sub1: f: old block found 0 times, expected 1\n  hint: file line 2 starts with 1 tab, old block line 2 with 2 spaces (near line 1)"},
		},
		// One that mixes the two is matched as it is.
		{
			countedEdit{block.Blocks{Old: []byte("a\nb"), New: x}, 1}, "f", []byte("a\r\nb\nc\n"),
			plan{refused: true, report: "sub1: f: old block found 0 times, expected 1\n  hint: file line 1 ends with CRLF, old block line 1 with LF (near line 1)"},
		},
		{
			countedEdit{block.Blocks{Old: b, New: []byte("x\ny")}, 1}, "f", []byte("a\r\nb\nc\n"),
			plan{content: []byte("a\r\nx\ny\nc\n"), report: "f: replaced at line 2"},
		},
		{
			countedEdit{block.Blocks{Old: []byte("x = 1"), New: []byte("x = 2")}, 1}, "f", []byte("max = 1\n"),
			plan{content: []byte("max = 2\n"), report: "f: replaced at line 1 (1 match starts inside an identifier)"},
		},
		// Several on one line cannot be told apart by it.
		{
			countedEdit{block.Blocks{Old: a, New: x}, 1}, "f", []byte("a a\n"),
			plan{refused: true, report: "sub1: f: old block found 2 times (lines 1, 1), expected 1; widen the old block to match only 1, or pass -n 2 to replace all 2"},
		},
		{
			countedEdit{block.Blocks{Old: a, New: x}, 1}, "f", nil,
			plan{refused: true, report: "sub1: f: old block found 0 times, expected 1; no similar text found, read the file again"},
		},
	} {
		if got := tt.edit.plan(tt.path, tt.content); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.plan(%q, %q) = %+v, want %+v", tt.edit, tt.path, tt.content, got, tt.want)
		}
	}
}

func TestPlanPairs(t *testing.T) {
	for _, tt := range []struct {
		edit    pairsEdit
		path    string
		content []byte
		want    plan
	}{
		// The examples of the README.
		{
			pairsEdit{
				{Old: []byte("def _tool_chunks(chunks):"), New: []byte("def tool_chunks(chunks):")},
				{Old: []byte("    return _tool_chunks(sys.argv)"), New: []byte("    return tool_chunks(sys.argv)")},
				{Old: []byte("import os")},
			}, "handlers.py", []byte(script),
			plan{
				content: []byte("import sys\n\n\ndef tool_chunks(chunks):\n    return chunks\n\n\ndef main():\n    return tool_chunks(sys.argv)\n"),
				report:  "handlers.py: pair 1: replaced at line 5\nhandlers.py: pair 2: replaced at line 10\nhandlers.py: pair 3: replaced at line 1",
			},
		},
		{
			pairsEdit{
				{Old: []byte("import sys"), New: []byte("import sys\nimport json")},
				{Old: []byte("    return tool_chunks(sys.argv)"), New: []byte("    return tool_chunks(sys.argv[1:])")},
			}, "handlers.py", []byte("import sys\n\n\n\n\n\n\n\n\n\treturn tool_chunks(sys.argv)\n"),
			plan{refused: true, report: "sub1: handlers.py: pair 2: old block found 0 times, expected 1\n  hint: file line 10 starts with 1 tab, old block line 1 with 4 spaces (near line 10)"},
		},
		{
			pairsEdit{{Old: []byte("def _tool_chunks("), New: x}, {Old: []byte("_tool_chunks(chunks)"), New: y}}, "handlers.py", []byte(script),
			plan{refused: true, report: "sub1: handlers.py: pair 2 overlaps pair 1 at line 5; shorten one of the two old blocks so they do not share text"},
		},
		// Every pair that fails is reported.
		{
			pairsEdit{{Old: a, New: x}, {Old: b, New: y}, {Old: []byte("zz"), New: y}}, "f", []byte("a\nb\na\n"),
			plan{refused: true, report: `sub1: f: pair 1: old block found 2 times (lines 1, 3), expected 1; widen the old block to match only 1, or replace all 2 in a call of its own with -n 2
  hint: line 1 starts the file, line 3 follows "b" (near lines 1, 3)
sub1: f: pair 3: old block found 0 times, expected 1; no similar text found, read the file again`},
		},
		// No pair is matched against what another one wrote.
		{
			pairsEdit{{Old: a, New: b}, {Old: b, New: a}}, "f", []byte("a\nb\n"),
			plan{content: []byte("b\na\n"), report: "f: pair 1: replaced at line 1\nf: pair 2: replaced at line 2"},
		},
		// The two halves of a line leave its line break.
		{
			pairsEdit{{Old: a}, {Old: b}}, "f", []byte("ab\nc\n"),
			plan{content: []byte("\nc\n"), report: "f: pair 1: replaced at line 1 (1 match ends inside an identifier)\nf: pair 2: replaced at line 1 (1 match starts inside an identifier)"},
		},
		{
			pairsEdit{{Old: a, New: []byte("x\ny")}, {Old: c}}, "f", []byte("a\r\nb\r\nc\r\n"),
			plan{content: []byte("x\r\ny\r\nb\r\n"), report: "f: pair 1: replaced at line 1 (CRLF)\nf: pair 2: replaced at line 3 (CRLF)"},
		},
		{nil, "f", a, plan{content: a}},
	} {
		if got := tt.edit.plan(tt.path, tt.content); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.plan(%q, %q) = %+v, want %+v", tt.edit, tt.path, tt.content, got, tt.want)
		}
	}
}

func TestPlanPairsByThemselves(t *testing.T) {
	for _, tt := range []struct {
		path    string
		content []byte
		pairs   []block.Blocks
		want    []pairPlan
	}{
		{"f", a, nil, []pairPlan{}},
		{"f", []byte("a\nb\n"), []block.Blocks{{Old: b, New: x}, {Old: []byte("zz")}}, []pairPlan{
			{edits: []occur.Edit{{Start: 2, OldEnd: 3, End: 3, New: x}}, summary: "f: pair 1: replaced at line 2"},
			{failure: []string{"sub1: f: pair 2: old block found 0 times, expected 1; no similar text found, read the file again"}},
		}},
		{"f", []byte("a\r\nb\r\n"), []block.Blocks{{Old: b, New: x}}, []pairPlan{
			{edits: []occur.Edit{{Start: 3, OldEnd: 4, End: 4, New: x}}, summary: "f: pair 1: replaced at line 2 (CRLF)"},
		}},
		// A CR in one pair decides for all of them.
		{"f", []byte("a\r\nb\r\n"), []block.Blocks{{Old: b, New: x}, {Old: []byte("a\r"), New: y}}, []pairPlan{
			{edits: []occur.Edit{{Start: 3, OldEnd: 4, End: 4, New: x}}, summary: "f: pair 1: replaced at line 2"},
			{edits: []occur.Edit{{Start: 0, OldEnd: 2, End: 2, New: y}}, summary: "f: pair 2: replaced at line 1"},
		}},
	} {
		if got := planPairs(tt.path, tt.content, tt.pairs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("planPairs(%q, %q, %q) = %+v, want %+v", tt.path, tt.content, tt.pairs, got, tt.want)
		}
	}
}

func TestTexts(t *testing.T) {
	for _, tt := range []struct {
		pairs []block.Blocks
		want  [][]byte
	}{
		{nil, nil},
		{[]block.Blocks{{Old: a, New: b}, {Old: c}}, [][]byte{a, b, c, nil}},
	} {
		if got := texts(tt.pairs); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("texts(%q) = %q, want %q", tt.pairs, got, tt.want)
		}
	}
}

func TestPlanPair(t *testing.T) {
	for _, tt := range []struct {
		label   string
		content []byte
		pair    block.Blocks
		asCRLF  bool
		want    pairPlan
	}{
		{
			"f: pair 7", []byte("a\nb\nc\n"), block.Blocks{Old: b}, false,
			pairPlan{edits: []occur.Edit{{Start: 2, OldEnd: 3, End: 4}}, summary: "f: pair 7: replaced at line 2"},
		},
		{
			"f: pair 1", []byte("a\r\nb\r\n"), block.Blocks{Old: []byte("a\nb"), New: []byte("x\ny")}, true,
			pairPlan{edits: []occur.Edit{{Start: 0, OldEnd: 4, End: 4, New: []byte("x\r\ny")}}, summary: "f: pair 1: replaced at line 1 (CRLF)"},
		},
		{
			"f: pair 1", []byte("a a\n"), block.Blocks{Old: a, New: x}, false,
			pairPlan{failure: []string{"sub1: f: pair 1: old block found 2 times (lines 1, 1), expected 1; widen the old block to match only 1, or replace all 2 in a call of its own with -n 2"}},
		},
		{
			"f: pair 2", []byte("\ta\r\n"), block.Blocks{Old: []byte("  a"), New: x}, true,
			pairPlan{failure: []string{"sub1: f: pair 2: old block found 0 times, expected 1", "  hint: file line 1 starts with 1 tab, old block line 1 with 2 spaces (near line 1)"}},
		},
	} {
		if got := planPair(tt.label, tt.content, tt.pair, tt.asCRLF); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("planPair(%q, %q, %q, %v) = %+v, want %+v", tt.label, tt.content, tt.pair, tt.asCRLF, got, tt.want)
		}
	}
}

func TestGather(t *testing.T) {
	for _, tt := range []struct {
		plans     []pairPlan
		failures  []string
		sets      [][]occur.Edit
		summaries []string
	}{
		{nil, nil, nil, nil},
		{
			[]pairPlan{{edits: []occur.Edit{{Start: 1}}, summary: "one"}, {edits: []occur.Edit{{Start: 2}}, summary: "two"}},
			nil, [][]occur.Edit{{{Start: 1}}, {{Start: 2}}}, []string{"one", "two"},
		},
		// Each pair keeps its place among the edits, which is its number.
		{
			[]pairPlan{{failure: []string{"no", "  hint"}}, {edits: []occur.Edit{{Start: 2}}, summary: "two"}, {failure: []string{"nor this"}}},
			[]string{"no", "  hint", "nor this"}, [][]occur.Edit{nil, {{Start: 2}}, nil}, []string{"two"},
		},
	} {
		if failures, sets, summaries := gather(tt.plans); !slices.Equal(failures, tt.failures) || !reflect.DeepEqual(sets, tt.sets) || !slices.Equal(summaries, tt.summaries) {
			t.Errorf("gather(%+v) = %q, %v, %q; want %q, %v, %q", tt.plans, failures, sets, summaries, tt.failures, tt.sets, tt.summaries)
		}
	}
}

func TestOverlapReport(t *testing.T) {
	for _, tt := range []struct {
		path    string
		overlap occur.Overlap
		want    string
	}{
		{"handlers.py", occur.Overlap{First: 0, Second: 1, Line: 5}, "sub1: handlers.py: pair 2 overlaps pair 1 at line 5; shorten one of the two old blocks so they do not share text"},
		{"a b", occur.Overlap{First: 2, Second: 9, Line: 1}, "sub1: a b: pair 10 overlaps pair 3 at line 1; shorten one of the two old blocks so they do not share text"},
	} {
		if got := overlapReport(tt.path, tt.overlap); got != tt.want {
			t.Errorf("overlapReport(%q, %+v) = %q, want %q", tt.path, tt.overlap, got, tt.want)
		}
	}
}

func TestPlanRange(t *testing.T) {
	for _, tt := range []struct {
		edit    rangeEdit
		path    string
		content []byte
		want    plan
	}{
		// The examples of the README.
		{
			rangeEdit{Start: []byte("## Install"), End: []byte("## Usage"), New: []byte("## Install\n\nInstall it with Homebrew.\n\n## Usage")}, "README.md", []byte(readme),
			plan{content: []byte("# tool\n\n## Install\n\nInstall it with Homebrew.\n\n## Usage\n\nRun it.\n"), report: "README.md: replaced lines 3-8 (6 lines)"},
		},
		{
			rangeEdit{Start: []byte("## Usage"), End: []byte("## Install"), New: x}, "README.md", []byte(readme),
			plan{refused: true, report: "sub1: README.md: end block found 0 times after the start block (line 8); it occurs before the start block, at line 3"},
		},
		// The first end block after the start block is taken.
		{
			rangeEdit{Start: a, End: b, New: x}, "f", []byte("b\na\nb\nb\n"),
			plan{content: []byte("b\nx\nb\n"), report: "f: replaced lines 2-3 (2 lines)"},
		},
		{
			rangeEdit{Start: []byte("("), End: []byte(")"), New: []byte("()")}, "f", []byte("f(1)\n"),
			plan{content: []byte("f()\n"), report: "f: replaced line 1 (1 line)"},
		},
		// Whole lines are deleted with the line break after them.
		{
			rangeEdit{Start: a, End: b}, "f", []byte("x\na\n1\nb\ny\n"),
			plan{content: []byte("x\ny\n"), report: "f: replaced lines 2-4 (3 lines)"},
		},
		{
			rangeEdit{Start: a, End: []byte("b\nc"), New: []byte("x\ny")}, "f", []byte("a\r\nb\r\nc\r\n"),
			plan{content: []byte("x\r\ny\r\n"), report: "f: replaced lines 1-3 (3 lines; CRLF)"},
		},
		{
			rangeEdit{Start: a, End: b, New: x}, "f", []byte("a\nb\na\n"),
			plan{refused: true, report: "sub1: f: start block found 2 times (lines 1, 3), expected 1; widen the start block to match only 1\n  hint: line 1 starts the file, line 3 follows \"b\" (near lines 1, 3)"},
		},
		{
			rangeEdit{Start: []byte("  a"), End: b, New: x}, "f", []byte("\ta\nb\n"),
			plan{refused: true, report: "sub1: f: start block found 0 times, expected 1\n  hint: file line 1 starts with 1 tab, start block line 1 with 2 spaces (near line 1)"},
		},
		{
			rangeEdit{Start: a, End: []byte("  b"), New: x}, "f", []byte("a\n\tb\n"),
			plan{refused: true, report: "sub1: f: end block found 0 times after the start block (line 1)\n  hint: file line 2 starts with 1 tab, end block line 1 with 2 spaces (near line 2)"},
		},
		// What is like the end block above the start block is no help.
		{
			rangeEdit{Start: a, End: []byte("  b"), New: x}, "f", []byte("\tb\na\nc\n"),
			plan{refused: true, report: "sub1: f: end block found 0 times after the start block (line 2); no similar text found, read the file again"},
		},
	} {
		if got := tt.edit.plan(tt.path, tt.content); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%+v.plan(%q, %q) = %+v, want %+v", tt.edit, tt.path, tt.content, got, tt.want)
		}
	}
}

func TestHintOn(t *testing.T) {
	for _, tt := range []struct {
		content, old, lfOld []byte
		found, expected     int
		asCRLF              bool
		noun                string
		want                string
	}{
		// Too many: how to tell them apart.
		{[]byte("a\nxa\n"), a, a, 2, 1, false, "old block", `line 1 starts the file, line 2 sits in "xa" (near lines 1, 2)`},
		{[]byte("a a\n"), a, a, 2, 1, false, "old block", ""},
		// Too few: what is like the one that is missing, past those found.
		{[]byte("a\nb\na \nb\n"), []byte("a\nb"), []byte("a\nb"), 1, 2, false, "old block", "file line 3 ends with 1 space, old block line 1 with no trailing whitespace (near line 3)"},
		{[]byte("\tb\n"), []byte("  b"), []byte("  b"), 0, 1, false, "end block", "file line 1 starts with 1 tab, end block line 1 with 2 spaces (near line 1)"},
		{[]byte("a\nb\n"), []byte("zz"), []byte("zz"), 0, 1, false, "old block", ""},
		{[]byte("a\nb\n"), []byte("a\nb"), []byte("a\nb"), 1, 2, false, "old block", ""},
		// The line endings of a file with CRLF are not what is missing.
		{[]byte("a\r\nb\r\n\ta\r\nb\r\n"), []byte("a\r\nb"), []byte("a\nb"), 2, 3, true, "old block", ""},
		{[]byte("a\r\n\tb\r\n"), []byte("a\r\n  b"), []byte("a\n  b"), 0, 1, true, "old block", "file line 2 starts with 1 tab, old block line 2 with 2 spaces (near line 1)"},
	} {
		if got := hintOn(tt.content, tt.old, tt.lfOld, tt.found, tt.expected, tt.asCRLF, tt.noun); got != tt.want {
			t.Errorf("hintOn(%q, %q, %q, %d, %d, %v, %q) = %q, want %q", tt.content, tt.old, tt.lfOld, tt.found, tt.expected, tt.asCRLF, tt.noun, got, tt.want)
		}
	}
}

func TestWithHint(t *testing.T) {
	for _, tt := range []struct {
		count, hint string
		want        []string
	}{
		{"f: old block found 0 times, expected 1", "", []string{"sub1: f: old block found 0 times, expected 1"}},
		{"f: old block found 0 times, expected 1", "100%d", []string{"sub1: f: old block found 0 times, expected 1", "  hint: 100%d"}},
	} {
		if got := withHint(tt.count, tt.hint); !slices.Equal(got, tt.want) {
			t.Errorf("withHint(%q, %q) = %q, want %q", tt.count, tt.hint, got, tt.want)
		}
	}
}

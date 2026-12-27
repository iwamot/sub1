package main

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// argUnit is one thing a command line may say: its words, what it sets, and
// the error it causes by itself, if any.
type argUnit struct {
	argv  []string
	set   func(*cliArgs)
	wrong string
}

var argUnits = []argUnit{
	{argv: []string{"-n", "3"}, set: func(a *cliArgs) { a.expected, a.countGiven = 3, true }},
	{argv: []string{"-n", "1"}, set: func(a *cliArgs) { a.expected, a.countGiven = 1, true }},
	{argv: []string{"-d", "%%"}, set: func(a *cliArgs) { a.separator = "%%" }},
	// A value is taken as it is, even one that looks like a flag.
	{argv: []string{"-d", "--"}, set: func(a *cliArgs) { a.separator = "--" }},
	{argv: []string{"-d", "-n"}, set: func(a *cliArgs) { a.separator = "-n" }},
	{argv: []string{"--pairs"}, set: func(a *cliArgs) { a.pairs = true }},
	{argv: []string{"--range"}, set: func(a *cliArgs) { a.rangeMode = true }},
	{argv: []string{"-h"}, set: func(a *cliArgs) { a.showHelp = true }},
	{argv: []string{"--help"}, set: func(a *cliArgs) { a.showHelp = true }},
	{argv: []string{"-v"}, set: func(a *cliArgs) { a.showVersion = true }},
	{argv: []string{"--version"}, set: func(a *cliArgs) { a.showVersion = true }},
	{argv: []string{"--instructions"}, set: func(a *cliArgs) { a.showInstructions = true }},
	{argv: []string{"f.txt"}, set: func(a *cliArgs) { a.path = "f.txt" }},
	{argv: []string{"n"}, set: func(a *cliArgs) { a.path = "n" }},
	{argv: []string{"-n", "0"}, wrong: `-n needs a positive integer, got "0"`},
	{argv: []string{"-n", "-1"}, wrong: `-n needs a positive integer, got "-1"`},
	{argv: []string{"-n", "x"}, wrong: `-n needs a positive integer, got "x"`},
	{argv: []string{"-d", ""}, wrong: "-d needs a non-empty separator"},
	{argv: []string{"--bogus"}, wrong: "unknown flag: --bogus; see --help for the flags"},
	{argv: []string{"-"}, wrong: "unknown flag: -; see --help for the flags"},
}

// argEndings are what a command line may end with: a flag with its value
// missing, or "--" and the file names after it.
var argEndings = []argUnit{
	{},
	{argv: []string{"-n"}, wrong: "-n needs a value"},
	{argv: []string{"-d"}, wrong: "-d needs a value"},
	{argv: []string{"--"}},
	{argv: []string{"--", "f.txt"}, set: func(a *cliArgs) { a.path = "f.txt" }},
	{argv: []string{"--", "-n"}, set: func(a *cliArgs) { a.path = "-n" }},
	{argv: []string{"--", "a", "b"}, wrong: "multiple files given; sub1 edits one file per call"},
}

// Every command line of up to three units and an ending is read as what its
// units say, in whatever order they come, or is refused for something that is
// wrong with it.
func TestParseArgsReadsWhatTheUnitsSay(t *testing.T) {
	var lines [][]argUnit
	frontier := [][]argUnit{nil}
	for range 4 {
		var next [][]argUnit
		for _, line := range frontier {
			for _, ending := range argEndings {
				lines = append(lines, append(slices.Clone(line), ending))
			}
			for _, u := range argUnits {
				next = append(next, append(slices.Clone(line), u))
			}
		}
		frontier = next
	}
	for _, units := range lines {
		want := cliArgs{expected: 1, separator: "===="}
		var argv, wrong []string
		files := 0
		for _, u := range units {
			argv = append(argv, u.argv...)
			if u.wrong != "" {
				wrong = append(wrong, u.wrong)
			}
			if u.set != nil {
				before := want.path
				want.path = ""
				u.set(&want)
				if want.path != "" {
					files++
				} else {
					want.path = before
				}
			}
		}
		if files > 1 {
			wrong = append(wrong, "multiple files given; sub1 edits one file per call")
		}
		if files == 0 && !want.showHelp && !want.showVersion && !want.showInstructions {
			wrong = append(wrong, "no file given; pass the file to edit as the last argument")
		}
		if want.pairs && want.countGiven {
			wrong = append(wrong, "-n cannot be used with --pairs; replace a block that occurs more than once in a call of its own with -n")
		}
		if want.rangeMode && want.countGiven {
			wrong = append(wrong, "-n cannot be used with --range")
		}
		if want.rangeMode && want.pairs {
			wrong = append(wrong, "--pairs cannot be used with --range; replace each stretch in a call of its own")
		}
		given := slices.Clone(argv)
		got, err := parseArgs(argv)
		if !slices.Equal(argv, given) {
			t.Fatalf("parseArgs changed %q to %q", given, argv)
		}
		if len(wrong) == 0 {
			if err != nil || got != want {
				t.Fatalf("parseArgs(%q) = %+v, %v; want %+v", argv, got, err, want)
			}
			continue
		}
		if err == nil || !slices.Contains(wrong, err.Error()) || got != (cliArgs{}) {
			t.Fatalf("parseArgs(%q) = %+v, %v; want one of %q", argv, got, err, wrong)
		}
	}
}

func TestResolveVersionPrefersTheInjectedVersionThenTheRecordedOne(t *testing.T) {
	// Build info a binary may carry, with the version it names when nothing
	// was injected. Without a recorded version the default stays, and only a
	// leading v is dropped from one: a v inside belongs to the version.
	sources := []struct {
		info *debug.BuildInfo
		want string
	}{
		{nil, devVersion},
		{&debug.BuildInfo{}, devVersion},
		{&debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, devVersion},
		{&debug.BuildInfo{Main: debug.Module{Version: "0.0.3"}}, "0.0.3"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v0.0.3"}}, "0.0.3"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v9"}}, "9"},
		{&debug.BuildInfo{Main: debug.Module{Version: "9.9.9"}}, "9.9.9"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v1.0.0-dev"}}, "1.0.0-dev"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v1.2.3-preview.v4+build.v5"}}, "1.2.3-preview.v4+build.v5"},
		{&debug.BuildInfo{Main: debug.Module{Version: "vv1.0.0"}}, "v1.0.0"},
		{&debug.BuildInfo{Main: debug.Module{Version: "v" + devVersion}}, devVersion},
	}
	// A version injected at build time is used as it is, whatever was recorded.
	injected := []string{"1.2.3", "v1.2.3", "9.9.9", "1.0.0-dev", "0.0.0"}
	for _, source := range sources {
		var given debug.BuildInfo
		if source.info != nil {
			given = *source.info
		}
		if got := resolveVersion(devVersion, source.info); got != source.want {
			t.Errorf("info=%+v: resolveVersion(devVersion) = %q, want %q", source.info, got, source.want)
		}
		for _, version := range injected {
			if got := resolveVersion(version, source.info); got != version {
				t.Errorf("info=%+v: resolveVersion(%q) = %q, want it unchanged", source.info, version, got)
			}
		}
		if source.info != nil && !reflect.DeepEqual(*source.info, given) {
			t.Errorf("info changed to %+v", source.info)
		}
	}
}

// A file error is the path as given and what went wrong, without the
// operation and the path of its own an os error carries, and what went wrong
// can still be asked for with errors.Is.
func TestFileErrorNamesThePathAsGivenAndTheCause(t *testing.T) {
	for _, path := range []string{"f.txt", "../d/f.txt", "-n", "stdin", "a: b", "日本語"} {
		for _, cause := range []error{fs.ErrPermission, syscall.ENOENT, syscall.EISDIR, errors.New("open x: y")} {
			for _, own := range []string{"", path, "/elsewhere/.sub1-1"} {
				pathError := &fs.PathError{Op: "open", Path: own, Err: cause}
				for _, err := range []error{cause, pathError, fmt.Errorf("wrapped: %w", pathError)} {
					got := fileError(path, err)
					if got.Error() != path+": "+cause.Error() || !errors.Is(got, cause) {
						t.Errorf("fileError(%q, %#v) = %q, want %q", path, err, got, path+": "+cause.Error())
					}
				}
			}
		}
	}
}

// bare gives what went wrong, without the operation and the path an os error
// wraps it in, and leaves an error with no path as it is.
func TestBareLeavesOnlyTheCause(t *testing.T) {
	for _, cause := range []error{fs.ErrPermission, syscall.ENOSPC, errors.New("open x: y")} {
		if got := bare(cause); got != cause {
			t.Errorf("bare(%v) = %v, want it unchanged", cause, got)
		}
		for _, op := range []string{"open", "lstat", ""} {
			for _, path := range []string{"", "f.txt", "/d/.sub1-1"} {
				err := &fs.PathError{Op: op, Path: path, Err: cause}
				for _, wrapped := range []error{err, fmt.Errorf("wrapped: %w", err)} {
					if got := bare(wrapped); got != cause {
						t.Errorf("bare(%v) = %v, want %v", wrapped, got, cause)
					}
				}
			}
		}
	}
}

// reportOf is mismatchLines with the count line cut down to what it was told
// about the hint.
func reportOf(content, old, lfOld string, expected int, asCRLF bool, noun string) []string {
	count := func(hinted bool) string { return fmt.Sprintf("hinted=%v", hinted) }
	var lines []int
	for from := 0; strings.Contains(content[from:], old); {
		at := from + strings.Index(content[from:], old)
		lines = append(lines, 1+strings.Count(content[:at], "\n"))
		from = at + len(old)
	}
	return mismatchLines(count, []byte(content), []byte(old), []byte(lfOld), lines, expected, asCRLF, noun)
}

var reportFiles = []string{
	"", "x\nx\n", "a\n\tb\n", "a\n\tb\na\n  b\n", "a\n  b\na\n\tb\n", "a\nb\nc\n", "keep\nfoo\nfoo\nbar\n",
	"value := compute(alpha)\nvalue := compute(alpah)\n",
	"def handle(x):\n    return _tool_chunks(x)\ndef retry(x):\n    return _tool_chunks(x)\n",
	"from x\nstart\nmid\nfrom y\n", "no line break", "a \nb\na\nb",
}

var reportOlds = []string{
	"x", "nope", "a\n  b", "value := compute(alpha)", "_tool_chunks(", "foo", "  start", "from  y", "a\nb", "b\nc\nd",
}

// The report is the count line, told whether a hint follows, and the hint
// when there is one. A file that is CRLF throughout gets the report the same
// file with LF gets.
func TestMismatchLinesTellTheCountLineAboutTheHint(t *testing.T) {
	hints := 0
	for _, file := range reportFiles {
		for _, old := range reportOlds {
			for expected := 1; expected <= 3; expected++ {
				if strings.Count(file, old) == expected {
					continue
				}
				for _, noun := range []string{"old block", "start block", "end block"} {
					got := reportOf(file, old, old, expected, false, noun)
					switch {
					case slices.Equal(got, []string{"sub1: hinted=false"}):
					case len(got) == 2 && got[0] == "sub1: hinted=true" && strings.HasPrefix(got[1], "  hint: ") && len(got[1]) > len("  hint: "):
						hints++
					default:
						t.Fatalf("%q, %q, %d: report = %q", file, old, expected, got)
					}
					if !strings.Contains(file, "\n") {
						continue
					}
					crlfFile, crlfOld := strings.ReplaceAll(file, "\n", "\r\n"), strings.ReplaceAll(old, "\n", "\r\n")
					if asCRLF := reportOf(crlfFile, crlfOld, old, expected, true, noun); !slices.Equal(asCRLF, got) {
						t.Fatalf("%q, %q, %d: report with CRLF = %q, with LF %q", file, old, expected, asCRLF, got)
					}
				}
			}
		}
	}
	if hints == 0 {
		t.Fatal("no report had a hint")
	}
}

// With fewer occurrences than expected, the hint is about the text that is
// nearly the block, never about an occurrence that was found, wherever the
// two are in the file. The block is called by the name it was given.
func TestMismatchLinesLookPastTheOccurrencesFound(t *testing.T) {
	for _, tt := range []struct{ old, near, says string }{
		{"a\n  b", "a\n\tb", "starts with 1 tab, NOUN line 2 with 2 spaces"},
		{"a\nb", "a \nb", "ends with 1 space, NOUN line 1 with no trailing whitespace"},
		{"from  y", "from y", "has 1 space where the NOUN has 2 spaces"},
		{"value := compute(alpha)", "value := compute(alpah)", `: "value := compute(alpah)"`},
	} {
		for _, foundBefore := range []int{0, 1, 2} {
			for _, foundAfter := range []int{0, 1, 2} {
				for _, noun := range []string{"old block", "end block"} {
					file := strings.Repeat(tt.old+"\n", foundBefore) + tt.near + "\n" + strings.Repeat(tt.old+"\n", foundAfter)
					line := 1 + foundBefore*(1+strings.Count(tt.old, "\n"))
					got := reportOf(file, tt.old, tt.old, foundBefore+foundAfter+1, false, noun)
					says := strings.ReplaceAll(tt.says, "NOUN", noun)
					if len(got) != 2 || !strings.HasSuffix(got[1], fmt.Sprintf("%s (near line %d)", says, line)) {
						t.Fatalf("%q in %q: report = %q, want %q near line %d", tt.old, file, got, says, line)
					}
				}
			}
		}
	}
}

// With more occurrences than expected, the hint names every line one starts
// on, unless that is a single line.
func TestMismatchLinesNameEveryPlaceFound(t *testing.T) {
	for _, first := range []string{"foo", "a foo", "foo foo", "b"} {
		for _, second := range []string{"foo", "a foo", "foo foo", "b"} {
			for _, third := range []string{"foo", "a foo", "b"} {
				var nums []string
				for i, line := range []string{first, second, third} {
					if strings.Contains(line, "foo") {
						nums = append(nums, fmt.Sprint(i+1))
					}
				}
				file := first + "\n" + second + "\n" + third + "\n"
				if strings.Count(file, "foo") < 2 {
					continue
				}
				got := reportOf(file, "foo", "foo", 1, false, "old block")
				if len(nums) == 1 {
					if len(got) != 1 {
						t.Errorf("%q: report = %q, want no hint", file, got)
					}
					continue
				}
				if want := " (near lines " + strings.Join(nums, ", ") + ")"; len(got) != 2 || !strings.HasSuffix(got[1], want) {
					t.Errorf("%q: report = %q, want it to end with %q", file, got, want)
				}
			}
		}
	}
}

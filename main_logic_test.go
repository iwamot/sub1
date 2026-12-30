package main

import (
	"errors"
	"fmt"
	"io/fs"
	"runtime/debug"
	"syscall"
	"testing"
)

func TestParseArgs(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want cliArgs
	}{
		// The calls that --help shows.
		{[]string{"app.py"}, cliArgs{expected: 1, separator: "====", path: "app.py"}},
		{[]string{"-n", "3", "handlers.py"}, cliArgs{expected: 3, countGiven: true, separator: "====", path: "handlers.py"}},
		{[]string{"--range", "notes.md"}, cliArgs{expected: 1, rangeMode: true, separator: "====", path: "notes.md"}},
		{[]string{"--pairs", "-d", "%%", "--", "-n"}, cliArgs{expected: 1, pairs: true, separator: "%%", path: "-n"}},
		{[]string{"--help"}, cliArgs{showHelp: true, expected: 1, separator: "===="}},
		{[]string{"-v"}, cliArgs{showVersion: true, expected: 1, separator: "===="}},
		{[]string{"--instructions"}, cliArgs{showInstructions: true, expected: 1, separator: "===="}},
	} {
		if got, err := parseArgs(tt.argv); err != nil || got != tt.want {
			t.Errorf("parseArgs(%q) = %+v, %v; want %+v", tt.argv, got, err, tt.want)
		}
	}
}

func TestParseArgsRefuses(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want string
	}{
		{nil, "no file given; pass the file to edit as the last argument"},
		{[]string{"--bogus", "f"}, "unknown flag: --bogus; see --help for the flags"},
		{[]string{"-n", "2", "--pairs", "f"}, "-n cannot be used with --pairs; replace a block that occurs more than once in a call of its own with -n"},
		// What cannot be read comes before what does not go together.
		{[]string{"--pairs", "--range", "a", "b"}, "multiple files given; sub1 edits one file per call"},
	} {
		if got, err := parseArgs(tt.argv); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("parseArgs(%q) = %+v, %v; want %q", tt.argv, got, err, tt.want)
		}
	}
}

func TestReadArgs(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want cliArgs
	}{
		{nil, cliArgs{expected: 1, separator: "===="}},
		{[]string{"f.txt"}, cliArgs{expected: 1, separator: "====", path: "f.txt"}},
		{[]string{"n"}, cliArgs{expected: 1, separator: "====", path: "n"}},
		{[]string{""}, cliArgs{expected: 1, separator: "===="}},
		{[]string{"-h"}, cliArgs{showHelp: true, expected: 1, separator: "===="}},
		{[]string{"--help"}, cliArgs{showHelp: true, expected: 1, separator: "===="}},
		{[]string{"-v"}, cliArgs{showVersion: true, expected: 1, separator: "===="}},
		{[]string{"--version"}, cliArgs{showVersion: true, expected: 1, separator: "===="}},
		{[]string{"--instructions"}, cliArgs{showInstructions: true, expected: 1, separator: "===="}},
		{[]string{"--pairs"}, cliArgs{expected: 1, pairs: true, separator: "===="}},
		{[]string{"--range"}, cliArgs{expected: 1, rangeMode: true, separator: "===="}},
		// A count of 1 is one that was given all the same.
		{[]string{"-n", "1"}, cliArgs{expected: 1, countGiven: true, separator: "===="}},
		{[]string{"-n", "2", "-n", "5"}, cliArgs{expected: 5, countGiven: true, separator: "===="}},
		// A value is taken as it is, even one that looks like a flag.
		{[]string{"-d", "--"}, cliArgs{expected: 1, separator: "--"}},
		{[]string{"-d", "-n", "f"}, cliArgs{expected: 1, separator: "-n", path: "f"}},
		{[]string{"-d", " "}, cliArgs{expected: 1, separator: " "}},
		// Flags may follow the file, but not "--".
		{[]string{"f", "-n", "2", "-d", "%%"}, cliArgs{expected: 2, countGiven: true, separator: "%%", path: "f"}},
		{[]string{"--"}, cliArgs{expected: 1, separator: "===="}},
		{[]string{"--", "--help"}, cliArgs{expected: 1, separator: "====", path: "--help"}},
		{[]string{"--", "--"}, cliArgs{expected: 1, separator: "====", path: "--"}},
		{[]string{"f", "--"}, cliArgs{expected: 1, separator: "====", path: "f"}},
		{
			[]string{"--range", "-h", "-v", "--instructions", "--pairs", "-n", "3"},
			cliArgs{showHelp: true, showVersion: true, showInstructions: true, expected: 3, countGiven: true, pairs: true, rangeMode: true, separator: "===="},
		},
	} {
		if got, err := readArgs(tt.argv); err != nil || got != tt.want {
			t.Errorf("readArgs(%q) = %+v, %v; want %+v", tt.argv, got, err, tt.want)
		}
	}
}

func TestReadArgsRefuses(t *testing.T) {
	for _, tt := range []struct {
		argv []string
		want string
	}{
		{[]string{"-n"}, "-n needs a value"},
		{[]string{"f", "-d"}, "-d needs a value"},
		{[]string{"-n", "0"}, `-n needs a positive integer, got "0"`},
		{[]string{"-n", "--pairs"}, `-n needs a positive integer, got "--pairs"`},
		{[]string{"-d", ""}, "-d needs a non-empty separator"},
		{[]string{"-"}, "unknown flag: -; see --help for the flags"},
		{[]string{"-n3"}, "unknown flag: -n3; see --help for the flags"},
		{[]string{"-h", "-x"}, "unknown flag: -x; see --help for the flags"},
		{[]string{"a", "b"}, "multiple files given; sub1 edits one file per call"},
		{[]string{"a", "--", "b"}, "multiple files given; sub1 edits one file per call"},
		{[]string{"--", "a", "b"}, "multiple files given; sub1 edits one file per call"},
		// A name that is empty, as an unset variable in quotes is, was given.
		{[]string{"", "b"}, "multiple files given; sub1 edits one file per call"},
		{[]string{"a", ""}, "multiple files given; sub1 edits one file per call"},
		{[]string{"--", "", "b"}, "multiple files given; sub1 edits one file per call"},
		// The first thing that is wrong is the one named.
		{[]string{"-x", "-n"}, "unknown flag: -x; see --help for the flags"},
	} {
		if got, err := readArgs(tt.argv); got != (cliArgs{}) || err == nil || err.Error() != tt.want {
			t.Errorf("readArgs(%q) = %+v, %v; want %q", tt.argv, got, err, tt.want)
		}
	}
}

func TestParseCount(t *testing.T) {
	for _, tt := range []struct {
		value string
		want  int
	}{
		{"1", 1},
		{"3", 3},
		{"120", 120},
		{"007", 7},
		{"+2", 2},
	} {
		if got, err := parseCount(tt.value); err != nil || got != tt.want {
			t.Errorf("parseCount(%q) = %d, %v; want %d", tt.value, got, err, tt.want)
		}
	}
}

func TestParseCountRefuses(t *testing.T) {
	for _, tt := range []struct{ value, want string }{
		{"0", `-n needs a positive integer, got "0"`},
		{"-1", `-n needs a positive integer, got "-1"`},
		{"", `-n needs a positive integer, got ""`},
		{"x", `-n needs a positive integer, got "x"`},
		{"1.5", `-n needs a positive integer, got "1.5"`},
		{"2 ", `-n needs a positive integer, got "2 "`},
		{"0x2", `-n needs a positive integer, got "0x2"`},
		{"99999999999999999999", `-n needs a positive integer, got "99999999999999999999"`},
	} {
		if got, err := parseCount(tt.value); got != 0 || err == nil || err.Error() != tt.want {
			t.Errorf("parseCount(%q) = %d, %v; want %q", tt.value, got, err, tt.want)
		}
	}
}

func TestCheckArgs(t *testing.T) {
	for _, tt := range []struct{ args cliArgs }{
		{cliArgs{path: "f"}},
		{cliArgs{path: "f", countGiven: true}},
		{cliArgs{path: "f", pairs: true}},
		{cliArgs{path: "f", rangeMode: true}},
		// What asks about the program itself needs no file.
		{cliArgs{showHelp: true}},
		{cliArgs{showVersion: true}},
		{cliArgs{showInstructions: true}},
	} {
		if got := checkArgs(tt.args); got != nil {
			t.Errorf("checkArgs(%+v) = %v, want nil", tt.args, got)
		}
	}
}

func TestCheckArgsRefuses(t *testing.T) {
	for _, tt := range []struct {
		args cliArgs
		want string
	}{
		{cliArgs{}, "no file given; pass the file to edit as the last argument"},
		{cliArgs{pairs: true, rangeMode: true}, "no file given; pass the file to edit as the last argument"},
		{cliArgs{path: "f", pairs: true, countGiven: true}, "-n cannot be used with --pairs; replace a block that occurs more than once in a call of its own with -n"},
		{cliArgs{path: "f", rangeMode: true, countGiven: true}, "-n cannot be used with --range"},
		{cliArgs{path: "f", rangeMode: true, pairs: true}, "--pairs cannot be used with --range; replace each stretch in a call of its own"},
		{cliArgs{showHelp: true, rangeMode: true, countGiven: true}, "-n cannot be used with --range"},
	} {
		if got := checkArgs(tt.args); got == nil || got.Error() != tt.want {
			t.Errorf("checkArgs(%+v) = %v, want %q", tt.args, got, tt.want)
		}
	}
}

func TestInfoText(t *testing.T) {
	for _, tt := range []struct {
		args    cliArgs
		version string
		want    string
	}{
		{cliArgs{}, "1.2.3", ""},
		{cliArgs{pairs: true, path: "x"}, "1.2.3", ""},
		{cliArgs{showHelp: true}, "1.2.3", helpText},
		{cliArgs{showVersion: true}, "1.2.3", "1.2.3\n"},
		{cliArgs{showVersion: true}, "", "\n"},
		{cliArgs{showInstructions: true}, "1.2.3", instructionsText},
		{cliArgs{showInstructions: true, showVersion: true, showHelp: true, path: "x"}, "1.2.3", helpText},
		{cliArgs{showInstructions: true, showVersion: true}, "1.2.3", "1.2.3\n"},
	} {
		if got := infoText(tt.args, tt.version); got != tt.want {
			t.Errorf("infoText(%+v, %q) = %q, want %q", tt.args, tt.version, got, tt.want)
		}
	}
}

func TestResolveVersion(t *testing.T) {
	for _, tt := range []struct {
		injected string
		info     *debug.BuildInfo
		want     string
	}{
		// What GoReleaser put in comes first, as it is.
		{"1.2.3", nil, "1.2.3"},
		{"1.2.3", &debug.BuildInfo{Main: debug.Module{Version: "v4.5.6"}}, "1.2.3"},
		{"v1.2.3", nil, "v1.2.3"},
		{"", nil, ""},
		// What go install recorded, in the same spelling.
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "v4.5.6"}}, "4.5.6"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "4.5.6"}}, "4.5.6"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "v4.5.6-preview.v2+build.v3"}}, "4.5.6-preview.v2+build.v3"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-20260102030405-abcdef123456"}}, "0.0.0-20260102030405-abcdef123456"},
		// go build and go run may record none.
		{devVersion, nil, "0.0.0-dev"},
		{devVersion, &debug.BuildInfo{}, "0.0.0-dev"},
		{devVersion, &debug.BuildInfo{Main: debug.Module{Version: "(devel)"}}, "0.0.0-dev"},
	} {
		if got := resolveVersion(tt.injected, tt.info); got != tt.want {
			t.Errorf("resolveVersion(%q, %+v) = %q, want %q", tt.injected, tt.info, got, tt.want)
		}
	}
}

func TestWaitsForTyping(t *testing.T) {
	for _, tt := range []struct {
		mode fs.FileMode
		null bool
		err  error
		want bool
	}{
		// A terminal.
		{fs.ModeDevice | fs.ModeCharDevice | 0o620, false, nil, true},
		{fs.ModeCharDevice, false, nil, true},
		// The null device, which a closed stdin is too.
		{fs.ModeDevice | fs.ModeCharDevice | 0o666, true, nil, false},
		// A heredoc is a file or a pipe.
		{0o600, false, nil, false},
		{fs.ModeNamedPipe | 0o600, false, nil, false},
		{fs.ModeSocket | 0o777, false, nil, false},
		{fs.ModeDevice | 0o660, false, nil, false},
		{fs.ModeDir | 0o755, false, nil, false},
		// It is not known what stdin is.
		{0, false, syscall.EBADF, false},
		{fs.ModeCharDevice, false, fs.ErrClosed, false},
	} {
		if got := waitsForTyping(tt.mode, tt.null, tt.err); got != tt.want {
			t.Errorf("waitsForTyping(%v, %v, %v) = %v, want %v", tt.mode, tt.null, tt.err, got, tt.want)
		}
	}
}

func TestTerminalError(t *testing.T) {
	for _, tt := range []struct {
		rangeMode bool
		want      string
	}{
		{false, "stdin is a terminal; pass the old and new blocks in a heredoc (see --help)"},
		{true, "stdin is a terminal; pass the start, end and new blocks in a heredoc (see --help)"},
	} {
		if got := terminalError(tt.rangeMode); got.Error() != tt.want {
			t.Errorf("terminalError(%v) = %q, want %q", tt.rangeMode, got, tt.want)
		}
	}
}

// Errors as the os package gives them, and one it does not.
var (
	errPlain  = errors.New("open x: y")
	errGone   = &fs.PathError{Op: "open", Path: "/elsewhere/f", Err: syscall.ENOENT}
	errDir    = &fs.PathError{Op: "read", Path: "/dev/stdin", Err: syscall.EISDIR}
	errDenied = &fs.PathError{Op: "open", Path: "/elsewhere/f", Err: syscall.EACCES}
)

func TestComplaint(t *testing.T) {
	for _, tt := range []struct {
		err  error
		want string
	}{
		{errPlain, "sub1: open x: y"},
		{errMultipleFiles, "sub1: multiple files given; sub1 edits one file per call"},
		{errors.New("100%d"), "sub1: 100%d"},
	} {
		if got := complaint(tt.err); got != tt.want {
			t.Errorf("complaint(%v) = %q, want %q", tt.err, got, tt.want)
		}
	}
}

func TestFileError(t *testing.T) {
	for _, tt := range []struct {
		path string
		err  error
		want string
	}{
		{"f.txt", errGone, "f.txt: no such file or directory"},
		{"stdin", errDir, "stdin: is a directory"},
		{"../a: b", fmt.Errorf("wrapped: %w", errGone), "../a: b: no such file or directory"},
		{"日本語", syscall.ENOSPC, "日本語: no space left on device"},
		// What the atomicfile package says is kept whole.
		{"f.txt", fmt.Errorf("cannot write the file: %w", syscall.EACCES), "f.txt: cannot write the file: permission denied"},
		{"%s", errPlain, "%s: open x: y"},
	} {
		if got := fileError(tt.path, tt.err); got.Error() != tt.want {
			t.Errorf("fileError(%q, %v) = %q, want %q", tt.path, tt.err, got, tt.want)
		}
	}
}

func TestBare(t *testing.T) {
	for _, tt := range []struct{ err, want error }{
		{nil, nil},
		{errPlain, errPlain},
		{syscall.ENOSPC, syscall.ENOSPC},
		{errGone, syscall.ENOENT},
		{fmt.Errorf("wrapped: %w", errDenied), syscall.EACCES},
		{&fs.PathError{Op: "lstat", Path: "f", Err: errPlain}, errPlain},
	} {
		if got := bare(tt.err); got != tt.want {
			t.Errorf("bare(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestReadError(t *testing.T) {
	for _, tt := range []struct {
		path string
		err  error
		want string
	}{
		{"f.txt", errDenied, "f.txt: cannot read the file: permission denied"},
		{"f.txt", fs.ErrPermission, "f.txt: cannot read the file: permission denied"},
		{"f.txt", &fs.PathError{Op: "open", Path: "f.txt", Err: syscall.EPERM}, "f.txt: cannot read the file: operation not permitted"},
		// The others say what is wrong by themselves.
		{"../f.txt", errGone, "../f.txt: no such file or directory"},
		{"d", errDir, "d: is a directory"},
		{"f.txt", syscall.EIO, "f.txt: input/output error"},
	} {
		if got := readError(tt.path, tt.err); got.Error() != tt.want {
			t.Errorf("readError(%q, %v) = %q, want %q", tt.path, tt.err, got, tt.want)
		}
	}
}

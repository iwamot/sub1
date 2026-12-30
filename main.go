package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"runtime/debug"

	"github.com/iwamot/sub1/internal/atomicfile"
)

var version = devVersion

const helpText = `sub1 — replace a literal text block in a file, exactly once.

Usage:
  sub1 [-n N | --pairs | --range] [-d SEP] [--] FILE <<'SUB1'
  old text (one or more lines)
  ====
  new text (zero or more lines)
  ====
  SUB1

OLD and NEW come from stdin, each followed by a line equal to SEP. The final
newline of each block is dropped. FILE is rewritten only when OLD occurs
exactly N times; otherwise it is left untouched.

Examples:
  sub1 app.py <<'SUB1'              # replace the one occurrence
  old line
  ====
  new line
  ====
  SUB1

  sub1 -n 3 handlers.py <<'SUB1'    # replace 3, and fail if there are not 3
  _tool_chunks(
  ====
  tool_chunks(
  ====
  SUB1

  sub1 --range notes.md <<'SUB1'    # replace from "## Old" through "## Next"
  ## Old
  ====
  ## Next
  ====
  ## Next
  ====
  SUB1

  sub1 handlers.py <<'SUB1'         # an empty new block deletes the whole line
  import os
  ====
  ====
  SUB1

Options:
  -n N            expect OLD N times and replace all N (default 1)
  -d SEP          line that ends OLD and ends NEW (default "====")
  --pairs         read several OLD/NEW pairs in a row, each OLD exactly once
  --range         read START, END, NEW; replace START through the next END
  -h, --help      show this help
  -v, --version   show the version
  --instructions  print the paragraph for the agent's instruction file

Exit codes:
  0  replaced; "(...)" at the end of the line is a note: check the edit
  1  OLD (or START, END) not found as expected, or pairs overlap
  2  input error: the flags or the blocks on stdin
  3  file error: stdin or FILE could not be read, or FILE could not be written
`

// instructionsText is the paragraph a coding agent needs in order to use
// sub1: that it exists, when to reach for it, and the shape of the call.
//
// What to do when a call fails is not here. Wherever there is a way out,
// the message that reports the failure carries it, so the same advice in the
// instruction file would be a second copy to keep in step, read on every
// call to cover the calls that fail. A message with no such tail is one
// nothing can be suggested for — a file that is not there. The one thing
// left is that the file is only rewritten on an exact match, which never
// shows up in a message because it is what happens when nothing goes wrong.
//
// README.md quotes this paragraph verbatim.
const instructionsText = "To replace part of a file from the shell, use `sub1` instead of sed or an ad-hoc script:\n" +
	"\n" +
	"    sub1 FILE <<'SUB1'\n" +
	"    old lines\n" +
	"    ====\n" +
	"    new lines\n" +
	"    ====\n" +
	"    SUB1\n" +
	"\n" +
	"The file is rewritten only when the old block occurs exactly once. Otherwise nothing is written and the message says what to do next. If you are about to write a script that checks a block occurs once and then replaces it, call `sub1` instead: for several places in one file, pass `--pairs` and write the old/new pairs one after another; for several files, call `sub1` once per file. To replace a long stretch without copying it, pass `--range` and write three blocks: the first lines of the stretch, its last lines, and the text that replaces all of it. See `sub1 --help` for options.\n"

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(argv []string, stdin *os.File, stdout, stderr io.Writer) int {
	a, err := parseArgs(argv)
	if err != nil {
		fmt.Fprintln(stderr, complaint(err))
		return exitUsage
	}
	info, _ := debug.ReadBuildInfo()
	if text := infoText(a, resolveVersion(version, info)); text != "" {
		fmt.Fprint(stdout, text)
		return exitOK
	}

	if waitsForTyping(device(stdin)) {
		fmt.Fprintln(stderr, complaint(terminalError(a.rangeMode)))
		return exitUsage
	}
	input, err := io.ReadAll(stdin)
	if err != nil {
		// Reading stdin failed, which is the other side of exit 3: not an
		// input sub1 refuses, but one it could not take in. "stdin" stands
		// where a path would.
		fmt.Fprintln(stderr, complaint(fileError("stdin", err)))
		return exitFile
	}
	e, err := parseEdit(a, input)
	if err != nil {
		fmt.Fprintln(stderr, complaint(err))
		return exitUsage
	}
	content, err := os.ReadFile(a.path)
	if err != nil {
		fmt.Fprintln(stderr, complaint(readError(a.path, err)))
		return exitFile
	}
	p := e.plan(a.path, content)
	if p.refused {
		fmt.Fprintln(stderr, p.report)
		return exitMismatch
	}
	if err := atomicfile.WriteFile(a.path, p.content); err != nil {
		fmt.Fprintln(stderr, complaint(fileError(a.path, err)))
		return exitFile
	}
	fmt.Fprintln(stdout, p.report)
	return exitOK
}

// device tells what f is, and whether it is the null device.
func device(f *os.File) (mode fs.FileMode, null bool, err error) {
	info, err := f.Stat()
	if err != nil {
		return 0, false, err
	}
	// Without a null device to compare with, SameFile is false.
	nullInfo, _ := os.Stat(os.DevNull)
	return info.Mode(), os.SameFile(info, nullInfo), nil
}

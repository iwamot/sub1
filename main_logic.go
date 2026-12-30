package main

import (
	"errors"
	"fmt"
	"io/fs"
	"runtime/debug"
	"strconv"
	"strings"
)

// The exit codes separate the three things that can go wrong, because each
// asks the caller for a different fix: the old block or -n, the command, or
// the paths and permissions around it. Code 3 covers every failure to read
// or write, stdin included, as against code 2, where the input arrived and
// sub1 refused it.
const (
	exitOK       = 0
	exitMismatch = 1
	exitUsage    = 2
	exitFile     = 3
)

const devVersion = "0.0.0-dev"

const defaultSeparator = "===="

// errMultipleFiles is worded once because readArgs reaches it from both
// sides of "--".
var errMultipleFiles = fmt.Errorf("multiple files given; sub1 edits one file per call")

type cliArgs struct {
	showHelp         bool
	showVersion      bool
	showInstructions bool
	expected         int
	countGiven       bool
	pairs            bool
	rangeMode        bool
	separator        string
	path             string
}

// parseArgs reads the command line as what the call asks for.
func parseArgs(argv []string) (cliArgs, error) {
	a, err := readArgs(argv)
	if err != nil {
		return cliArgs{}, err
	}
	if err := checkArgs(a); err != nil {
		return cliArgs{}, err
	}
	return a, nil
}

// readArgs reads the arguments one by one, without looking at whether they go
// together.
func readArgs(argv []string) (cliArgs, error) {
	a := cliArgs{expected: 1, separator: defaultSeparator}
	fileGiven := false
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" {
			// Everything after "--" is a file name, even one that starts
			// with "-".
			for _, arg := range argv[i+1:] {
				if fileGiven {
					return cliArgs{}, errMultipleFiles
				}
				a.path, fileGiven = arg, true
			}
			break
		}
		switch arg {
		case "-h", "--help":
			a.showHelp = true
		case "-v", "--version":
			a.showVersion = true
		case "--instructions":
			a.showInstructions = true
		case "--pairs":
			a.pairs = true
		case "--range":
			a.rangeMode = true
		case "-n", "-d":
			if i+1 >= len(argv) {
				return cliArgs{}, fmt.Errorf("%s needs a value", arg)
			}
			i++
			value := argv[i]
			if arg == "-d" {
				if value == "" {
					return cliArgs{}, fmt.Errorf("-d needs a non-empty separator")
				}
				a.separator = value
				continue
			}
			n, err := parseCount(value)
			if err != nil {
				return cliArgs{}, err
			}
			a.expected, a.countGiven = n, true
		default:
			if strings.HasPrefix(arg, "-") {
				return cliArgs{}, fmt.Errorf("unknown flag: %s; see --help for the flags", arg)
			}
			if fileGiven {
				return cliArgs{}, errMultipleFiles
			}
			a.path, fileGiven = arg, true
		}
	}
	return a, nil
}

// parseCount reads the value of -n.
func parseCount(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("-n needs a positive integer, got %q", value)
	}
	return n, nil
}

// checkArgs says what is missing from the arguments or does not go together.
func checkArgs(a cliArgs) error {
	if a.path == "" && !a.showHelp && !a.showVersion && !a.showInstructions {
		return fmt.Errorf("no file given; pass the file to edit as the last argument")
	}
	// Each pair is expected once. One -n for all of them would almost never
	// be right, since the pairs that need it rarely need the same count, and
	// refusing the two together leaves room to give each pair its own count
	// later without changing what a call means now.
	if a.pairs && a.countGiven {
		return fmt.Errorf("-n cannot be used with --pairs; replace a block that occurs more than once in a call of its own with -n")
	}
	// A stretch is one place by definition: the start block has to occur
	// once. Several stretches in one call would bring back the question of
	// how they may overlap, for no call that needs it so far.
	if a.rangeMode && a.countGiven {
		return fmt.Errorf("-n cannot be used with --range")
	}
	if a.rangeMode && a.pairs {
		return fmt.Errorf("--pairs cannot be used with --range; replace each stretch in a call of its own")
	}
	return nil
}

// infoText is what the options that ask about the program itself print, the
// first of them that is given; "" when none is.
func infoText(a cliArgs, version string) string {
	switch {
	case a.showHelp:
		return helpText
	case a.showVersion:
		return version + "\n"
	case a.showInstructions:
		return instructionsText
	}
	return ""
}

// resolveVersion picks the most authoritative version string available.
//
// Priority:
//  1. injected (set via `-ldflags '-X main.version=...'` during a GoReleaser
//     build) when it differs from devVersion.
//  2. info.Main.Version when present and not "(devel)" or "" — this is what
//     `go install module@vX.Y.Z` records, even though ldflags don't apply.
//     Its leading "v" is dropped, so every way of installing prints the
//     version as GoReleaser and the Homebrew cask spell it.
//  3. injected (devVersion) as the final fallback.
func resolveVersion(injected string, info *debug.BuildInfo) string {
	if injected != devVersion {
		return injected
	}
	if info != nil {
		v := info.Main.Version
		if v != "" && v != "(devel)" {
			return strings.TrimPrefix(v, "v")
		}
	}
	return injected
}

// waitsForTyping reports whether reading stdin would wait for someone to
// type, as it does on an interactive terminal: a heredoc that will never come
// would look like a hang. mode is what stdin is, null whether it is the null
// device, and err why neither is known.
//
// The null device is a character device too, but reading it returns at once,
// so it is excluded. That also covers a closed stdin, which the Go runtime
// reopens on the null device at startup.
func waitsForTyping(mode fs.FileMode, null bool, err error) bool {
	return err == nil && !null && mode&fs.ModeCharDevice != 0
}

// terminalError says what to pass on stdin instead of typing it.
func terminalError(rangeMode bool) error {
	blocks := "the old and new blocks"
	if rangeMode {
		blocks = "the start, end and new blocks"
	}
	return fmt.Errorf("stdin is a terminal; pass %s in a heredoc (see --help)", blocks)
}

// complaint is the line that reports err, for a call that stops at it.
func complaint(err error) string {
	return fmt.Sprintf("sub1: %v", err)
}

// fileError words a file error as "FILE: what", with FILE the path as it was
// given on the command line.
func fileError(path string, err error) error {
	return fmt.Errorf("%s: %w", path, bare(err))
}

// bare strips the wrapping the os errors come in. They name a path of their
// own — the symlink target, or the directory the temporary file goes in —
// and lead with the operation that failed ("open", "lstat"), which says more
// about how sub1 is built than about what the caller has to fix.
func bare(err error) error {
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	return err
}

// readError words why the file at path could not be read. One that is there
// but cannot be read fails with the same words as one that cannot be written,
// so this one names the operation. The other failures — no such file, a
// directory — say what is wrong on their own, and naming the operation would
// only pad them.
func readError(path string, err error) error {
	if errors.Is(err, fs.ErrPermission) {
		err = fmt.Errorf("cannot read the file: %w", bare(err))
	}
	return fileError(path, err)
}

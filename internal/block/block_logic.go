// Package block splits sub1's stdin into the OLD and NEW text blocks.
//
// The input is the body of a heredoc: OLD lines, one line holding only the
// separator, NEW lines, and a closing line holding only the separator. The
// heredoc ends every line with '\n', including the last one, so the final
// newline of each block is dropped to make the blocks match the way they
// appear in the file.
//
// The closing separator tells a complete input from one the shell cut short.
// A heredoc ends at the first line equal to its terminator, so a terminator
// written on the separator line by mistake, or one that also occurs inside a
// block, ends the heredoc early, and what reaches sub1 stops before the
// closing separator.
package block

import (
	"bytes"
	"fmt"
	"slices"
	"unicode/utf8"
)

// Blocks holds the text to find and the text to put in its place.
type Blocks struct {
	Old []byte
	New []byte
}

var newline = []byte("\n")

// Split parses input as OLD, sep, NEW, sep. It rejects input whose last line
// is not sep, input with zero or several sep lines before that, an empty OLD
// block, and identical blocks, since none of those can describe a
// replacement.
//
// A rejection names what to do next whenever there is something to name. The
// caller is usually an agent that wrote the heredoc it just sent, so the
// message says which of its lines to change rather than only which rule was
// broken. The separators are counted in full, closing line included, because
// that is the number the caller can count in what it wrote; a count that
// does not say where the input was cut is left out.
//
// Several separators are refused rather than divided up. Which of them the
// caller meant as text cannot be told, and a count that happens to divide
// evenly would still be a guess at where the blocks end. Naming a separator
// the input does not hold is a different matter: that needs the lines, not
// a split.
func Split(input, sep []byte) (Blocks, error) {
	if len(input) == 0 {
		return Blocks{}, fmt.Errorf("no input on stdin; pass the old and new blocks as a heredoc (see --help)")
	}
	lines := inputLines(input)
	texts, rest := cut(lines, sep)
	if err := checkTwo(lines, len(texts), len(rest), sep); err != nil {
		return Blocks{}, err
	}
	b := Blocks{Old: texts[0], New: texts[1]}
	if len(b.Old) == 0 {
		return Blocks{}, fmt.Errorf("old block is empty; put at least one line before the first %q line", sep)
	}
	if bytes.Equal(b.Old, b.New) {
		return Blocks{}, fmt.Errorf("old and new blocks are identical")
	}
	return b, nil
}

// inputLines are the lines of input, which ends the last one too.
func inputLines(input []byte) [][]byte {
	return bytes.Split(bytes.TrimSuffix(input, newline), newline)
}

// cut divides lines at every line that is sep. texts are what comes before
// each of those, back to the one above it, so there are as many as there are
// separators, and rest is the lines after the last one. No rest means that a
// separator closes the input.
func cut(lines [][]byte, sep []byte) (texts, rest [][]byte) {
	start := 0
	for i, line := range lines {
		if bytes.Equal(line, sep) {
			texts = append(texts, bytes.Join(lines[start:i], newline))
			start = i + 1
		}
	}
	return texts, lines[start:]
}

// checkTwo says what is wrong with lines that are to hold two separators, the
// second closing them. found is how many they hold, and after how many lines
// follow the last one.
//
// Fewer than two separators with lines after them means the shell cut the
// heredoc short, and which ones did arrive says where. Exactly two is the
// other story: the closing separator is there and text follows it, which a
// cut input cannot look like, since a cut takes lines off the end. Past two,
// which separator was the closing one cannot be told, so the count is what to
// report, whether or not the input ends with one.
func checkTwo(lines [][]byte, found, after int, sep []byte) error {
	near := nearlySep(lines, sep)
	switch {
	case near > 0 && (after > 0 || found < 2):
		return trailingWhitespace(near, sep)
	case found == 0:
		return noSeparator(sep)
	case found == 1 && after > 0:
		return fmt.Errorf("input ended before the second %q line; write a %q line after the new block, or if a content line equals the heredoc terminator, use another terminator", sep, sep)
	case found == 1:
		return fmt.Errorf("only one %q line; an empty new block still takes two %q lines after the old block", sep, sep)
	case found == 2 && after > 0:
		return fmt.Errorf("content after the closing %q line; remove the %s after it", sep, plural(after, "line"))
	case found > 2:
		return tooManySeparators(found, lines, sep)
	}
	return nil
}

// SplitPairs parses input as one or more pairs written one after another,
// each OLD, sep, NEW, sep. It is what --pairs reads.
//
// The pairs are cut by position: the input has to end with sep and hold an
// even number of sep lines, and every two of them close one pair. An input
// the shell cut short ends before a closing sep wherever the cut falls, so
// the check that catches it is the same however many pairs there are. Each
// pair is held to what Split holds a single one to, and two pairs with the
// same old block are refused, since both would claim the same text.
//
// A content line that equals sep cannot be told from a separator here any
// more than in Split. An odd count is refused like several separators are
// there; an even one is read as pairs, which is the reason this grammar is
// only read when the caller asked for it.
func SplitPairs(input, sep []byte) ([]Blocks, error) {
	if len(input) == 0 {
		return nil, fmt.Errorf("no input on stdin; pass the old and new blocks as a heredoc (see --help)")
	}
	lines := inputLines(input)
	texts, rest := cut(lines, sep)
	if err := checkClosed(lines, len(texts), len(rest), sep); err != nil {
		return nil, err
	}
	if err := checkEven(lines, len(texts), sep); err != nil {
		return nil, err
	}
	pairs := pairUp(texts)
	if err := checkPairs(pairs, sep); err != nil {
		return nil, err
	}
	return pairs, nil
}

// checkClosed says why lines do not end with a separator. found is how many
// they hold, and after how many lines follow the last one.
func checkClosed(lines [][]byte, found, after int, sep []byte) error {
	if found > 0 && after == 0 {
		return nil
	}
	if n := nearlySep(lines, sep); n > 0 {
		return trailingWhitespace(n, sep)
	}
	if found == 0 {
		return noSeparator(sep)
	}
	return fmt.Errorf("input does not end with a %q line; if a content line equals the heredoc terminator, use another terminator", sep)
}

// checkEven says what is wrong with lines that a separator closes when they
// hold found of them and no two for each pair.
func checkEven(lines [][]byte, found int, sep []byte) error {
	if found%2 == 0 {
		return nil
	}
	if near := nearlySep(lines, sep); near > 0 {
		return trailingWhitespace(near, sep)
	}
	free := freeSeparator(lines, sep)
	return fmt.Errorf("found %d %q lines, expected an even number with --pairs, two for each pair; if a content line equals %q, pass -d '%s' and write %s on every separator line", found, sep, sep, free, free)
}

// pairUp makes every two texts a pair. One left over is in none.
func pairUp(texts [][]byte) []Blocks {
	pairs := make([]Blocks, 0, len(texts)/2)
	for k := 0; k+1 < len(texts); k += 2 {
		pairs = append(pairs, Blocks{Old: texts[k], New: texts[k+1]})
	}
	return pairs
}

// checkPairs says what is wrong with the first of pairs that is no
// replacement, or that has the old block of one before it.
func checkPairs(pairs []Blocks, sep []byte) error {
	for i, p := range pairs {
		if len(p.Old) == 0 {
			return fmt.Errorf("pair %d: old block is empty; put at least one line before its first %q line", i+1, sep)
		}
		if bytes.Equal(p.Old, p.New) {
			return fmt.Errorf("pair %d: old and new blocks are identical", i+1)
		}
		same := func(earlier Blocks) bool { return bytes.Equal(earlier.Old, p.Old) }
		if j := slices.IndexFunc(pairs[:i], same); j >= 0 {
			return fmt.Errorf("pair %d and pair %d have the same old block; remove one of them", j+1, i+1)
		}
	}
	return nil
}

// Range is what --range reads: the first lines of the stretch to replace,
// its last lines, and the text that replaces all of it.
type Range struct {
	Start []byte
	End   []byte
	New   []byte
}

// SplitRange parses input as START, sep, END, sep, NEW, sep. It is what
// --range reads.
//
// Exactly three sep lines are taken, the last of them closing the input, for
// the same reason Split takes exactly two: which of several more was meant as
// text cannot be told. START and END may not be empty, since each has to be
// found in the file. NEW may be, and then the stretch is deleted.
func SplitRange(input, sep []byte) (Range, error) {
	if len(input) == 0 {
		return Range{}, fmt.Errorf("no input on stdin; pass the start, end and new blocks as a heredoc (see --help)")
	}
	lines := inputLines(input)
	texts, rest := cut(lines, sep)
	if err := checkClosed(lines, len(texts), len(rest), sep); err != nil {
		return Range{}, err
	}
	if err := checkThree(lines, len(texts), sep); err != nil {
		return Range{}, err
	}
	r := Range{Start: texts[0], End: texts[1], New: texts[2]}
	if len(r.Start) == 0 {
		return Range{}, fmt.Errorf("start block is empty; put the first lines of the stretch before the first %q line", sep)
	}
	if len(r.End) == 0 {
		return Range{}, fmt.Errorf("end block is empty; put the last lines of the stretch between the first and second %q lines", sep)
	}
	return r, nil
}

// checkThree says what is wrong with lines that a separator closes when they
// hold found of them and not three.
func checkThree(lines [][]byte, found int, sep []byte) error {
	near := nearlySep(lines, sep)
	switch {
	case found < 3 && near > 0:
		return trailingWhitespace(near, sep)
	case found < 3:
		return fmt.Errorf("found %d %q lines, expected 3 with --range: one after the start block, one after the end block, and one after the new block, even an empty one", found, sep)
	case found > 3:
		free := freeSeparator(lines, sep)
		return fmt.Errorf("found %d %q lines, expected 3 with --range; if a content line equals %q, pass -d '%s' and write %s on every separator line", found, sep, sep, free, free)
	}
	return nil
}

// noSeparator reports an input without a separator line.
func noSeparator(sep []byte) error {
	return fmt.Errorf("no %q line found; if a content line equals the heredoc terminator, use another terminator", sep)
}

// trailingWhitespace names a line that was meant to be a separator. The line
// number is what the caller needs; the rest of the input is described by
// whichever check called this.
func trailingWhitespace(n int, sep []byte) error {
	return fmt.Errorf("line %d looks like %q but has trailing whitespace; remove the spaces or tabs after it", n, sep)
}

// tooManySeparators reports an input holding more separator lines than the
// grammar has places for. The count is n, the closing line included when the
// input has one. The separator to move to is named outright, since the
// caller would otherwise have to pick one and check it against its own text.
func tooManySeparators(n int, lines [][]byte, sep []byte) error {
	free := freeSeparator(lines, sep)
	return fmt.Errorf("found %d %q lines, expected 2; a content line equals %q, so pass -d '%s' and write %s on both separator lines", n, sep, sep, free, free)
}

// freeSeparator returns a separator that no line of input equals, so the
// caller can paste it into -d without checking anything first. Every line is
// a candidate to collide with, the current separator included: the blocks
// are not split at this point, and cannot be, which is why the input was
// rejected in the first place.
//
// The three fixed candidates come first because they read as separators. If
// the input holds all of them, the current separator grows by its own last
// character, which ends because no line can equal one longer than itself.
// The character is taken as a rune, so that a separator such as "——" grows
// into valid UTF-8 rather than into a broken encoding of it. A separator
// holding a single quote would end the quotes the messages put it in, and an
// empty one has nothing to grow by, so "====" grows in the place of those.
func freeSeparator(lines [][]byte, sep []byte) []byte {
	for _, c := range [][]byte{[]byte("%%%%"), []byte("@@@@"), []byte("####")} {
		if !holds(lines, c) {
			return c
		}
	}
	base := sep
	if len(sep) == 0 || bytes.ContainsRune(sep, '\'') {
		base = []byte("====")
	}
	_, size := utf8.DecodeLastRune(base)
	tail := base[len(base)-size:]
	for n := 1; ; n++ {
		grown := slices.Concat(base, bytes.Repeat(tail, n))
		if !holds(lines, grown) {
			return grown
		}
	}
}

// holds reports whether any line is exactly s.
func holds(lines [][]byte, s []byte) bool {
	return slices.ContainsFunc(lines, func(line []byte) bool { return bytes.Equal(line, s) })
}

// plural writes a count with its noun, as "1 line" or "3 lines".
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// nearlySep returns the 1-based number of the first line that is sep with
// trailing spaces or tabs, or 0. Such a line is a separator that was meant
// to be one, and the caller names it rather than reporting the separator as
// missing.
func nearlySep(lines [][]byte, sep []byte) int {
	for i, line := range lines {
		if !bytes.Equal(line, sep) && bytes.Equal(bytes.TrimRight(line, " \t"), sep) {
			return i + 1
		}
	}
	return 0
}

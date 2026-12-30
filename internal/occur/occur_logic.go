// Package occur locates a block inside file content and describes where a
// replacement happened, or why it did not.
package occur

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/iwamot/sub1/internal/crlf"
)

var newline = []byte("\n")

const (
	// quoteMax is where a quoted file line is cut. It is wide enough for an
	// ordinary line of code and narrow enough that the hint stays one line
	// on a terminal.
	quoteMax = 120

	// minOverlap is how much of a one-line old block a file line has to
	// carry before it can be called the closest one. Half of the block is
	// asked for as well, so this is the floor under that half: without it a
	// short block — "}" or "return" — would name whichever line happens to
	// share a couple of bytes with it.
	minOverlap = 8

	// gapSlack is how much longer what lies between the head and the tail
	// of the old block may be in the file than in the block itself. A typo
	// barely moves that distance, so allowing a little keeps the lines a
	// typo produces while it rules out a long line that carries the head in
	// one place and the tail somewhere else entirely.
	gapSlack = 16
)

// Lines returns the 1-based line number at which each non-overlapping
// occurrence of old starts, in order. The occurrences are the same ones
// Replace rewrites, so len(Lines(...)) is the count that decides whether the
// file is rewritten.
func Lines(content, old []byte) []int {
	var lines []int
	line, from := 1, 0
	for _, pos := range offsets(content, old) {
		line += bytes.Count(content[from:pos], newline)
		lines = append(lines, line)
		// Include line breaks inside old when counting toward the next match.
		from = pos
	}
	return lines
}

// Replace returns content with every non-overlapping occurrence of old
// replaced by new.
//
// An empty new block deletes the old block, and it deletes the line break
// after it as well when the old block is a whole line or a run of whole
// lines: the occurrence starts a line (it is at the start of the file or
// follows a "\n"), old does not itself end with "\n", and a line break comes
// right after it. That line break is the one the heredoc dropped from the
// last line of the old block, so the rule is what "delete the old block"
// means when the block was written as lines. An old block that ends with a
// blank line already carries its own line break and takes nothing more. The
// line break is deleted as it is in the file, CRLF or LF, so the rule needs
// no knowledge of the file's line endings. Each occurrence is judged on its
// own, against the original content. A line break that the next occurrence
// starts with belongs to that occurrence and is deleted with it, so every
// occurrence that was counted is deleted whole.
func Replace(content, old, new []byte) []byte {
	return Apply(content, Edits(content, old, new))
}

// Edit is one occurrence to rewrite: content[Start:End] becomes New. OldEnd
// is where the old block itself ends. End is past it by the line break an
// empty new block deletes along with a whole-line old block, as described at
// Replace, and is OldEnd otherwise.
type Edit struct {
	Start, OldEnd, End int
	New                []byte
}

// Edits returns the edit for each non-overlapping occurrence of old in
// content, in order: the occurrences Lines counts and Replace rewrites.
func Edits(content, old, new []byte) []Edit {
	found := offsets(content, old)
	edits := make([]Edit, 0, len(found))
	for _, i := range found {
		end := i + len(old)
		taken := breakTaken(content[:i], old, new, content[end:])
		edits = append(edits, Edit{Start: i, OldEnd: end, End: end + taken, New: new})
	}
	return edits
}

// breakTaken is the length of the line break that is deleted along with old,
// which stands between before and after, or 0 when none is.
func breakTaken(before, old, new, after []byte) int {
	if len(new) > 0 || !startsLine(before) || bytes.HasSuffix(old, newline) {
		return 0
	}
	return lineBreakLen(after)
}

// startsLine reports whether what follows before in the file starts a line.
func startsLine(before []byte) bool {
	return len(before) == 0 || bytes.HasSuffix(before, newline)
}

// Apply returns content with the edits made, all against content as given.
// The edits are in order and their old blocks do not overlap. A line break
// that one edit would delete is kept when the next edit starts on it, so that
// the next edit's old block is rewritten whole. An edit that reaches outside
// what the one before it left of content is made on the part inside.
func Apply(content []byte, edits []Edit) []byte {
	var out []byte
	pos := 0
	for k, e := range edits {
		start := within(e.Start, pos, len(content))
		out = append(out, content[pos:start]...)
		out = append(out, e.New...)
		end := e.End
		if k+1 < len(edits) && edits[k+1].Start < e.End {
			end = e.OldEnd
		}
		pos = within(end, start, len(content))
	}
	return append(out, content[pos:]...)
}

// Overlap is two pairs whose old blocks share text in the file: First and
// Second are their indexes, First the lower, and Line the 1-based line where
// the later of the two occurrences starts.
type Overlap struct {
	First, Second, Line int
}

// Merge puts the edits of several pairs, each list in order as Edits returns
// it, into one list in file order for Apply. It reports the first place where
// an occurrence of one pair starts inside an occurrence of another, scanning
// the file from the top, since applying both would rewrite the same text
// twice. Every position is one in content as given, so no pair is matched
// against what another pair has already written.
func Merge(content []byte, sets [][]Edit) ([]Edit, *Overlap) {
	all := inFileOrder(sets)
	merged := make([]Edit, 0, len(all))
	for k, e := range all {
		if k > 0 && e.Start < all[k-1].OldEnd {
			before := all[k-1].pair
			return nil, &Overlap{First: min(before, e.pair), Second: max(before, e.pair), Line: lineAt(content, e.Start)}
		}
		merged = append(merged, e.Edit)
	}
	return merged, nil
}

// owned is an edit and the index of the pair it is of.
type owned struct {
	Edit
	pair int
}

// inFileOrder is the edits of all the pairs by where they start. Those that
// start at the same place stay in the order of their pairs.
func inFileOrder(sets [][]Edit) []owned {
	var all []owned
	for p, edits := range sets {
		for _, e := range edits {
			all = append(all, owned{e, p})
		}
	}
	slices.SortStableFunc(all, func(a, b owned) int { return cmp.Compare(a.Start, b.Start) })
	return all
}

// within returns n, or the end of low to high that it is past. low is not
// above high.
func within(n, low, high int) int {
	return min(max(n, low), high)
}

// lineAt returns the 1-based line that the byte at pos is on, or, for a pos
// outside content, the line of the nearest end.
func lineAt(content []byte, pos int) int {
	return 1 + bytes.Count(content[:within(pos, 0, len(content))], newline)
}

// lineBreakLen returns the length of the line break b starts with, or 0.
func lineBreakLen(b []byte) int {
	switch {
	case bytes.HasPrefix(b, []byte("\r\n")):
		return 2
	case bytes.HasPrefix(b, newline):
		return 1
	}
	return 0
}

// offsets returns the byte offset of each non-overlapping occurrence of old
// in content, in order. It is the one scan behind Lines and Replace, so the
// occurrences that are counted are the ones that are rewritten. An empty old
// has none: there is nothing of it to rewrite.
func offsets(content, old []byte) []int {
	var found []int
	if len(old) == 0 {
		return found
	}
	for pos := 0; ; {
		i := bytes.Index(content[pos:], old)
		if i < 0 {
			return found
		}
		pos += i
		found = append(found, pos)
		pos += len(old)
	}
}

// Mask returns a copy of content with every occurrence of old blanked out,
// so that a hint asked for afterwards looks for what is missing instead of
// settling for an occurrence that is already there.
//
// The byte blanked in is NUL, which an old block written as text does not
// carry and which nothing a hint does can turn back into a match: the
// normalizations only take spaces and tabs away, and the scoring that looks
// for the closest line compares bytes. Line breaks inside an occurrence are
// left alone, so the masked content has the same lines as the original and a
// line number found in it is the line number in the file.
//
// The offsets are the ones in content as it was given, so a caller that
// folds CRLF away before asking for a hint masks first and folds afterwards.
func Mask(content, old []byte) []byte {
	masked := bytes.Clone(content)
	for _, pos := range offsets(content, old) {
		for i := pos; i < pos+len(old); i++ {
			masked[i] = maskByte(masked[i])
		}
	}
	return masked
}

// MaskBefore returns a copy of content with the first n bytes blanked out the
// way Mask blanks a match, so that a hint for the end block of --range only
// looks where the end block may be: after the start block. A line it named
// above would lead to a block that is then found before the start block.
func MaskBefore(content []byte, n int) []byte {
	masked := bytes.Clone(content)
	for i := range within(n, 0, len(masked)) {
		masked[i] = maskByte(masked[i])
	}
	return masked
}

// maskByte is what Mask puts in the place of c: NUL, or c when it is a part of
// a line break.
func maskByte(c byte) byte {
	if c == '\n' || c == '\r' {
		return c
	}
	return 0
}

// Summary is the one-line report printed after a successful replacement.
// The notes, if any, follow in parentheses.
func Summary(path string, lines []int, notes []string) string {
	s := fmt.Sprintf("%s: replaced at %s", path, lineList(lines))
	if len(notes) > 0 {
		s += " (" + strings.Join(notes, "; ") + ")"
	}
	return s
}

// Notes states what about a replacement that is about to be made could be
// other than what a block written as lines was meant to do. Matching is
// byte-exact, so an occurrence can start or end inside a line, and each
// note is a fact about where the occurrences sit, not a verdict: renaming
// an identifier at its call sites matches inside lines on purpose. The
// notes are printed so that a caller can check the edit, and so that how
// often each kind is meant can be counted from the output. Every
// occurrence is judged against the original content, as Replace does.
//
// The notes, in the order they are given:
//
//   - An occurrence starts inside an identifier: the byte before it and the
//     first byte of old are both identifier characters (ASCII letters,
//     digits, and underscore), as when old "x = 1" is found in "max = 1".
//   - An occurrence ends inside an identifier: the byte after it and the
//     last byte of old are both identifier characters, as when old
//     "return" is found in "returned".
//   - An occurrence starts in the middle of a line and new has several
//     lines: the lines of new after the first are inserted with the
//     indentation they were written with, not the one the file has at the
//     occurrence, as when old "return 1" without indentation is found in
//     an indented line.
//   - The file already contained new: new contains old and content contains
//     new, so the occurrence sits inside a copy of new that is already
//     there, and replacing it repeats the rest of new. This is what a second
//     run of the same edit looks like.
func Notes(content, old, new []byte) []string {
	startsInside, endsInside, midLine := countInside(content, old)
	var notes []string
	if startsInside > 0 {
		notes = append(notes, matches(startsInside, "starts", "start")+" inside an identifier")
	}
	if endsInside > 0 {
		notes = append(notes, matches(endsInside, "ends", "end")+" inside an identifier")
	}
	if midLine > 0 && bytes.Contains(new, newline) {
		notes = append(notes, matches(midLine, "starts", "start")+" mid-line with a multi-line new block")
	}
	if bytes.Contains(new, old) && bytes.Contains(content, new) {
		notes = append(notes, "the file already contained the new block")
	}
	return notes
}

// countInside counts the occurrences of old that start and that end inside an
// identifier, and those that start in the middle of a line.
func countInside(content, old []byte) (startsInside, endsInside, midLine int) {
	for _, i := range offsets(content, old) {
		before, after := content[:i], content[i+len(old):]
		if splitsIdent(before, old) {
			startsInside++
		}
		if splitsIdent(old, after) {
			endsInside++
		}
		if !startsLine(before) {
			midLine++
		}
	}
	return startsInside, endsInside, midLine
}

// splitsIdent reports whether the place between before and after is inside an
// identifier.
func splitsIdent(before, after []byte) bool {
	return len(before) > 0 && len(after) > 0 && isIdent(before[len(before)-1]) && isIdent(after[0])
}

func isIdent(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// matches counts occurrences with a verb: "1 match starts", "2 matches start".
func matches(n int, singular, plural string) string {
	if n == 1 {
		return "1 match " + singular
	}
	return fmt.Sprintf("%d matches %s", n, plural)
}

// Mismatch is the one-line report printed when old was found a different
// number of times than expected. The lines are included so that the caller
// can decide which occurrences to widen the block around, or how many to
// expect, without reading the file again.
//
// It ends with what to do next. A hint line may follow, and where one does
// the tail gives up its suggestion to read the file, the hint saying more
// about what is missing than the suggestion could. Nothing else in the tail
// moves, so the way out of a count that is too high reads the same whether a
// hint follows it or not.
func Mismatch(path string, lines []int, expected int, hinted bool) string {
	return mismatch(path, "old block", lines, expected, remedy(len(lines), expected, hinted))
}

// PairMismatch is Mismatch for one pair of --pairs, which expects every old
// block once. label is the path and the pair's number. -n does not go with
// --pairs, so where Mismatch offers it, this offers the call of its own that
// takes it.
func PairMismatch(label string, lines []int, hinted bool) string {
	found := len(lines)
	tail := remedy(found, 1, hinted)
	if found > 1 {
		tail = fmt.Sprintf("; widen the old block to match only 1, or replace all %d in a call of its own with -n %d", found, found)
	}
	return mismatch(label, "old block", lines, 1, tail)
}

// StartMismatch is Mismatch for the start block of --range, which has to
// occur exactly once. -n does not go with --range, since one stretch is
// replaced per call, so a start block found several times can only be
// widened.
func StartMismatch(path string, lines []int, hinted bool) string {
	tail := remedy(len(lines), 1, hinted)
	if len(lines) > 1 {
		tail = "; widen the start block to match only 1"
	}
	return mismatch(path, "start block", lines, 1, tail)
}

// EndMismatch is the report for an end block that does not occur after the
// start block, which starts on line start. before lists the lines it does
// occur on before the start block, if any. Those are stated as found, not
// read as the two blocks being swapped: the end block may as well be
// mistyped and happen to match something above.
func EndMismatch(path string, start int, before []int, hinted bool) string {
	s := fmt.Sprintf("%s: end block found 0 times after the start block (line %d)", path, start)
	switch {
	case len(before) > 0:
		s += fmt.Sprintf("; it occurs before the start block, at %s", lineList(before))
	case !hinted:
		s += "; no similar text found, read the file again"
	}
	return s
}

func mismatch(path, noun string, lines []int, expected int, tail string) string {
	where := ""
	if len(lines) > 0 {
		where = " (" + lineList(lines) + ")"
	}
	return fmt.Sprintf("%s: %s found %s%s, expected %d%s",
		path, noun, times(len(lines)), where, expected, tail)
}

// Stretch is what --range finds in content: the lines its start block
// occurs on, and, when that is exactly one line and the end block occurs
// after it, the bytes from the start block through the first such end block.
// Otherwise End is -1, and Before lists the lines the end block occurs on
// before the start block.
//
// The end block is looked for from where the start block ends, so the two
// never share text, and the first occurrence is taken: the stretch is the
// shortest one that begins with the start block and ends with the end block.
// The text of the stretch therefore occurs exactly once in content, since
// every occurrence of it begins with an occurrence of the start block.
type Stretch struct {
	Starts     []int
	Begin, End int
	Before     []int
}

// FindStretch locates the stretch --range replaces.
func FindStretch(content, start, end []byte) Stretch {
	st := Stretch{Starts: Lines(content, start), End: -1}
	if len(st.Starts) != 1 {
		return st
	}
	st.Begin = bytes.Index(content, start)
	from := st.Begin + len(start)
	if i := bytes.Index(content[from:], end); i >= 0 {
		st.End = from + i + len(end)
		return st
	}
	st.Before = Lines(content[:st.Begin], end)
	return st
}

// Lines returns the first and the last line the stretch touches, 1-based.
func (st Stretch) Lines(content []byte) (first, last int) {
	return lineAt(content, st.Begin), lineAt(content, st.End-1)
}

// RangeSummary is the one-line report printed after --range replaced a
// stretch. The number of lines comes first among the notes, so that a
// stretch longer than the caller meant stands out.
func RangeSummary(path string, first, last int, notes []string) string {
	where := fmt.Sprintf("line %d", first)
	if last > first {
		where = fmt.Sprintf("lines %d-%d", first, last)
	}
	count := plural(last-first+1, "line")
	return fmt.Sprintf("%s: replaced %s (%s)", path, where, strings.Join(append([]string{count}, notes...), "; "))
}

// remedy names the way out of a count mismatch, with the counts filled in so
// that the caller can use them as they stand. More occurrences than expected
// are cut down by adding context to the old block until it matches the
// expected count; fewer are not, so there the count is the thing to accept or
// the block the thing to fix. A block that was not found at all has nothing
// to widen, and is either described by the hint that follows or read again
// from the file.
//
// Where -n is offered against a count that is too high, the tail says that
// it replaces every occurrence. "-n 2" on its own reads as picking the second
// one, and a caller that wanted one of them would then rewrite both.
//
// A hint takes the place of reading the file again, which is the round trip
// it exists to save. With nothing found, that was the whole tail and the
// tail goes; with fewer found than expected, -n is a way out of its own and
// stays. More than expected never asked for a read, and reads the same
// either way.
func remedy(found, expected int, hinted bool) string {
	switch {
	case found == 0 && hinted:
		return ""
	case found == 0:
		return "; no similar text found, read the file again"
	case found > expected:
		return fmt.Sprintf("; widen the old block to match only %d, or pass -n %d to replace all %d", expected, found, found)
	case hinted:
		return fmt.Sprintf("; pass -n %d", found)
	default:
		return fmt.Sprintf("; pass -n %d, or read the file again", found)
	}
}

// Surroundings tells the places an old block was found apart from one
// another, so that a block found more times than expected can be widened
// until it is unique, or given up on in favour of -n, without the file being
// read.
//
// What is named for each place is what a wider block would have to take in
// to reach it: the line before it, where the block begins a line, and the
// line it sits in, where the block begins inside one. Places whose line
// reads the same are named together, which is how it shows that widening by
// a line will not tell them apart.
//
// Occurrences that share a line are named once, and where that leaves a
// single place there is nothing to tell apart and nothing is said. The
// offsets are the ones in content as it was given, so the places are the
// same ones the count reported.
func Surroundings(content, old []byte) string {
	places := placesOf(content, old)
	if len(places) < 2 {
		return ""
	}
	var parts []string
	for _, g := range groupPlaces(places) {
		phrase := g.one
		if len(g.lines) > 1 {
			phrase = g.many
		}
		parts = append(parts, lineList(g.lines)+" "+phrase)
	}
	return fmt.Sprintf("%s (near %s)", strings.Join(parts, ", "), lineList(placeLines(places)))
}

// phrases say what a place is next to: one for a single place, many for
// several of which the same is true.
type phrases struct {
	one, many string
}

// place is a line an old block starts on, and what the first one there is
// next to.
type place struct {
	line int
	phrases
}

// placeGroup is the lines of the places that read the same.
type placeGroup struct {
	lines []int
	phrases
}

// placesOf is every line an occurrence of old starts on, in order.
func placesOf(content, old []byte) []place {
	var places []place
	lines := Lines(content, old)
	for i, pos := range offsets(content, old) {
		if i > 0 && lines[i] == lines[i-1] {
			continue
		}
		places = append(places, place{line: lines[i], phrases: surrounding(content, pos)})
	}
	return places
}

// surrounding words what a wider block would have to take in to reach the
// place at pos.
func surrounding(content []byte, pos int) phrases {
	before := content[:within(pos, 0, len(content))]
	switch {
	case len(before) == 0:
		// Only one place can start the file, so this one has no plural.
		return phrases{"starts the file", "starts the file"}
	case startsLine(before):
		q := quoteLine(withoutLineEnding(lineHolding(content, len(before)-1)))
		return phrases{"follows " + q, "follow " + q}
	default:
		q := quoteLine(withoutLineEnding(lineHolding(content, len(before))))
		return phrases{"sits in " + q, "sit in " + q}
	}
}

// lineHolding returns the line the byte at pos is on, without its "\n". That
// one is on the line it ends.
func lineHolding(content []byte, pos int) []byte {
	pos = within(pos, 0, len(content))
	start := bytes.LastIndexByte(content[:pos], '\n') + 1
	line, _, _ := bytes.Cut(content[start:], newline)
	return line
}

// groupPlaces puts the places that read the same together, in the order of the
// first of each.
func groupPlaces(places []place) []placeGroup {
	var groups []placeGroup
	where := map[phrases]int{}
	for _, p := range places {
		i, ok := where[p.phrases]
		if !ok {
			i = len(groups)
			where[p.phrases] = i
			groups = append(groups, placeGroup{phrases: p.phrases})
		}
		groups[i].lines = append(groups[i].lines, p.line)
	}
	return groups
}

func placeLines(places []place) []int {
	var lines []int
	for _, p := range places {
		lines = append(lines, p.line)
	}
	return lines
}

// withoutLineEnding drops the "\r" that a CRLF file leaves at the end of a
// line. Surroundings quotes from the file as it was read, so that this byte
// is still there, and it is the line ending rather than anything a block
// would be written to match.
func withoutLineEnding(line []byte) []byte {
	return bytes.TrimSuffix(line, []byte("\r"))
}

// Hint guesses why old, which does not occur in content, was expected to.
// It reports the closest thing it can find, or "" when nothing comes close.
//
// The guess is made in three steps, and the first one that finds something
// is the answer. First, content and old are compared with one kind of
// whitespace difference ignored at a time, and the first kind that makes
// them match is reported along with what the file actually has. Second, for
// a multi-line block, the longest run of its lines that appears in a row in
// the file is reported, along with the line next to that run that must
// differ, quoted from the file where one line is all that differs. Third,
// for a block of one line, the line that carries most of it is reported and
// quoted. The steps divide the work by what went wrong: how the block is
// spaced, then which of its several lines says something else, then what a
// block of one line says. The hint is only a lead: the count in the
// Mismatch line is what decided that nothing was replaced.
//
// The caller prints it under a "hint:" label. What to change comes first and
// where it is goes in a trailing "(near ...)", because that is the order the
// caller reads in, and because a list of line numbers in front of the text
// runs into it: "near lines 1, 3, file line 1 starts with" hides where the
// list ends.
//
// noun is what the hint calls the block where it names its lines: the old
// block, or the start or the end block of --range.
func Hint(content, old []byte, noun string) string {
	if hint := whitespaceHint(content, old, noun); hint != "" {
		return hint
	}
	return textHint(content, old, noun)
}

// usesCRLF is what a hint says of a file that ends every line with CRLF.
const usesCRLF = "the file uses CRLF line endings"

// whitespaceHint is the hint for a block that is in the file but for one kind
// of whitespace, or "" when there is no such place.
//
// CRLF line endings are folded away on the file side only, and stated first
// when present. A file with CRLF usually differs in something else as well,
// and the "\r" would otherwise hide a trailing-whitespace difference. The old
// block comes from a heredoc and has no "\r" to fold.
func whitespaceHint(raw, old []byte, noun string) string {
	content := crlf.ToLF(raw)
	for _, d := range differences {
		lines := matchingLines(d, content, old)
		if len(lines) == 0 {
			continue
		}
		// noDifference has nothing of its own to say, and it only matches at
		// all when line endings were folded above, which is then what the
		// first note is about: old does not occur in raw as it stands.
		notes := joinNotes(describeEndings(raw, old, lines[0], noun), describe(d, content, old, lines[0], noun))
		return fmt.Sprintf("%s (near %s)", notes, lineList(lines))
	}
	return ""
}

// matchingLines are the lines on which old starts in content once d is erased
// from both.
//
// A description compares old with the file line by line from the start of each
// line, so it only holds for a match that starts a line. One that starts
// mid-line is left to the hints that quote the line instead of describing it.
func matchingLines(d difference, content, old []byte) []int {
	// An old block of spaces and tabs alone normalizes to nothing, which
	// occurs nowhere: it says nothing about what differs.
	normContent, normOld := normalize(d, content), normalize(d, old)
	var lines []int
	for _, pos := range offsets(normContent, normOld) {
		if d == noDifference || startsLine(normContent[:pos]) {
			lines = append(lines, lineAt(normContent, pos))
		}
	}
	return lines
}

// describeEndings says what the CRLF line endings of raw have to do with the
// match of old that starts at the given 1-based line, or returns "" when they
// have nothing to do with it.
//
// The caller folds a file that is CRLF throughout before asking for a hint
// unless a block holds a CR, so CRLF seen here normally means the file mixes
// line endings, which the caller matches as is. The lines that end with CRLF
// are then named, since those are the ones the old block has to end with "\r"
// as well.
func describeEndings(raw, old []byte, line int, noun string) string {
	if crlf.Uniform(raw) {
		return usesCRLF
	}
	return describeCRLF(raw, old, line, noun)
}

// textHint is the hint for a block that says something else than the file
// does, or "" when nothing in the file comes close.
func textHint(raw, old []byte, noun string) string {
	content := crlf.ToLF(raw)
	line, note := runHint(content, old, noun)
	if line == 0 {
		line, note = closestLine(content, old)
	}
	if line == 0 {
		return ""
	}
	return fmt.Sprintf("%s (near line %d)", joinNotes(endingsNote(raw), note), line)
}

// endingsNote says which line endings a file with CRLF has, for a hint that
// does not know which lines the old block covers.
func endingsNote(raw []byte) string {
	switch {
	case crlf.Uniform(raw):
		return usesCRLF
	case bytes.Contains(raw, []byte("\r\n")):
		return "the file has mixed line endings"
	default:
		return ""
	}
}

// joinNotes puts the two notes in a row, either of which may be "".
func joinNotes(first, second string) string {
	if first == "" || second == "" {
		return first + second
	}
	return first + "; " + second
}

// A difference is one kind of whitespace that a block and the file may have
// otherwise at some place in a line.
type difference int

const (
	// noDifference is there for a file that differs in line endings alone.
	noDifference difference = iota
	trailingDifference
	leadingDifference
	innerDifference
)

// differences are the kinds in the order a hint tries them.
var differences = [...]difference{noDifference, trailingDifference, leadingDifference, innerDifference}

// normalize erases one kind of difference from b. It keeps the number of
// lines, so that a line number found in the normalized content is valid in
// the original.
func normalize(d difference, b []byte) []byte {
	switch d {
	case trailingDifference:
		return trailingWhitespace(b)
	case leadingDifference:
		return leadingWhitespace(b)
	case innerDifference:
		return innerWhitespace(b)
	default:
		return b
	}
}

// describe explains, for the match that starts at the given 1-based line of
// content, what the file has that old does not, or the other way round, or is
// "" when d has nothing to say.
func describe(d difference, content, old []byte, line int, noun string) string {
	switch d {
	case trailingDifference:
		return describeTrailingWhitespace(content, old, line, noun)
	case leadingDifference:
		return describeLeadingWhitespace(content, old, line, noun)
	case innerDifference:
		return describeInnerWhitespace(content, old, line, noun)
	default:
		return ""
	}
}

// trailingWhitespace drops the run of spaces and tabs at the end of each line.
func trailingWhitespace(b []byte) []byte {
	lines := bytes.Split(b, newline)
	for i, line := range lines {
		lines[i] = bytes.TrimRight(line, " \t")
	}
	return bytes.Join(lines, newline)
}

// describeTrailingWhitespace compares what old and the matched region of
// content carry at the end of each line and reports the first pair that
// differs. One pair must, or the blocks would have matched as they are.
//
// Both sides are named, as the leading and inner descriptions do. Stopping
// at the first line that merely has trailing whitespace would name a line
// that carries the same whitespace on both sides and so matches, and naming
// one side alone reads as if the other end were bare when both carry
// whitespace and only the amount differs.
func describeTrailingWhitespace(content, old []byte, line int, noun string) string {
	oldLines, fileLines := region(content, old, line)
	i := 0
	for i+1 < len(oldLines) && bytes.Equal(trailing(fileLines[i]), trailing(oldLines[i])) {
		i++
	}
	return fmt.Sprintf("file line %d ends with %s, %s line %d with %s",
		line+i, describeTrailing(trailing(fileLines[i])), noun, i+1, describeTrailing(trailing(oldLines[i])))
}

// trailing returns the run of spaces and tabs at the end of line.
func trailing(line []byte) []byte {
	return line[len(bytes.TrimRight(line, " \t")):]
}

func describeTrailing(ws []byte) string {
	if len(ws) == 0 {
		return "no trailing whitespace"
	}
	return describeRun(ws)
}

// leadingWhitespace drops the run of spaces and tabs each line starts with.
func leadingWhitespace(b []byte) []byte {
	lines := bytes.Split(b, newline)
	for i, line := range lines {
		lines[i] = bytes.TrimLeft(line, " \t")
	}
	return bytes.Join(lines, newline)
}

// describeLeadingWhitespace compares the indentation of old and of the
// matched region of content line by line and reports the first pair that
// differs. One must, or the blocks would have matched as they are.
func describeLeadingWhitespace(content, old []byte, line int, noun string) string {
	oldLines, fileLines := region(content, old, line)
	i := 0
	for i+1 < len(oldLines) && bytes.Equal(indent(fileLines[i]), indent(oldLines[i])) {
		i++
	}
	return fmt.Sprintf("file line %d starts with %s, %s line %d with %s",
		line+i, describeIndent(indent(fileLines[i])), noun, i+1, describeIndent(indent(oldLines[i])))
}

// indent returns the run of spaces and tabs that line starts with.
func indent(line []byte) []byte {
	return line[:len(line)-len(bytes.TrimLeft(line, " \t"))]
}

func describeIndent(ws []byte) string {
	if len(ws) == 0 {
		return "no indentation"
	}
	return describeRun(ws)
}

// describeRun names a non-empty run of spaces and tabs.
func describeRun(ws []byte) string {
	tabs := bytes.Count(ws, []byte("\t"))
	spaces := len(ws) - tabs
	switch {
	case tabs > 0 && spaces > 0:
		return "mixed tabs and spaces"
	case tabs > 0:
		return plural(tabs, "tab")
	default:
		return plural(spaces, "space")
	}
}

// innerWhitespace collapses every run of spaces and tabs in a line into a
// single space, wherever it is. It comes after the trailing and leading
// normalizations, so a difference it alone erases lies inside a line, or is
// spread over more than one of the three places.
func innerWhitespace(b []byte) []byte {
	lines := bytes.Split(b, newline)
	for i, line := range lines {
		lines[i] = collapse(line)
	}
	return bytes.Join(lines, newline)
}

// collapse returns line with every run of spaces and tabs as one space.
func collapse(line []byte) []byte {
	out := make([]byte, 0, len(line))
	for i, c := range line {
		switch {
		case !isBlank(c):
			out = append(out, c)
		case i == 0 || !isBlank(line[i-1]):
			out = append(out, ' ')
		}
	}
	return out
}

// describeInnerWhitespace walks the first line of the matched region that
// differs from old as written and reports the first run of whitespace whose
// two versions disagree. The lines are equal once every run is collapsed to
// one space, so the runs pair up one to one.
func describeInnerWhitespace(content, old []byte, line int, noun string) string {
	oldLines, fileLines := region(content, old, line)
	i := 0
	for i+1 < len(oldLines) && bytes.Equal(oldLines[i], fileLines[i]) {
		i++
	}
	fileRun, oldRun := differingRuns(fileLines[i], oldLines[i])
	return fmt.Sprintf("file line %d has %s where the %s has %s", line+i, describeRun(fileRun), noun, describeRun(oldRun))
}

// differingRuns returns the first pair of whitespace runs, at the same place
// in a and b, that are not the same bytes. a and b are to be equal once their
// runs are collapsed. When all their runs are the same, both are empty.
func differingRuns(a, b []byte) (runA, runB []byte) {
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		runA, runB = indent(a[i:]), indent(b[j:])
		if !bytes.Equal(runA, runB) {
			return runA, runB
		}
		// Past the run, or past the one byte that is none.
		i += max(len(runA), 1)
		j += max(len(runB), 1)
	}
	return indent(a[i:]), indent(b[j:])
}

func isBlank(c byte) bool {
	return c == ' ' || c == '\t'
}

// region returns the lines of old and the same number of lines of content
// starting at the given 1-based line, which is where a normalized match
// begins. Both blocks are split the same way, and since normalizations keep
// line counts, the file lines are the ones the match covers. A line that is
// not in content is empty.
func region(content, old []byte, line int) (oldLines, fileLines [][]byte) {
	oldLines = bytes.Split(old, newline)
	fileLines = make([][]byte, len(oldLines))
	copy(fileLines, linesFrom(bytes.Split(content, newline), line))
	return oldLines, fileLines
}

// linesFrom returns lines from the given 1-based one on: all of them for a
// number below 1, and none for one past the last.
func linesFrom(lines [][]byte, line int) [][]byte {
	return lines[within(line, 1, len(lines)+1)-1:]
}

// describeCRLF names the lines of raw, among those the old block covers when
// its match starts at the given 1-based line, that end with CRLF where the
// old block has LF, or returns "" when there are none. The last line the old
// block covers is left out: the old block ends before that line's break, so
// the break is not part of what has to match.
func describeCRLF(raw, old []byte, line int, noun string) string {
	lines := crlfLines(linesFrom(bytes.SplitAfter(raw, newline), line), bytes.Count(old, newline))
	if len(lines) == 0 {
		return ""
	}
	fileNums := make([]int, len(lines))
	for i, n := range lines {
		fileNums[i] = n + line - 1
	}
	verb := "ends"
	if len(lines) > 1 {
		verb = "end"
	}
	return fmt.Sprintf("file %s %s with CRLF, %s %s with LF", lineRuns(fileNums), verb, noun, lineRuns(lines))
}

// crlfLines are the 1-based numbers of those of the first n lines, or of all
// when there are fewer, that end with CRLF.
func crlfLines(lines [][]byte, n int) []int {
	var out []int
	for i, line := range lines {
		if i < n && bytes.HasSuffix(line, []byte("\r\n")) {
			out = append(out, i+1)
		}
	}
	return out
}

// lineRuns renders ascending line numbers the way lineList does, with each
// run of consecutive numbers written as its first and last: "lines 2-4, 7".
func lineRuns(lines []int) string {
	var parts []string
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		part := strconv.Itoa(lines[i])
		if j > i {
			part += "-" + strconv.Itoa(lines[j])
		}
		parts = append(parts, part)
		i = j + 1
	}
	noun := "line"
	if len(lines) != 1 {
		noun = "lines"
	}
	return noun + " " + strings.Join(parts, ", ")
}

// run is lines of the old block that are in the file, whole and in a row: how
// many, and the 0-based line each side has the first of them on.
type run struct {
	size, file, old int
}

// runHint reports the longest run of lines of old that appears in content. It
// returns the 1-based file line where the run starts and a note naming the
// lines of old it covers and the line next to it that must differ, quoted from
// the file where there is one such line, or 0 when there is no run to report.
// A single matching line says nothing, since a brace or a blank line matches
// anywhere, so at least two lines must match. A run that covers all of old
// leaves nothing that differs, and is not reported either.
func runHint(content, old []byte, noun string) (int, string) {
	oldLines, fileLines := bytes.Split(old, newline), bytes.Split(content, newline)
	r := longestRun(fileLines, oldLines)
	if r.size < 2 || r.size == len(oldLines) {
		return 0, ""
	}
	differs := linesBeside(r, len(oldLines))
	return r.file + 1, fmt.Sprintf("lines %d-%d of the %s match file lines %d-%d; %s%s",
		r.old+1, r.old+r.size, noun, r.file+1, r.file+r.size, differLines(differs), facingLine(fileLines, r, differs))
}

// longestRun finds the longest run of consecutive lines of old that appears in
// the file, at any offset into old. Lines are compared whole: a line of old
// ending a longer file line is not a match. On a tie the earliest place in the
// file wins, and within it the earliest place in old.
func longestRun(fileLines, oldLines [][]byte) run {
	var best run
	for j := range fileLines {
		for i := range oldLines {
			if j > 0 && i > 0 && bytes.Equal(fileLines[j-1], oldLines[i-1]) {
				continue // inside a run already counted from where it starts
			}
			if n := sameLines(fileLines[j:], oldLines[i:]); n > best.size {
				best = run{size: n, file: j, old: i}
			}
		}
	}
	return best
}

// sameLines returns the number of lines a and b begin with in common.
func sameLines(a, b [][]byte) int {
	n := 0
	for n < len(a) && n < len(b) && bytes.Equal(a[n], b[n]) {
		n++
	}
	return n
}

// linesBeside are the 1-based lines next to the run in an old block of size
// lines, which are the ones known to differ: the line before it, the line
// after it, or both.
func linesBeside(r run, size int) []int {
	var lines []int
	if r.old > 0 {
		lines = append(lines, r.old)
	}
	if r.old+r.size < size {
		lines = append(lines, r.old+r.size+1)
	}
	return lines
}

// facingLine quotes the file line that faces the one line of old known to
// differ, or is "" when the file has none there.
//
// That line is the one to compare it against, and quoting it saves the reader
// the trip back to the file. Where two differ, one before the run and one
// after, neither is the line to fix and quoting one of them would point at the
// wrong end as often as the right one.
func facingLine(fileLines [][]byte, r run, differs []int) string {
	if len(differs) != 1 {
		return ""
	}
	facing := r.file - 1
	if differs[0] > r.old {
		facing = r.file + r.size
	}
	text, ok := fileLine(fileLines, facing)
	if !ok {
		return ""
	}
	return fmt.Sprintf(": file line %d is %s", facing+1, quoteLine(text))
}

// fileLine returns the line of the file at the 0-based index, and whether
// there is one there. Splitting a file that ends with a line break leaves an
// empty last element that is not a line of the file, and quoting it would
// report an empty line where the file simply ends.
func fileLine(lines [][]byte, i int) ([]byte, bool) {
	if i < 0 || i >= len(lines) || (i == len(lines)-1 && len(lines[i]) == 0) {
		return nil, false
	}
	return lines[i], true
}

// closestLine finds the file line that carries most of a one-line old block
// and reports it with the line quoted, or 0 when no line carries enough of
// it. It is the last thing a hint tries: the normalizations have found no
// whitespace difference that explains the block, and runHint works on two
// lines or more, so a block of one line that differs in what it says has
// nothing to report without this.
//
// A line has to carry minOverlap bytes of the block, and half of it, rounded
// down, before it is named. What is being scored is a lead for a reader who
// will look at the line, and a line that shares less of a block is one the
// reader would not recognize. On a tie the earliest line in the file wins, as
// it does in longestRun.
//
// A block of several lines is left to runHint. Scoring one against a single
// line of the file would be comparing things of different shapes, and the
// line that came out of it would be named on the strength of whichever of
// the block's lines it resembled.
func closestLine(content, old []byte) (int, string) {
	if bytes.Contains(old, newline) || len(old) < minOverlap {
		return 0, ""
	}
	line, text, score := mostCarrying(bytes.Split(content, newline), old)
	if score < max(minOverlap, len(old)/2) {
		return 0, ""
	}
	return line, fmt.Sprintf("the closest line is file line %d: %s", line, quoteLine(text))
}

// mostCarrying returns the first of the lines that carry the most of old, with
// its 1-based number and how much of old it carries, or 0 when none carries
// any.
func mostCarrying(lines [][]byte, old []byte) (number int, text []byte, score int) {
	for i, line := range lines {
		if s := overlap(line, old); s > score {
			number, text, score = i+1, line, s
		}
	}
	return number, text, score
}

// overlap scores how much of old a line carries: the longest run of bytes
// old begins with that appears somewhere in the line, plus the longest run
// it ends with that appears after that run, the two chosen together.
//
// Choosing them together is what makes the score follow a typo. Taking the
// longest head first and looking for a tail behind it spends the head on
// whatever short run repeats earliest in the line, and the tail is then
// hunted in what little is left; a block whose middle word was mistyped
// scores near nothing that way, and near all of itself this way.
//
// The two runs must sit apart in the line by no more than gapSlack bytes
// more than they do in old, which is what stops a long line from scoring by
// carrying the head at one end and the tail at the other. A run of zero is
// allowed on either side, and is what a block whose beginning or end was
// mistyped falls back to; with one run there is no distance to check.
func overlap(line, old []byte) int {
	suffixes := make([]int, len(line)+1)
	for k := range suffixes {
		suffixes[k] = commonSuffix(old, line[:k])
	}
	best := 0
	for _, s := range suffixes {
		best = max(best, s)
	}
	for i := 0; i <= len(line); i++ {
		p := commonPrefix(old, line[i:])
		if p == 0 {
			continue
		}
		best = max(best, p)
		// The bound on k is the rule about the distance between the two
		// runs. Asking that the line hold no more than gapSlack bytes more
		// between them than old does is, once the runs themselves cancel
		// from both sides, the same as asking that the tail end no further
		// than the whole of old plus the slack past where the head began.
		for k := i + p; k <= len(line) && k <= i+len(old)+gapSlack; k++ {
			// A tail that reaches back into the head counts from its end.
			best = max(best, p+min(suffixes[k], len(old)-p, k-i-p))
		}
	}
	return best
}

// commonPrefix returns the number of bytes a and b begin with in common.
func commonPrefix(a, b []byte) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// commonSuffix returns the number of bytes a and b end with in common.
func commonSuffix(a, b []byte) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

// differLines words the lines of old, next to the matched run, that are
// known not to match: one before it, one after it, or both.
func differLines(lines []int) string {
	switch len(lines) {
	case 0:
		return "no line differs"
	case 1:
		return fmt.Sprintf("line %d differs", lines[0])
	case 2:
		return fmt.Sprintf("lines %d and %d differ", lines[0], lines[1])
	default:
		return lineList(lines) + " differ"
	}
}

// quoteLine renders a line of the file so that a hint can carry what the
// file actually says, not only where it is. It is quoted the way Go quotes a
// string, which makes tabs and control characters visible: an old block that
// was typed with the wrong whitespace differs in exactly those bytes, and a
// bare copy of the line would hide the difference it was printed to show.
//
// Only one line is ever quoted, and a long one is cut to quoteMax bytes with
// an ellipsis after the closing quote. The cut is by bytes, so it can fall
// inside a multi-byte character; the quoting then shows that byte as an
// escape, which is honest about what is there and is followed by the
// ellipsis that says the line goes on.
//
// Whatever the line holds is shown, a "\r" at its end included: a hint that
// quotes from content whose line endings were folded away is quoting one the
// file really has there. Surroundings, which works on the file as it was
// read, takes the line ending off itself.
func quoteLine(line []byte) string {
	if len(line) > quoteMax {
		return strconv.Quote(string(line[:quoteMax])) + "..."
	}
	return strconv.Quote(string(line))
}

func lineList(lines []int) string {
	nums := make([]string, len(lines))
	for i, n := range lines {
		nums[i] = strconv.Itoa(n)
	}
	noun := "line"
	if len(lines) != 1 {
		noun = "lines"
	}
	return noun + " " + strings.Join(nums, ", ")
}

func times(n int) string {
	if n == 1 {
		return "once"
	}
	return fmt.Sprintf("%d times", n)
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

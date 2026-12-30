package main

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/iwamot/sub1/internal/block"
	"github.com/iwamot/sub1/internal/crlf"
	"github.com/iwamot/sub1/internal/occur"
)

// plan is what a call comes to once the file has been read: the content to
// write and the lines that say what was replaced, or, when refused, the
// lines that say why nothing is.
type plan struct {
	content []byte
	report  string
	refused bool
}

// refusal is the plan of a call that leaves the file as it is.
func refusal(lines ...string) plan {
	return plan{report: strings.Join(lines, "\n"), refused: true}
}

// edit is what the blocks on stdin ask for.
type edit interface {
	// plan works the edit out against the file's content. path is what the
	// report calls the file.
	plan(path string, content []byte) plan
}

// parseEdit reads the blocks on stdin as the edit the flags ask for.
func parseEdit(a cliArgs, input []byte) (edit, error) {
	sep := []byte(a.separator)
	if a.pairs {
		pairs, err := block.SplitPairs(input, sep)
		return pairsEdit(pairs), err
	}
	if a.rangeMode {
		r, err := block.SplitRange(input, sep)
		return rangeEdit(r), err
	}
	blocks, err := block.Split(input, sep)
	return countedEdit{blocks: blocks, expected: a.expected}, err
}

// editsAsCRLF reports whether the blocks are to be converted to CRLF before
// they are matched. They come from a heredoc and end their lines with LF. A
// file that ends every line with CRLF is edited as CRLF, unless a block
// holds a CR and so says itself which line endings it means.
func editsAsCRLF(content []byte, blocks ...[]byte) bool {
	for _, b := range blocks {
		if bytes.ContainsRune(b, '\r') {
			return false
		}
	}
	return crlf.Uniform(content)
}

// inFile is block as it is matched against the file.
func inFile(block []byte, asCRLF bool) []byte {
	if asCRLF {
		return crlf.ToCRLF(block)
	}
	return block
}

// notesOn lists the notes on one replacement of old by new.
func notesOn(content, old, new []byte, asCRLF bool) []string {
	var notes []string
	if asCRLF {
		notes = append(notes, "CRLF")
	}
	return append(notes, occur.Notes(content, old, new)...)
}

// countedEdit replaces every occurrence of one old block, when there are as
// many as expected.
type countedEdit struct {
	blocks   block.Blocks
	expected int
}

func (e countedEdit) plan(path string, content []byte) plan {
	asCRLF := editsAsCRLF(content, e.blocks.Old, e.blocks.New)
	old, new := inFile(e.blocks.Old, asCRLF), inFile(e.blocks.New, asCRLF)
	lines := occur.Lines(content, old)
	if len(lines) != e.expected {
		// The hint that has to compare the blocks, the one for a count that
		// fell short, is handed the LF form so that line endings do not
		// drown out the real difference.
		hint := hintOn(content, old, e.blocks.Old, len(lines), e.expected, asCRLF, "old block")
		return refusal(withHint(occur.Mismatch(path, lines, e.expected, hint != ""), hint)...)
	}
	return plan{
		content: occur.Replace(content, old, new),
		report:  occur.Summary(path, lines, notesOn(content, old, new, asCRLF)),
	}
}

// pairsEdit is the edit of --pairs: every pair is checked against the file
// as it is, and the file changes only when every old block occurs exactly
// once and no two of them share text. A pair that fails is reported with its
// number and the report a single replacement would give, and every failing
// pair is reported, so that one call says all there is to fix.
type pairsEdit []block.Blocks

func (e pairsEdit) plan(path string, content []byte) plan {
	failures, sets, summaries := gather(planPairs(path, content, e))
	if len(failures) > 0 {
		return refusal(failures...)
	}
	edits, overlap := occur.Merge(content, sets)
	if overlap != nil {
		return refusal(overlapReport(path, *overlap))
	}
	return plan{content: occur.Apply(content, edits), report: strings.Join(summaries, "\n")}
}

// pairPlan is what one pair comes to by itself: its edits and the line that
// says what they replace, or, when it fails, the lines that say why.
type pairPlan struct {
	edits   []occur.Edit
	summary string
	failure []string
}

// planPairs works out every pair by itself, in order.
func planPairs(path string, content []byte, pairs []block.Blocks) []pairPlan {
	asCRLF := editsAsCRLF(content, texts(pairs)...)
	plans := make([]pairPlan, len(pairs))
	for i, p := range pairs {
		plans[i] = planPair(fmt.Sprintf("%s: pair %d", path, i+1), content, p, asCRLF)
	}
	return plans
}

// texts are the blocks of all the pairs.
func texts(pairs []block.Blocks) [][]byte {
	var out [][]byte
	for _, p := range pairs {
		out = append(out, p.Old, p.New)
	}
	return out
}

// planPair works out one pair, which the report calls label.
func planPair(label string, content []byte, p block.Blocks, asCRLF bool) pairPlan {
	old, new := inFile(p.Old, asCRLF), inFile(p.New, asCRLF)
	lines := occur.Lines(content, old)
	if len(lines) != 1 {
		hint := hintOn(content, old, p.Old, len(lines), 1, asCRLF, "old block")
		return pairPlan{failure: withHint(occur.PairMismatch(label, lines, hint != ""), hint)}
	}
	return pairPlan{
		edits:   occur.Edits(content, old, new),
		summary: occur.Summary(label, lines, notesOn(content, old, new, asCRLF)),
	}
}

// gather puts together what the pairs came to: the lines of those that
// failed, and the edits of every pair and the summaries of the others.
func gather(plans []pairPlan) (failures []string, sets [][]occur.Edit, summaries []string) {
	for _, p := range plans {
		sets = append(sets, p.edits)
		if len(p.failure) > 0 {
			failures = append(failures, p.failure...)
			continue
		}
		summaries = append(summaries, p.summary)
	}
	return failures, sets, summaries
}

// overlapReport is the line for two pairs that would rewrite the same text.
func overlapReport(path string, o occur.Overlap) string {
	return fmt.Sprintf("sub1: %s: pair %d overlaps pair %d at line %d; shorten one of the two old blocks so they do not share text",
		path, o.Second+1, o.First+1, o.Line)
}

// rangeEdit is the edit of --range: the stretch from the start block through
// the first end block after it is replaced by the new block. The start block
// has to occur exactly once, which is what makes the stretch one place, and
// the lines it covered are always reported, since they were never shown in
// full.
type rangeEdit block.Range

func (e rangeEdit) plan(path string, content []byte) plan {
	asCRLF := editsAsCRLF(content, e.Start, e.End, e.New)
	start, end, new := inFile(e.Start, asCRLF), inFile(e.End, asCRLF), inFile(e.New, asCRLF)
	st := occur.FindStretch(content, start, end)
	if len(st.Starts) != 1 {
		hint := hintOn(content, start, e.Start, len(st.Starts), 1, asCRLF, "start block")
		return refusal(withHint(occur.StartMismatch(path, st.Starts, hint != ""), hint)...)
	}
	if st.End < 0 {
		if len(st.Before) > 0 {
			return refusal("sub1: " + occur.EndMismatch(path, st.Starts[0], st.Before, false))
		}
		// The hint looks only after the start block, where the end block
		// has to be.
		after := occur.MaskBefore(content, st.Begin+len(start))
		hint := hintOn(after, end, e.End, 0, 1, asCRLF, "end block")
		return refusal(withHint(occur.EndMismatch(path, st.Starts[0], nil, hint != ""), hint)...)
	}
	// The stretch occurs once in the file, as FindStretch explains, so it
	// can be replaced as an old block would be, deleting whole lines the
	// same way when the new block is empty.
	old := content[st.Begin:st.End]
	first, last := st.Lines(content)
	return plan{
		content: occur.Replace(content, old, new),
		report:  occur.RangeSummary(path, first, last, notesOn(content, old, new, asCRLF)),
	}
}

// hintOn is what helps with an old block that was found a number of times
// other than expected, or "" when nothing does. lfOld is the block as it was
// written, old as it was looked for, and noun what the hint calls it.
func hintOn(content, old, lfOld []byte, found, expected int, asCRLF bool, noun string) string {
	if found >= expected {
		// Nothing is missing here. What helps instead is telling the places
		// that were found apart, to widen the block around one.
		return occur.Surroundings(content, old)
	}
	// Mask takes the occurrences that were found out of the way, before the
	// fold, so that the hint describes what is missing rather than a match
	// that is already there.
	masked := occur.Mask(content, old)
	if asCRLF {
		masked = crlf.ToLF(masked)
	}
	return occur.Hint(masked, lfOld, noun)
}

// withHint is the lines that report one count: the count line, and the hint
// when there is one. A count line that is followed by a hint leaves out the
// suggestion to read the file that it would otherwise end with, so the hint
// has to be known before the count line is worded.
func withHint(count, hint string) []string {
	lines := []string{"sub1: " + count}
	if hint != "" {
		lines = append(lines, "  hint: "+hint)
	}
	return lines
}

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
	old, new := e.blocks.Old, e.blocks.New
	asCRLF := editsAsCRLF(content, old, new)
	if asCRLF {
		old, new = crlf.ToCRLF(old), crlf.ToCRLF(new)
	}
	lines := occur.Lines(content, old)
	if len(lines) != e.expected {
		count := func(hinted bool) string { return occur.Mismatch(path, lines, e.expected, hinted) }
		// The hint that has to compare the blocks, the one for a count that
		// fell short, is handed the LF form so that line endings do not
		// drown out the real difference.
		return refusal(mismatchLines(count, content, old, e.blocks.Old, lines, e.expected, asCRLF, "old block")...)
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
	var blocks [][]byte
	for _, p := range e {
		blocks = append(blocks, p.Old, p.New)
	}
	asCRLF := editsAsCRLF(content, blocks...)
	var failures, summaries []string
	sets := make([][]occur.Edit, len(e))
	for i, p := range e {
		old, new := p.Old, p.New
		if asCRLF {
			old, new = crlf.ToCRLF(old), crlf.ToCRLF(new)
		}
		label := fmt.Sprintf("%s: pair %d", path, i+1)
		lines := occur.Lines(content, old)
		if len(lines) != 1 {
			count := func(hinted bool) string { return occur.PairMismatch(label, lines, hinted) }
			failures = append(failures, mismatchLines(count, content, old, p.Old, lines, 1, asCRLF, "old block")...)
			continue
		}
		sets[i] = occur.Edits(content, old, new)
		summaries = append(summaries, occur.Summary(label, lines, notesOn(content, old, new, asCRLF)))
	}
	if len(failures) > 0 {
		return refusal(failures...)
	}
	edits, overlap := occur.Merge(content, sets)
	if overlap != nil {
		return refusal(fmt.Sprintf("sub1: %s: pair %d overlaps pair %d at line %d; shorten one of the two old blocks so they do not share text",
			path, overlap.Second+1, overlap.First+1, overlap.Line))
	}
	return plan{content: occur.Apply(content, edits), report: strings.Join(summaries, "\n")}
}

// rangeEdit is the edit of --range: the stretch from the start block through
// the first end block after it is replaced by the new block. The start block
// has to occur exactly once, which is what makes the stretch one place, and
// the lines it covered are always reported, since they were never shown in
// full.
type rangeEdit block.Range

func (e rangeEdit) plan(path string, content []byte) plan {
	start, end, new := e.Start, e.End, e.New
	asCRLF := editsAsCRLF(content, start, end, new)
	if asCRLF {
		start, end, new = crlf.ToCRLF(start), crlf.ToCRLF(end), crlf.ToCRLF(new)
	}
	st := occur.FindStretch(content, start, end)
	if len(st.Starts) != 1 {
		count := func(hinted bool) string { return occur.StartMismatch(path, st.Starts, hinted) }
		return refusal(mismatchLines(count, content, start, e.Start, st.Starts, 1, asCRLF, "start block")...)
	}
	if st.End < 0 {
		if len(st.Before) > 0 {
			return refusal("sub1: " + occur.EndMismatch(path, st.Starts[0], st.Before, false))
		}
		// The hint looks only after the start block, where the end block
		// has to be.
		count := func(hinted bool) string { return occur.EndMismatch(path, st.Starts[0], nil, hinted) }
		after := occur.MaskBefore(content, st.Begin+len(start))
		return refusal(mismatchLines(count, after, end, e.End, nil, 1, asCRLF, "end block")...)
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

// mismatchLines reports one count that is not the expected one: the count
// line that count builds, and the hint that may follow it.
// noun is what the hint calls the block.
func mismatchLines(count func(hinted bool) string, content, old, lfOld []byte, lines []int, expected int, asCRLF bool, noun string) []string {
	// The hint is worked out first: a count line that is followed by one
	// leaves out the suggestion to read the file that it would otherwise
	// end with.
	hint := ""
	if len(lines) < expected {
		// Mask takes the occurrences that were found out of the way, before
		// the fold, so that the hint describes what is missing rather than a
		// match that is already there.
		hintContent := occur.Mask(content, old)
		if asCRLF {
			hintContent = crlf.ToLF(hintContent)
		}
		hint = occur.HintAs(hintContent, lfOld, noun)
	} else {
		// Nothing is missing here. What helps instead is telling the places
		// that were found apart, to widen the block around one.
		hint = occur.Surroundings(content, old)
	}
	out := []string{"sub1: " + count(hint != "")}
	if hint != "" {
		out = append(out, "  hint: "+hint)
	}
	return out
}

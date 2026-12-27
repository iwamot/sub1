package block

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// lineSets are every set of the lines given, as the package splits them.
func lineSets(lines ...string) [][][]byte {
	var out [][][]byte
	for mask := range 1 << len(lines) {
		var set [][]byte
		for i, line := range lines {
			if mask>>i&1 == 1 {
				set = append(set, []byte(line))
			}
		}
		out = append(out, set)
	}
	return out
}

// The separator suggested is one no line equals: the first free one of the
// three fixed ones, else the current one grown by its last character as
// little as it takes, which stays valid text.
func TestFreeSeparatorIsOneNoLineEquals(t *testing.T) {
	for _, sep := range []string{"====", "——", "a", "%%%"} {
		last, _ := utf8.DecodeLastRuneInString(sep)
		for _, lines := range lineSets("%%%%", "@@@@", "####", sep, sep+string(last), sep+string(last)+string(last), "a%%%%") {
			got := freeSeparator(lines, []byte(sep))
			if !utf8.Valid(got) || holdsAny(lines, string(got)) {
				t.Fatalf("freeSeparator(%q, %q) = %q", lines, sep, got)
			}
			fixed := []string{"%%%%", "@@@@", "####"}
			if i := slices.Index(fixed, string(got)); i >= 0 {
				for _, earlier := range fixed[:i] {
					if !holdsAny(lines, earlier) {
						t.Errorf("freeSeparator(%q, %q) = %q, with %q free", lines, sep, got, earlier)
					}
				}
				continue
			}
			if !holdsAny(lines, "####") || !strings.HasPrefix(string(got), sep+string(last)) || strings.Trim(string(got[len(sep):]), string(last)) != "" {
				t.Errorf("freeSeparator(%q, %q) = %q", lines, sep, got)
			}
			for grown := sep + string(last); len(grown) < len(got); grown += string(last) {
				if !holdsAny(lines, grown) {
					t.Errorf("freeSeparator(%q, %q) = %q, with %q free", lines, sep, got, grown)
				}
			}
		}
	}
}

func holdsAny(lines [][]byte, s string) bool {
	for _, line := range lines {
		if string(line) == s {
			return true
		}
	}
	return false
}

func TestHoldsComparesWholeLines(t *testing.T) {
	for _, lines := range lineSets("a", "ab", "", "a ", "A") {
		for _, s := range []string{"a", "ab", "", "a ", "A", "b"} {
			if got := holds(lines, []byte(s)); got != holdsAny(lines, s) {
				t.Errorf("holds(%q, %q) = %v", lines, s, got)
			}
		}
	}
}

// The line named is the first that is the separator once spaces and tabs are
// taken off its end, and is not the separator as it is.
func TestNearlySepNamesTheFirstLineWithBlanksAfterTheSeparator(t *testing.T) {
	kinds := []struct {
		line string
		near bool
	}{
		{"====", false}, {"==== ", true}, {"====\t ", true}, {" ====", false}, {"=====", false}, {"==== a", false}, {"", false}, {"====\r", false},
	}
	for _, a := range kinds {
		for _, b := range kinds {
			for _, c := range kinds {
				want := 0
				var lines [][]byte
				for i, k := range []struct {
					line string
					near bool
				}{a, b, c} {
					lines = append(lines, []byte(k.line))
					if k.near && want == 0 {
						want = i + 1
					}
				}
				if got := nearlySep(lines, []byte("====")); got != want {
					t.Errorf("nearlySep(%q) = %d, want %d", lines, got, want)
				}
			}
		}
	}
}

func TestTrailingWhitespaceNamesTheLineAndTheSeparator(t *testing.T) {
	for _, n := range []int{1, 2, 40} {
		for _, sep := range []string{"====", "——", `"`} {
			want := fmt.Sprintf("line %d looks like %q but has trailing whitespace; remove the spaces or tabs after it", n, sep)
			if got := trailingWhitespace(n, []byte(sep)).Error(); got != want {
				t.Errorf("trailingWhitespace(%d, %q) = %q, want %q", n, sep, got, want)
			}
		}
	}
}

// The count is given as it is, and the separator to move to is one no line
// equals.
func TestTooManySeparatorsSuggestsOneThatIsFree(t *testing.T) {
	for n := 3; n <= 5; n++ {
		for _, lines := range lineSets("====", "%%%%", "@@@@", "####", "=====") {
			got := tooManySeparators(n, lines, []byte("====")).Error()
			rest, ok := strings.CutPrefix(got, fmt.Sprintf(`found %d "====" lines, expected 2; a content line equals "====", so pass -d '`, n))
			free, rest, _ := strings.Cut(rest, "'")
			if !ok || rest != " and write "+free+" on both separator lines" || free == "" || slices.ContainsFunc(lines, func(line []byte) bool { return bytes.Equal(line, []byte(free)) }) {
				t.Errorf("tooManySeparators(%d, %q) = %q", n, lines, got)
			}
		}
	}
}

func TestPluralAgreesWithTheCount(t *testing.T) {
	for n, want := range map[int]string{0: "0 lines", 1: "1 line", 2: "2 lines", 11: "11 lines"} {
		if got := plural(n, "line"); got != want {
			t.Errorf("plural(%d) = %q, want %q", n, got, want)
		}
	}
}

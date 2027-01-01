package run_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE CARRIER OF #229, HELD AS CAPTURED. TestTwoRunsOfOneSeedRenderIdentically
// compares two renders of one seed byte for byte, and twice in 1302 runs beside
// the full suite it found them different. Both times the difference was the
// same: at a try with identical inputs one run's race fired and the other's did
// not, so the second run needed one more try before it FOUND. The requests
// overlapped both times. That is #146's miss -- an overlapping fan-out whose
// race did not fire -- surfacing in a comparison that names the finding try.
//
// WHAT THIS ARM HOLDS AND WHAT IT DOES NOT. It holds the two captured pairs in
// tests/run/fixtures/229 to the shape above: each pair differs, and differs
// ONLY in try lines before the FOUND line. It is the positive control for
// whatever narrowing #229 takes, and it touches no cell and no product code.
// It does NOT say the current render still looks like this -- the fixtures are
// HISTORICAL (see their README), and a change to Verdict.Render is expected to
// leave them behind. If this fails after such a change, revisit the arm; do not
// refresh the fixtures, which are the only record of what #229 was.

// captureIndent is go test's continuation indent on t.Logf. Verdict.Render
// writes every line from column 0 starting "concurrency:", so the captured
// bytes carry exactly this much in front of each line and no more.
const captureIndent = "        "

const renderPrefix = "concurrency:"

// The guard's three refusals, each its own sentinel for the same reason the
// confinement's are: an arm that accepts any error cannot tell which check
// refused, so one check can mask another's removal.
var (
	errNoNewline = errors.New("the capture does not end in a newline, so its last line may be cut")
	errIndent    = errors.New("a line is not indented by exactly the 8-space capture indent")
	errPrefix    = errors.New(`a line does not begin "concurrency:" after the capture indent`)
)

// unindentCapture strips EXACTLY captureIndent from every line and then
// requires the render's own prefix. Stripping "leading whitespace" instead
// would accept a capture indented 4 or 12 and would eat a byte a render
// carried; this refuses both, so the fixture cannot drift into a shape the
// arm silently tolerates.
func unindentCapture(raw string) ([]string, error) {
	if !strings.HasSuffix(raw, "\n") {
		return nil, errNoNewline
	}
	var out []string
	for i, line := range strings.Split(strings.TrimSuffix(raw, "\n"), "\n") {
		if !strings.HasPrefix(line, captureIndent) {
			return nil, fmt.Errorf("%w: line %d: %q", errIndent, i+1, line)
		}
		body := line[len(captureIndent):]
		if !strings.HasPrefix(body, renderPrefix) {
			return nil, fmt.Errorf("%w: line %d: %q", errPrefix, i+1, body)
		}
		out = append(out, body)
	}
	return out, nil
}

// The three ways a pair can fail to carry #229, each its own sentinel so an
// arm can require the RIGHT refusal: a check whose removal is caught by a
// different check is a check no arm measures.
var (
	errIdentical   = errors.New("the two renders are identical, so there is no carrier to hold")
	errNotTryLine  = errors.New("a differing line is not a try line")
	errNoSharedEnd = errors.New("the renders do not end on one shared FOUND line, so the difference is not confined to the tries before it")
)

// triesBeforeFound names what a pair may differ in: the stretch between their
// common head and their common FOUND line, every line of it a try line. It
// returns the two differing stretches, or an error saying what else moved.
func triesBeforeFound(a, b []string) (da, db []string, err error) {
	head := 0
	for head < len(a) && head < len(b) && a[head] == b[head] {
		head++
	}
	if head == len(a) && head == len(b) {
		return nil, nil, errIdentical
	}
	tail := 0
	for tail < len(a)-head && tail < len(b)-head && a[len(a)-1-tail] == b[len(b)-1-tail] {
		tail++
	}
	da, db = a[head:len(a)-tail], b[head:len(b)-tail]
	for _, side := range [][]string{da, db} {
		for _, l := range side {
			if !strings.HasPrefix(l, renderPrefix+"   try ") {
				return nil, nil, fmt.Errorf("%w: %q", errNotTryLine, l)
			}
		}
	}
	if tail == 0 || !strings.HasPrefix(a[len(a)-1], renderPrefix+"   FOUND ") {
		return nil, nil, errNoSharedEnd
	}
	return da, db, nil
}

func readCapture(t *testing.T, name string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("fixtures", "229", name))
	if err != nil {
		t.Fatalf("reading the captured render %s: %v", name, err)
	}
	lines, err := unindentCapture(string(raw))
	if err != nil {
		t.Fatalf("the captured render %s: %v", name, err)
	}
	return lines
}

func TestBothCapturedPairsOf229DifferOnlyInTheTriesBeforeFound(t *testing.T) {
	for _, pair := range []string{"5b34db0-iter614", "845e4bc-iter51"} {
		first := readCapture(t, pair+"-first.txt")
		second := readCapture(t, pair+"-second.txt")
		da, db, err := triesBeforeFound(first, second)
		if err != nil {
			t.Fatalf("%s: %v", pair, err)
		}
		proof.Logf(t, "PROOF %s: %d and %d render lines, differing only in try lines before FOUND: %d against %d",
			pair, len(first), len(second), len(da), len(db))
	}
}

// THE GUARD IS SHOWN TO REFUSE, NOT ONLY TO PASS. A check that was never seen
// failing is indistinguishable from one that cannot. Each row is a capture the
// guard exists to turn away, built from a real fixture line.
func TestTheCaptureGuardRefusesEveryIndentButItsOwn(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("fixtures", "229", "5b34db0-iter614-first.txt"))
	if err != nil {
		t.Fatalf("reading the fixture the guard is driven on: %v", err)
	}
	line := strings.SplitN(string(raw), "\n", 2)[0]
	body := strings.TrimPrefix(line, captureIndent)
	if body == line {
		t.Fatalf("the fixture's first line is not indented by the capture indent, so the rows below prove nothing: %q", line)
	}
	for _, row := range []struct {
		name, capture string
		want          error
	}{
		{"indented 4", strings.Repeat(" ", 4) + body + "\n", errIndent},
		{"8 characters that are not spaces", strings.Repeat("x", 8) + body + "\n", errIndent},
		{"indented 12", strings.Repeat(" ", 12) + body + "\n", errPrefix},
		{"a byte eaten after the indent", captureIndent + body[1:] + "\n", errPrefix},
		{"no final newline", line, errNoNewline},
	} {
		_, err := unindentCapture(row.capture)
		if !errors.Is(err, row.want) {
			t.Errorf("%s: want the refusal %q, got %v", row.name, row.want, err)
			continue
		}
		proof.Logf(t, "PROOF %s refused: %v", row.name, err)
	}
	if _, err := unindentCapture(line + "\n"); err != nil {
		t.Fatalf("the control, the real line: refused: %v", err)
	}
}

// THE CONFINEMENT IS SHOWN TO REFUSE TOO, EACH CHECK BY ITS OWN REASON. A
// difference anywhere but the tries before FOUND must fail, identical renders
// must fail, and a pair whose shared ending is not FOUND must fail -- or the arm
// above would pass on a fixture that had stopped showing #229. Each row names
// the reason it must be refused for, because two checks that catch each
// other's inputs make either one removable without an arm noticing.
func TestTheConfinementRefusesADifferenceOutsideTheTries(t *testing.T) {
	first := readCapture(t, "5b34db0-iter614-first.txt")
	second := readCapture(t, "5b34db0-iter614-second.txt")
	moved := append([]string(nil), second...)
	moved[0] = moved[0] + " (the header changed)"
	clean := renderPrefix + "   no overfill in 1 answerable fan-out(s)"
	firstClean := append(append([]string(nil), first[:len(first)-1]...), clean)
	secondClean := append(append([]string(nil), second[:len(second)-1]...), clean)
	for _, row := range []struct {
		name string
		a, b []string
		want error
	}{
		{"identical renders", first, first, errIdentical},
		{"the header differs", first, moved, errNotTryLine},
		{"both end on a shared line that is not FOUND", firstClean, secondClean, errNoSharedEnd},
	} {
		_, _, err := triesBeforeFound(row.a, row.b)
		if !errors.Is(err, row.want) {
			t.Errorf("%s: want the refusal %q, got %v", row.name, row.want, err)
			continue
		}
		proof.Logf(t, "PROOF %s refused: %v", row.name, err)
	}
}

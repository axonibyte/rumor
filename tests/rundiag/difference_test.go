package rundiag_test

import (
	"fmt"
	"strings"
	"testing"
)

// AN EQUALITY ORACLE THAT CANNOT SAY WHAT MOVED IS HALF AN ORACLE (quill, coop
// rumor/2367). `diagnosereproduce_test.go` compared two stdouts and, on
// failure, printed the exit code and stderr -- neither string, no lengths, no
// offset -- so every red from it read "or changed stdout" and no filter,
// verbosity flag or re-run could recover more. rook's 12-22 red on
// sll-driver-01 was diagnosed only because a DIFFERENT message happened to
// survive; the arm's own sentence named nothing.
//
// firstDifference is the byte offset where two strings first differ, or -1 when
// they are equal. BYTES AND NOT RUNES, deliberately: the subject is a captured
// stdout being compared for exact equality, so the unit that moved is the unit
// the comparison uses, and a rune-aligned answer would name a place the oracle
// does not read.
func firstDifference(a, b string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return n
	}
	return -1
}

// window is the slice of s around at, clamped to s, for showing a difference in
// context rather than quoting a whole stdout into a test log.
func window(s string, at, radius int) string {
	lo := at - radius
	if lo < 0 {
		lo = 0
	}
	hi := at + radius
	if hi > len(s) {
		hi = len(s)
	}
	return s[lo:hi]
}

// diffReport is what an equality oracle says when it fires: both lengths, the
// first differing offset, and a window of each side around it. It says
// "identical" when there is nothing to report, so a report that claims a
// difference unconditionally cannot pass for a diagnosis.
func diffReport(nameA, nameB, a, b string) string {
	at := firstDifference(a, b)
	if at < 0 {
		return fmt.Sprintf("%s and %s are identical (%d bytes)", nameA, nameB, len(a))
	}
	return fmt.Sprintf("%s is %d byte(s), %s is %d byte(s); they first differ at byte %d\n  %s: %q\n  %s: %q",
		nameA, len(a), nameB, len(b), at,
		nameA, window(a, at, 40),
		nameB, window(b, at, 40))
}

// THE REPORT NAMES WHERE TWO STDOUTS MOVED, and this is the arm that would have
// caught the defect it fixes: the old sentence contained no offset, no length
// and neither string, so every row below would have failed against it.
func TestTheDifferenceReportNamesWhereTwoStdoutsMoved(t *testing.T) {
	for _, c := range []struct {
		name string
		a, b string
		at   int
	}{
		{"differ at the very first byte", "abc", "xbc", 0},
		{"differ in the middle", "step 1\nstep 2\nstep 3", "step 1\nstep X\nstep 3", 12},
		{"one is a prefix of the other", "same start", "same start and more", 10},
		{"equal but for the last byte", "aaaa", "aaab", 3},
		{"a digit moved ahead of a multi-byte rune", "time 12:00 ✓", "time 12:01 ✓", 9},
		{"the difference is INSIDE a multi-byte rune", "ok ✓", "ok ✗", 5},
	} {
		if got := firstDifference(c.a, c.b); got != c.at {
			t.Errorf("%s: firstDifference says byte %d, want %d", c.name, got, c.at)
		}
		rep := diffReport("plain", "shrunk", c.a, c.b)
		for _, want := range []string{
			fmt.Sprintf("plain is %d byte(s)", len(c.a)),
			fmt.Sprintf("shrunk is %d byte(s)", len(c.b)),
			fmt.Sprintf("first differ at byte %d", c.at),
		} {
			if !strings.Contains(rep, want) {
				t.Errorf("%s: the report omits %q:\n%s", c.name, want, rep)
			}
		}
		if strings.Contains(rep, "identical") {
			t.Errorf("%s: the report calls two differing strings identical:\n%s", c.name, rep)
		}
	}
}

// AND IT CANNOT FIRE THE OTHER WAY. A report that named a difference between
// equal strings would read as a diagnosis and send a reader hunting for a
// change that never happened, so the equal case is an arm and not a comment.
func TestTheDifferenceReportSaysIdenticalWhenNothingMoved(t *testing.T) {
	for _, s := range []string{"", "one line\n", strings.Repeat("x", 4096)} {
		if got := firstDifference(s, s); got != -1 {
			t.Errorf("firstDifference says byte %d for two equal strings of %d byte(s), want -1", got, len(s))
		}
		rep := diffReport("plain", "shrunk", s, s)
		if !strings.Contains(rep, "identical") {
			t.Errorf("the report of two equal strings (%d bytes) does not say identical:\n%s", len(s), rep)
		}
		if strings.Contains(rep, "first differ") {
			t.Errorf("the report of two equal strings claims a difference:\n%s", rep)
		}
	}
}

// THE WINDOW IS BOUNDED AND CENTRED ON THE DIFFERENCE, not merely a slice.
//
// WHAT THIS REPLACES AND WHY (rook, coop rumor/2372). The arm here asked only
// that the result be A SUBSTRING of its input, and rook's mutants showed what
// that permits: a window returning the WHOLE string survived, and so did one
// returning ONLY WHAT FOLLOWS the difference. Both read as a diagnosis and
// neither is one -- the first quotes an entire stdout into a test log and makes
// the reader hunt for the byte, the second hides the text BEFORE the difference,
// which is the half saying what the two sides had in common. A substring test
// cannot tell either from a centred window. Measured again here before the fix:
// both still passed the old arm on matrix (quill, coop rumor/2382).
//
// THE ALPHABET IS THE INSTRUMENT: every byte of s is distinct, so a position is
// asserted by CONTENT rather than by recomputing the bounds the function itself
// computes. An arm that restates the implementation agrees with a wrong one.
func TestTheWindowIsBoundedAndCentredOnTheDifference(t *testing.T) {
	const s = "abcdefghijklmnopqrstuvwxyz"
	for _, c := range []struct {
		name   string
		at     int
		radius int
	}{
		{"mid-string, both edges inside", 13, 5},
		{"at the front, the low edge clamps", 0, 5},
		{"at the back, the high edge clamps", 25, 5},
		{"a radius wider than the string", 13, 40},
		{"one byte of context", 13, 1},
	} {
		got := window(s, c.at, c.radius)
		if !strings.Contains(s, got) {
			t.Errorf("%s: window = %q, not a slice of the string", c.name, got)
			continue
		}
		// BOUNDED: a window is a window. The whole-string survivor dies here
		// whenever the string is longer than the radius allows.
		if len(got) > 2*c.radius {
			t.Errorf("%s: window is %d byte(s) for radius %d, so it is not bounded by its radius: %q",
				c.name, len(got), c.radius, got)
		}
		if c.radius == 0 {
			continue
		}
		// CONTAINS THE DIFFERING BYTE: a window that does not show the byte it
		// was asked about explains nothing.
		if !strings.ContainsRune(got, rune(s[c.at])) {
			t.Errorf("%s: window %q does not contain s[%d] = %q, the byte it exists to show",
				c.name, got, c.at, string(s[c.at]))
		}
		// REACHES BACK: when the string holds radius bytes before `at`, the
		// window STARTS at that byte. This is the property the only-what-follows
		// survivor fails, and it is why this is "centred" and not "near".
		if lo := c.at - c.radius; lo >= 0 {
			if want := s[lo]; got[0] != want {
				t.Errorf("%s: window starts at %q, want %q: it does not reach back the full radius, so the text BEFORE the difference is missing",
					c.name, string(got[0]), string(want))
			}
		} else if got[0] != s[0] {
			// AND WHEN THE LOW EDGE CLAMPS, IT CLAMPS TO THE STRING'S START.
			// rook's R1 (coop rumor/2420) lived exactly here: with the reach-back
			// assertion conditional on lo >= 0, a window that clamped to `at`
			// instead of 0 dropped every byte before the difference on the
			// radius-40 row and every arm in this file stayed green -- the loss
			// this head exists to stop, surviving the arm written to stop it.
			t.Errorf("%s: the low edge clamped and the window starts at %q, want %q: a clamped window still reaches the string's start",
				c.name, string(got[0]), string(s[0]))
		}
		// REACHES FORWARD, the same property on the other side, so a window
		// trimmed to its left half cannot pass either.
		if hi := c.at + c.radius; hi <= len(s) {
			if want := s[hi-1]; got[len(got)-1] != want {
				t.Errorf("%s: window ends at %q, want %q: it does not reach forward the full radius",
					c.name, string(got[len(got)-1]), string(want))
			}
		} else if got[len(got)-1] != s[len(s)-1] {
			// THE SAME ON THE HIGH EDGE, rook's R2: a window whose high clamp
			// stopped at at+1 died only in the report arm, two tests away from
			// the property it broke.
			t.Errorf("%s: the high edge clamped and the window ends at %q, want %q: a clamped window still reaches the string's end",
				c.name, string(got[len(got)-1]), string(s[len(s)-1]))
		}
	}
}

// A ZERO RADIUS SHOWS NOTHING AND MUST NOT PANIC, its own arm because every
// property above is conditional on radius > 0, and a conditional arm that never
// runs its condition is the vacuity this file already paid for once.
func TestTheWindowSurvivesAZeroRadiusAndTheStringsEdges(t *testing.T) {
	const s = "0123456789"
	for _, c := range []struct{ at, radius int }{{0, 0}, {5, 0}, {10, 3}, {0, 40}, {9, 40}} {
		got := window(s, c.at, c.radius)
		if !strings.Contains(s, got) {
			t.Errorf("window(%q, %d, %d) = %q, which is not a slice of the string", s, c.at, c.radius, got)
		}
		if c.radius == 0 && got != "" {
			t.Errorf("window(%q, %d, 0) = %q, want empty: a zero radius shows no context", s, c.at, got)
		}
	}
}

// AND THE REPORT ITSELF SHOWS THE BYTE, the property a reader actually depends
// on: the windows above are useful only if diffReport puts them where the
// difference is. Asserted on the report's TEXT, so a correct helper wired up
// wrongly still fails.
func TestTheReportsWindowsShowTheDifferingByte(t *testing.T) {
	a := strings.Repeat("x", 200) + "LEFT" + strings.Repeat("y", 200)
	b := strings.Repeat("x", 200) + "RIGHT" + strings.Repeat("y", 200)
	rep := diffReport("plain", "shrunk", a, b)
	if !strings.Contains(rep, "first differ at byte 200") {
		t.Fatalf("the report does not name byte 200:\n%s", rep)
	}
	for _, want := range []string{"LEFT", "RIGHT"} {
		if !strings.Contains(rep, want) {
			t.Errorf("the report omits %q, so its window does not reach the difference it named:\n%s", want, rep)
		}
	}
}

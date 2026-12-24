package run_test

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

// THE WINDOW STAYS INSIDE THE STRING, at either edge, because a diagnosis that
// panics while explaining a failure replaces the finding with its own.
func TestTheWindowClampsToTheString(t *testing.T) {
	s := "0123456789"
	for _, c := range []struct{ at, radius int }{{0, 40}, {9, 40}, {5, 0}, {10, 3}} {
		got := window(s, c.at, c.radius)
		if !strings.Contains(s, got) {
			t.Errorf("window(%q, %d, %d) = %q, which is not a slice of the string", s, c.at, c.radius, got)
		}
	}
}

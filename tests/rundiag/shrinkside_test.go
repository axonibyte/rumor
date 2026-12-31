package rundiag_test

import (
	"strings"
	"testing"
)

// shrinkSide says which of two runs of one seed printed a shrink stanza, for
// rumor#188. In the one decoded red (sll-driver-01, 259c9f0, byte 844) the
// PLAIN run was the odd one: eight runs of seed 7 since all print the stanza,
// and that run printed none, because shrinkFound writes the stanza only when
// the shrink reaches a verified final trace and the run's exit stays 3 when it
// does not -- a finding outranks a shrink that errored. The error went to that
// run's stderr, which the arm never printed. So a red must say WHICH side lost
// its stanza, and print THAT side's stderr, or the cause is thrown away again.
func shrinkSide(plain, shrunk string) string {
	has := func(s string) bool {
		for _, l := range strings.Split(s, "\n") {
			if strings.HasPrefix(l, "shrink: ") {
				return true
			}
		}
		return false
	}
	p, s := has(plain), has(shrunk)
	switch {
	case p && s:
		return "both runs printed a shrink stanza, so the shrinks disagreed in what they reported"
	case !p && s:
		return "the PLAIN run printed NO shrink stanza and the shrunk run did: the plain run's shrink did not reach a verified trace -- its reason is in the PLAIN stderr below"
	case p && !s:
		return "the SHRUNK run printed NO shrink stanza and the plain run did: the shrunk run's shrink did not reach a verified trace -- its reason is in the SHRUNK stderr below"
	}
	return "NEITHER run printed a shrink stanza, so neither shrink reached a verified trace"
}

// THE SIDE IS NAMED FOR ALL FOUR CASES, and the one that matters most -- the
// plain run lost its stanza, the decoded red -- points at the PLAIN stderr. A
// helper that named the shrunk side for every difference would read as a
// diagnosis and send the reader to the stderr that does not hold the cause.
func TestTheShrinkSideNamesWhichRunLostItsStanza(t *testing.T) {
	with := "run: toy -- seed 7\nshrink: NOT REDUCED -- 12 step(s) is the shortest\ntrace: ...\n"
	without := "run: toy -- seed 7\ntrace: ...\n"
	// A LINE MERELY MENTIONING "shrink:" MID-LINE IS NOT A STANZA, so the test
	// is "a line that STARTS with it", the way the renderer writes them.
	mention := "run: toy -- seed 7, see shrink: below\n"
	for _, c := range []struct {
		name          string
		plain, shrunk string
		want          string
	}{
		{"the plain run lost it (the decoded red)", without, with, "PLAIN stderr"},
		{"the shrunk run lost it", with, without, "SHRUNK stderr"},
		{"both have one", with, with, "both runs printed"},
		{"neither has one", without, without, "NEITHER run"},
		{"a mid-line mention is not a stanza", mention, with, "PLAIN stderr"},
	} {
		if got := shrinkSide(c.plain, c.shrunk); !strings.Contains(got, c.want) {
			t.Errorf("%s: %q does not say %q", c.name, got, c.want)
		}
	}
}

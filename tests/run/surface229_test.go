package run_test

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/concurrency"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// #229's POSITIVE CONTROL, READ THROUGH THE SURFACE IT WAS FIXED BY. The two
// captured pairs in tests/run/fixtures/229 are the renders D1 compared and
// found different; route (2) moved each try's line off the compared surface
// and beside it, so those same tries must now give ONE surface per pair, and
// the difference must still be there, beside it, rather than lost.
//
// THE VERDICTS ARE PARSED FROM THE CAPTURED BYTES AND NOT RETYPED, so the
// control is the carrier itself: a hand-built verdict could agree with the new
// surface while differing from what #229 actually was. The parse is then held
// to the bytes it came from -- the surface plus the tries beside it must give
// back every captured line, in order -- so a parse that dropped or invented a
// field fails there, before the pair is compared at all.
//
// WHAT THIS DOES NOT PROVE: that no other line of a future surface varies
// between two runs of one seed. It holds the one difference #229 observed;
// TestTwoRunsOfOneSeedRenderIdentically is the live arm, and the fixtures stay
// HISTORICAL (see their README). If the render's WORDING changes, the
// faithfulness check below fails first, and the thing to revisit is this
// parse, never the fixtures.

var (
	captureHeader = regexp.MustCompile(`^concurrency: (\S+) -- setup (.+); fan-out of (\d+), issued (.+)$`)
	captureTry    = regexp.MustCompile(`^concurrency:   try (\d+) -- (.+); room for (\d+) of (\d+) ` +
		`request\(s\), (\d+) accepted over (\d+) held, the system holds (\d+) against a limit of (\d+)$`)
)

// verdictFromCapture rebuilds the verdict a captured render was printed from.
// The NOT CONTENDED and FOUND lines are DERIVED by the render from the try's
// numbers, so they are skipped here and come back through the faithfulness
// check; any other line is refused, so a capture the parse does not understand
// cannot be silently thinned into one it does.
func verdictFromCapture(lines []string) (concurrency.Verdict, error) {
	var v concurrency.Verdict
	if len(lines) == 0 {
		return v, fmt.Errorf("an empty capture")
	}
	h := captureHeader.FindStringSubmatch(lines[0])
	if h == nil {
		return v, fmt.Errorf("line 1 is not a verdict header: %q", lines[0])
	}
	v.Subject = h[1]
	v.Setup = strings.Split(h[2], ", ")
	width, _ := strconv.Atoi(h[3])
	for _, s := range strings.Split(h[4], " then ") {
		n, err := strconv.Atoi(s)
		if err != nil {
			return v, fmt.Errorf("the header's issue order %q: %v", h[4], err)
		}
		v.Plan.Issue = append(v.Plan.Issue, n)
	}
	if len(v.Plan.Issue) != width {
		return v, fmt.Errorf("the header says a fan-out of %d and issues %d", width, len(v.Plan.Issue))
	}
	for i, l := range lines[1:] {
		if strings.HasPrefix(l, renderPrefix+"     NOT CONTENDED -- ") ||
			strings.HasPrefix(l, renderPrefix+"   FOUND ") {
			continue
		}
		m := captureTry.FindStringSubmatch(l)
		if m == nil {
			return v, fmt.Errorf("line %d is neither a try nor a line the render derives: %q", i+2, l)
		}
		n := make([]int, len(m))
		for k := 3; k < len(m); k++ {
			n[k], _ = strconv.Atoi(m[k])
		}
		// THE CHOICES STAY ONE STRING. The render joins them with spaces and a
		// value such as `visible_to=[admin member guest]` carries spaces of
		// its own, so splitting would guess; one element joins back to exactly
		// the bytes it came from.
		v.Tries = append(v.Tries, concurrency.Try{
			Choices: []string{m[2]},
			Contention: concurrency.Contention{
				Action: v.Subject, Width: n[4], Accepted: n[5], Before: n[6], Observed: n[7], Limit: n[8],
			},
		})
		if got := v.Tries[len(v.Tries)-1].Contention.Room(); got != n[3] {
			return v, fmt.Errorf("line %d prints room for %d and its limit and holding give %d", i+2, n[3], got)
		}
	}
	return v, nil
}

func linesOf(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

func TestBothPairsOf229RenderOneSurfaceAndKeepTheirDifferenceBesideIt(t *testing.T) {
	for _, pair := range []string{"5b34db0-iter614", "845e4bc-iter51"} {
		var surfaces, details [2][]string
		for k, side := range []string{"-first.txt", "-second.txt"} {
			captured := readCapture(t, pair+side)
			v, err := verdictFromCapture(captured)
			if err != nil {
				t.Fatalf("%s%s: %v", pair, side, err)
			}
			surfaces[k], details[k] = linesOf(v.Render()), linesOf(v.Detail())

			// FAITHFUL TO THE BYTES: the header and the verdict are the
			// surface, every line between them is beside it, and together
			// they are the capture -- nothing reworded, dropped or added by
			// the split.
			last := len(captured) - 1
			want := []string{captured[0], captured[last]}
			if fmt.Sprint(surfaces[k]) != fmt.Sprint(want) {
				t.Errorf("%s%s: the surface is\n  %q\nwant the capture's header and its FOUND line\n  %q",
					pair, side, surfaces[k], want)
			}
			if fmt.Sprint(details[k]) != fmt.Sprint(captured[1:last]) {
				t.Errorf("%s%s: the tries beside the surface are\n  %q\nwant the capture's own try lines\n  %q",
					pair, side, details[k], captured[1:last])
			}
		}
		if fmt.Sprint(surfaces[0]) != fmt.Sprint(surfaces[1]) {
			t.Errorf("%s: the pair #229 caught still renders two surfaces, so D1 would still "+
				"compare a try count:\n  %q\n  %q", pair, surfaces[0], surfaces[1])
		}
		// AND THE DIFFERENCE IS STILL THERE, BESIDE IT. An equal surface over
		// equal details would mean the parse lost the one fact #229 is about,
		// and the arm above would pass for the wrong reason.
		if fmt.Sprint(details[0]) == fmt.Sprint(details[1]) {
			t.Errorf("%s: the tries beside the surface are identical, so the try the race "+
				"missed at was lost rather than moved:\n  %q", pair, details[0])
		}
		proof.Logf(t, "PROOF %s: one surface of %d line(s), tries beside it %d against %d",
			pair, len(surfaces[0]), len(details[0]), len(details[1]))
	}
}

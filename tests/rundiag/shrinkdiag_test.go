package rundiag_test

import (
	"fmt"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/pair"
)

// shrinkOutcome is the shrink arm's verdict before it reads the reduction, once
// internal/pair has ruled out a box without a pair: a failure when the run did
// not end on the toy's bug, with the bound's site and cause leading, or "".
// A BOUND HIT WHILE THE PROBE SAID DRIVABLE IS THIS FAILURE, never a skip
// (fable, coop r11/78): load against a bound is the real cause.
func shrinkOutcome(out, errb string, code int) string {
	if code != 3 {
		return fmt.Sprintf("seed 40: exit %d, want 3 (the toy's bug)%s", code, diagnosis(out+"\n"+errb))
	}
	return ""
}

// THE RECORDED FAILURES, verbatim, are the corpus these cells feed the arm's
// verdict -- the output a broken box actually produced, not a paraphrase of it.
// CI's are from run 774's job log (task 1240, 2026-11-16); the local ones from
// this jail on 2026-11-30 (coop r11/64, r11/77).
const (
	ciProbe    = `run:   browser -- SKIPPED, FOUND, NOT DRIVABLE: /usr/local/bin/chrome with /usr/local/bin/chromedriver on PATH (chrome with chromedriver on PATH) and the driver started and would not open a session: opening a session for "rumor-browser-probe": POST /session ran out of THE DRIVER'S OWN REQUEST BOUND of 30s while the flow's budget still had time: the driver stopped answering one call, which is this package's fault to report and not the step's: Post "http://127.0.0.1:54037/session": context deadline exceeded (Client.Timeout exceeded while awaiting headers), so no browser was driven. 1 action(s) declare a flow and THIS STAGE drove none; the walk drives them through the adapter`
	ciCause    = `run: could not shrink: shrinking seed 40: shrink: the candidate without delete_event, join_event: shrink: replaying the failure on the clean world: schedule: step 12: observing page_count (browser) after step 12 through the browser: opening a session for "member_2": POST /session ran out of THE DRIVER'S OWN REQUEST BOUND of 30s while the flow's budget still had time: the driver stopped answering one call, which is this package's fault to report and not the step's: Post "http://127.0.0.1:33949/session": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`
	localURL   = `run: could not shrink: shrinking seed 40: shrink: the 12-step candidate: shrink: replaying the failure on the clean world: schedule: step 12: observing page_count (browser) after step 12 through the browser: navigating to "/ui/events/e12": POST /session/95c70e7bf2d74fdb9947bac68be5993f/url ran out of THE DRIVER'S OWN REQUEST BOUND of 30s while the flow's budget still had time: the driver stopped answering one call, which is this package's fault to report and not the step's: Post "http://127.0.0.1:11319/session/95c70e7bf2d74fdb9947bac68be5993f/url": context deadline exceeded (Client.Timeout exceeded while awaiting headers)`
	localClock = `run: could not run: schedule: step 1: sealing the prefix at 0: the project declares a clock the engine drives through the adapter, and setting it to 0ns did not answer: the adapter did not answer the clock request 2 within 1m0s: the exchange is unfinished, so this session cannot be used again`
	drivable   = `run:   browser -- browser /usr/local/bin/chrome with /usr/local/bin/chromedriver on PATH (chrome with chromedriver on PATH), headless when driven: the pair is COMPLETE and WAS PROBED on this run`
)

// A BOUND HIT WHILE THE PROBE SAID DRIVABLE IS NOT A SKIP: internal/pair reads
// none of the three recorded bound hits as a missing pair -- not even the CI
// cause line, whose text names the probe's words -- and the adapter's exit 2
// fails with its site and cause.
func TestABoundHitUnderADrivableProbeIsNeverASkip(t *testing.T) {
	for _, errb := range []string{localURL, ciCause, localClock} {
		if why := pair.FromRun(drivable, errb); why != "" {
			t.Fatalf("a bound hit under a DRIVABLE probe is read as a missing pair (%q): %s", why, errb)
		}
	}
	fail := shrinkOutcome(drivable, localClock, 2)
	if !strings.Contains(fail, "exit 2") ||
		!strings.Contains(fail, "A BOUND HIT UNDER LOAD: the adapter's clock request ran past its 1m0s bound") ||
		!strings.Contains(fail, "CAUSE: "+localClock) {
		t.Fatalf("the adapter's clock bound, exit 2: %q", fail)
	}
	if fail := shrinkOutcome(drivable, ciCause, 3); fail != "" {
		t.Fatalf("a run that ended on the toy's bug fails before its reduction is read: %q", fail)
	}
}

// THE MESSAGE NAMES EACH RECORDED SITE, so a reader sees a bound under load and
// not "flaky". Each want is written out by hand rather than derived from the
// regexps that produce it.
func TestEachRecordedFailureNamesItsBound(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{ciCause, "A BOUND HIT UNDER LOAD: POST /session ran out of THE DRIVER'S OWN REQUEST BOUND of 30s"},
		{localURL, "A BOUND HIT UNDER LOAD: POST /session/{id}/url ran out of THE DRIVER'S OWN REQUEST BOUND of 30s"},
		{localClock, "A BOUND HIT UNDER LOAD: the adapter's clock request ran past its 1m0s bound"},
	} {
		got := diagnosis(drivable + "\n" + c.text)
		if !strings.Contains(got, " -- "+c.want) || !strings.Contains(got, "\nCAUSE: "+c.text) {
			t.Errorf("diagnosis is %q, want the site %q and the cause line", got, c.want)
		}
	}
	if got := diagnosis(drivable + "\nshrink: REDUCED 16 step(s) to 9"); got != "" {
		t.Errorf("a run naming no bound and no cause is diagnosed as %q", got)
	}
}

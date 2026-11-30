package run_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// holdsThePairEnv is set by ci.yml on the runner that carries the browser pair
// (forge-01's ci jail: /usr/local/bin/chrome with /usr/local/bin/chromedriver).
// There a NOT DRIVABLE probe is the box failing -- orphans, swap -- and must be
// red, never a skip (fable, coop r11/78: "on the runner that holds the pair it
// must never fire, which is the check that keeps the narrowing from hiding").
const holdsThePairEnv = "RUMOR_TEST_RUNNER_HOLDS_THE_PAIR"

// theProbeSaysNotDrivable is the product's own skip line (cmd/rumor/browser.go),
// matched on its whole head so a fault that merely MENTIONS drivability cannot
// trigger the skip.
var theProbeSaysNotDrivable = regexp.MustCompile(`(?m)^run:\s+\S+ -- SKIPPED, FOUND, NOT DRIVABLE: .*$`)

// theCause is the line the product prints when the run or its shrink could not
// finish -- the cause the old message left in stderr.
var theCause = regexp.MustCompile(`(?m)^run: could not (?:shrink|run): .*$`)

// The two bounds every recorded failure hit (coop r11/77). A driver request
// names its method and path and THE bound; the adapter names its request kind
// and the bound's length.
var (
	driverBound  = regexp.MustCompile(`(POST|GET|DELETE) (/\S*) ran out of (THE [A-Z' ]+?) of (\S+?) `)
	adapterBound = regexp.MustCompile(`the adapter did not answer the (\w+) request \d+ within (\S+?):`)
	aSessionID   = regexp.MustCompile(`/session/[0-9a-f]{16,}`)
)

// boundSite names where a bound was hit, in words a reader recognises as a
// bound under load rather than as flakiness, or "" when the text names none.
func boundSite(text string) string {
	if m := driverBound.FindStringSubmatch(text); m != nil {
		path := aSessionID.ReplaceAllString(m[2], "/session/{id}")
		return fmt.Sprintf("A BOUND HIT UNDER LOAD: %s %s ran out of %s of %s", m[1], path, m[3], m[4])
	}
	if m := adapterBound.FindStringSubmatch(text); m != nil {
		return fmt.Sprintf("A BOUND HIT UNDER LOAD: the adapter's %s request ran past its %s bound", m[1], m[2])
	}
	return ""
}

// diagnosis is what leads a failure message: the bound's site and the cause
// line, each when the run printed one.
func diagnosis(text string) string {
	var b strings.Builder
	if site := boundSite(text); site != "" {
		b.WriteString(" -- " + site)
	}
	if c := theCause.FindString(text); c != "" {
		b.WriteString("\nCAUSE: " + c)
	}
	return b.String()
}

// shrinkOutcome decides the shrink arm's verdict before it reads the reduction:
// a skip reason when the probe says the box cannot drive its pair, a failure
// when the run did not end on the toy's bug, or neither.
//
// THE SKIP COVERS EXACTLY THE PROBE'S NOT DRIVABLE, and no wider: a bound hit
// while the probe said DRIVABLE falls through to a failure with its site named.
// On a runner declaring holdsThePairEnv the same probe line is a failure.
func shrinkOutcome(out, errb string, code int, holdsThePair bool) (skip, fail string) {
	if probe := theProbeSaysNotDrivable.FindString(errb); probe != "" {
		if holdsThePair {
			return "", fmt.Sprintf("this runner declares it holds the pair (%s), and the probe says it "+
				"cannot drive it -- a box fault (orphans, swap), never a skip here:\n%s", holdsThePairEnv, probe)
		}
		return fmt.Sprintf("SKIPPED BY THE PROBE: this box cannot drive its pair, so the shrink could not "+
			"replay through it -- a missing precondition, not a failed claim:\n%s", probe), ""
	}
	// skipWithoutAPair's verdicts, the skip this arm always had: unchanged off
	// the pair's runner, and a failure on it, for the probe's reason above.
	for _, miss := range noPairVerdicts {
		if strings.Contains(out, miss) || strings.Contains(errb, miss) {
			if holdsThePair {
				return "", fmt.Sprintf("this runner declares it holds the pair (%s), and the run says %q -- "+
					"never a skip here", holdsThePairEnv, miss)
			}
			return "this box has no drivable browser: " + miss, ""
		}
	}
	if code != 3 {
		return "", fmt.Sprintf("seed 40: exit %d, want 3 (the toy's bug)%s", code, diagnosis(out+"\n"+errb))
	}
	return "", ""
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

// THE SKIP FIRES ON THE PROBE'S NOT DRIVABLE, AND ONLY OFF THE RUNNER THAT
// HOLDS THE PAIR -- both halves of fable's r11/78, asserted from both sides:
// CI's run 774 skips here and fails there, and the skip's precedence over the
// cause line in the same stderr is what that run needs.
func TestTheShrinkArmSkipsOnTheProbeAndNeverOnThePairsRunner(t *testing.T) {
	errb := ciProbe + "\n" + ciCause + "\n"
	skip, fail := shrinkOutcome(drivable, errb, 3, false)
	if fail != "" || !strings.HasPrefix(skip, "SKIPPED BY THE PROBE") || !strings.Contains(skip, ciProbe) {
		t.Fatalf("run 774 off the pair's runner: skip %q, fail %q; want a skip carrying the probe's reason", skip, fail)
	}
	skip, fail = shrinkOutcome(drivable, errb, 3, true)
	if skip != "" || !strings.Contains(fail, holdsThePairEnv) || !strings.Contains(fail, ciProbe) {
		t.Fatalf("run 774 ON the pair's runner: skip %q, fail %q; want a failure naming %s and the probe",
			skip, fail, holdsThePairEnv)
	}
	// AND THE OLD HELPER'S VERDICTS, each written out here rather than read
	// from noPairVerdicts: a driver that never starts prints "no browser for
	// this run" beside the probe, and that skipped on the runner too.
	for _, said := range []string{"run: no browser for this run: x", "run: browser -- SKIPPED, no drivable browser: x"} {
		if skip, fail := shrinkOutcome(drivable, said, 3, false); fail != "" || skip == "" {
			t.Errorf("%q off the runner: skip %q, fail %q; want the skip it always had", said, skip, fail)
		}
		if skip, fail := shrinkOutcome(drivable, said, 3, true); skip != "" || !strings.Contains(fail, holdsThePairEnv) {
			t.Errorf("%q ON the runner: skip %q, fail %q; want a failure", said, skip, fail)
		}
	}
}

// A BOUND HIT WHILE THE PROBE SAID DRIVABLE IS NOT A SKIP, and a mention of the
// words inside a cause line is not the probe: the skip covers the one case.
func TestABoundHitUnderADrivableProbeIsNeverASkip(t *testing.T) {
	for _, errb := range []string{localURL, ciCause, "run: could not shrink: x: SKIPPED, FOUND, NOT DRIVABLE: y"} {
		if skip, _ := shrinkOutcome(drivable, errb, 3, false); skip != "" {
			t.Fatalf("skipped on %q: %s", errb, skip)
		}
	}
	skip, fail := shrinkOutcome(drivable, localClock, 2, false)
	if skip != "" || !strings.Contains(fail, "exit 2") ||
		!strings.Contains(fail, "A BOUND HIT UNDER LOAD: the adapter's clock request ran past its 1m0s bound") ||
		!strings.Contains(fail, "CAUSE: "+localClock) {
		t.Fatalf("the adapter's clock bound, exit 2: skip %q, fail %q", skip, fail)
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

// THE RUNNER'S DECLARATION AND THIS PACKAGE'S NAME FOR IT ARE ONE STRING, and
// a rename on either side would turn the guard off with nothing going red: the
// skip would then be free to fire on the pair's runner, which is the hiding
// r11/78 forbids. So ci.yml must export exactly this name, once.
func TestThePairsRunnerDeclaresItInTheWorkflow(t *testing.T) {
	raw, err := os.ReadFile("../../.forgejo/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	want := "export " + holdsThePairEnv + "=1\n"
	if n := strings.Count(string(raw), want); n != 1 {
		t.Fatalf("ci.yml exports %q %d time(s), want once: without it the shrink arm's skip can "+
			"fire on the runner that holds the pair", strings.TrimSpace(want), n)
	}
}

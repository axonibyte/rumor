package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	// webdriver, not browser: this file already calls the browser it found
	// `browser`, and a package name shadowed by a local string is how a reader
	// ends up thinking the scan's result is the driver.
	webdriver "forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/stage"
)

// browserPair is a browser and the driver binary that speaks W3C WebDriver to
// it. BOTH halves are needed and neither is sufficient.
//
// WHY PAIRS AND NOT NAMES (fable, coop r9/73, on the measurement at r9/71):
// R9.1b drives a browser over W3C WebDriver, which is spoken by a DRIVER
// process and not by the browser itself. The six names this scan grew with are
// two protocol families -- chromium's kin answer chromedriver, firefox answers
// geckodriver -- so a list of browsers cannot say whether any of them is
// drivable. Measured: firefox 158's own `--help` says its
// `--remote-debugging-port` serves WebDriver BiDi and it has no CDP, and the
// jail holding it has neither geckodriver nor chromedriver, while forge-01's ci
// jail holds chromium 156 AND chromedriver from the same package.
//
// A BROWSER WITHOUT ITS DRIVER IS FOUND, NOT DRIVABLE, and that is rook's point
// at coop r9/72: it must never read as a met precondition. The old scan would
// have selected firefox here -- position four of six, the first name present --
// and handed a later head a browser nothing in this tree can speak to.
type browserPair struct{ browser, driver string }

// browserPairs are the pairs a driver is looked for under, in order.
//
// NAMED AND NOT GUESSED: a stage that searched for "a browser" could not tell a
// reader what it failed to find, and the skip below has to name it or the
// operator cannot act on it.
var browserPairs = []browserPair{
	{"chrome", "chromedriver"},
	{"chromium", "chromedriver"},
	{"chromium-browser", "chromedriver"},
	{"firefox", "geckodriver"},
	{"google-chrome", "chromedriver"},
	{"headless_shell", "chromedriver"},
}

// browserDriverEnv names a BROWSER outright, for a box that holds one under
// another name and for the arms, which must drive every path without one.
const browserDriverEnv = "RUMOR_BROWSER"

// webDriverEnv names the DRIVER outright, and it exists because the pair's
// other half cannot be guessed from an arbitrary path: `RUMOR_BROWSER` may name
// a build under any filename, and a driver inferred from one would be a guess
// presented as a resolution. Where the named browser's BASENAME is a pair this
// build knows, its driver is taken from the table and the `how` says so.
const webDriverEnv = "RUMOR_WEBDRIVER"

// driverFor is the driver a named browser pairs with, by BASENAME, and whether
// this build knows one. A path is matched on its last element so
// `/usr/local/bin/chromium` pairs as `chromium` does.
func driverFor(browser string) (string, bool) {
	base := filepath.Base(browser)
	for _, p := range browserPairs {
		if p.browser == base {
			return p.driver, true
		}
	}
	return "", false
}

// pairNames is the pairs as a reader needs them in a refusal: both halves of
// each, so the operator is told what to install and not merely what is absent.
func pairNames() []string {
	out := make([]string, 0, len(browserPairs))
	for _, p := range browserPairs {
		out = append(out, p.browser+"+"+p.driver)
	}
	return out
}

// browserDriver resolves a browser AND its driver and says HOW the pair was
// looked for, because the how is what an operator needs when the answer is
// "none" -- and WHICH HALF is missing is what they need when the answer is
// "found, not drivable" (fable, coop r9/73).
//
// A FOUND-BUT-UNDRIVABLE BROWSER DOES NOT STOP THE SCAN, and the reason is a
// box this room holds: a jail with firefox and no geckodriver beside a chromium
// with its chromedriver should run on chromium, not refuse because an earlier
// name matched. So the scan takes the FIRST COMPLETE PAIR, and every incomplete
// one it passed is NAMED in the verdict -- an operator one package away from a
// drivable box is told which package.
func browserDriver() (browser, driver, how string) {
	if named := os.Getenv(browserDriverEnv); named != "" {
		// A NAMED COMMAND IS STILL CHECKED. Trusting the variable would turn a
		// typo into "the browser is present" and move the refusal to a later
		// head, where it would read as the stage failing.
		foundBrowser, err := exec.LookPath(named)
		if err != nil {
			return "", "", fmt.Sprintf("%s names %q, which is not executable here", browserDriverEnv, named)
		}
		wantDriver := os.Getenv(webDriverEnv)
		fromTable := false
		if wantDriver == "" {
			paired, known := driverFor(named)
			if !known {
				return "", "", fmt.Sprintf("%s names %q, which is executable, and %s is unset: "+
					"this build pairs %s, and %q is none of them, so its driver cannot be inferred -- "+
					"FOUND, NOT DRIVABLE", browserDriverEnv, named, webDriverEnv,
					strings.Join(pairNames(), ", "), filepath.Base(named))
			}
			wantDriver, fromTable = paired, true
		}
		foundDriver, derr := exec.LookPath(wantDriver)
		if derr != nil {
			return "", "", fmt.Sprintf("%s names %q, which is executable, and its driver %q is NOT on PATH "+
				"-- FOUND, NOT DRIVABLE: W3C WebDriver is spoken by the driver and not by the browser",
				browserDriverEnv, named, wantDriver)
		}
		if fromTable {
			return foundBrowser, foundDriver, fmt.Sprintf("%s=%s with its paired driver %s on PATH",
				browserDriverEnv, named, wantDriver)
		}
		return foundBrowser, foundDriver, fmt.Sprintf("%s=%s and %s=%s", browserDriverEnv, named, webDriverEnv, wantDriver)
	}
	var undrivable []string
	for _, p := range browserPairs {
		foundBrowser, err := exec.LookPath(p.browser)
		if err != nil {
			continue
		}
		foundDriver, derr := exec.LookPath(p.driver)
		if derr != nil {
			undrivable = append(undrivable, fmt.Sprintf("%s without %s", p.browser, p.driver))
			continue
		}
		return foundBrowser, foundDriver, fmt.Sprintf("%s with %s on PATH", p.browser, p.driver)
	}
	if len(undrivable) > 0 {
		return "", "", fmt.Sprintf("FOUND, NOT DRIVABLE: %s on PATH, so no pair is complete; "+
			"this build pairs %s, and %s is unset", strings.Join(undrivable, " and "),
			strings.Join(pairNames(), ", "), browserDriverEnv)
	}
	return "", "", fmt.Sprintf("no pair of %s on PATH, and %s unset",
		strings.Join(pairNames(), ", "), browserDriverEnv)
}

// flowsDeclared is how many actions carry a UI flow, which is what this stage
// exists to drive.
//
// IT COUNTS ACTIONS AND NOT STEPS: an action is what a walk selects, so the
// figure a reader compares against the run is the number of drivable actions.
func flowsDeclared(b bindings.Bindings) int {
	n := 0
	for _, a := range b.Actions {
		if len(a.Flow) > 0 {
			n++
		}
	}
	return n
}

// refusedTokens is the only way anything inside this stage could obtain an API
// session token, and it refuses every ask.
//
// THERE IS NO INTERFACE HERE, DELIBERATELY. An `apiTokens` interface stood here
// and nothing consumed it: the stage holds the concrete refuser, so the
// abstraction had exactly one implementation and no caller that varied. It was
// an unused unexported type, which `go build` and `go vet` accept and
// golangci-lint's `unused` does not -- so it passed every local suite and
// failed CI in the lint step, which is how 9884fad went red with its parent
// green (rook's sort at coop rumor/1863, the duration argument at /1866).
// Re-introduce an interface when a second implementation exists, not before.
//
// THIS IS DELIVERABLE 3's CONDUCT HALF (fable, coop r9/5, amending 120): the
// property is that the browser stage acquires no API session OVER ITS RUN,
// asserted after it has had the chance -- not at startup, which has no subject,
// because every stage builds its own bookkeeping and `Sessions` acquires at
// first use, so a map read before the stage acts is empty on a working build and
// a broken one alike (measured at r9/4).
//
// THE CAPABILITY IS DENIED IN THE PRODUCT, NOT ONLY IN AN ARM. Handing the stage
// a working Sessions and checking a counter in a test would leave the production
// path and the armed path different, which is the fake-wider-than-the-real trap
// docs/testing-methodology.md names. Handed this, any future code in this stage
// that asks for a token gets an error naming the rule IN A REAL RUN, and the arm
// reads that same refusal.
//
// THE DECLARATION HALF IS NOT HERE AND IS NOT MISSING. The other side of this
// rule -- that a project may not DECLARE a role holding a browser context which
// also reaches non-browser actions -- is refused by internal/validate's arm 5
// ("browser-stage actor(s) reaching a non-browser action"), driven in-tree by
// tests/validate/fixtures/5-browser-reaches-api, kept reachable by
// internal/bindings' own cell requiring such a role to PARSE, and accounted for
// in tests/validate's arm list. Four tiers, none of them here, and this pointer
// is what says which guard this stage rests on rather than a fifth assertion.
//
// 9884fad's MESSAGE SAYS THAT HALF "DOES NOT EXIST", AND IT IS WRONG. I searched
// for it through a `head -8` and arms_platform.go sorts last of validate's arms
// files, so the decisive line was in the tail I discarded; I then published the
// absence. Corrected at coop r9/7 and r9/8, and recorded here because the commit
// is pushed and its message cannot be.
//
// WHAT IT DOES NOT PROVE: a driver that opened its own `wire.Session` directly
// would bypass this seam entirely. This enforces the rule against the stage's
// own token source; it is not a proof that no API traffic can leave the stage,
// and the driver's head owes that separately.
// refusedTokens answers every ask with the rule and remembers it was asked.
type refusedTokens struct {
	asked []string
}

func (r *refusedTokens) Token(actor, ctxName string) (string, error) {
	r.asked = append(r.asked, actor+"/"+ctxName)
	return "", fmt.Errorf("the browser stage may not hold an API session, and %q asked for a %q "+
		"token: actors in this stage act through the browser and speak only through tells (issue 120)",
		actor, ctxName)
}

// conductRefusal is the verdict on the stage's own conduct once it has had the
// chance to ask.
//
// IT IS A FUNCTION SO THE DECISION HAS AN ARM. While the stage asks for nothing
// no run can reach the non-empty branch, so the refusal's words and its status
// would be armed by nothing if they lived inline -- the same reasoning as
// missingRunners in run.go. The arm drives this directly with a refuser that WAS
// asked, and separately drives the live stage to show it asks nothing.
func conductRefusal(r *refusedTokens) (string, bool) {
	if len(r.asked) == 0 {
		return "", false
	}
	return fmt.Sprintf("the browser stage asked for %d API session token(s) -- %s -- and a stage "+
		"whose actors act through the browser must hold none", len(r.asked), strings.Join(r.asked, ", ")), true
}

// browserStage is R9's `browser` stage, dispatched by `rumor run` under the one
// name (issue 120, deliverable 5).
//
// WHAT THIS STAGE DOES AND WHAT THE WALK DOES. It reports what it met -- a
// complete pair, one half of one, or none -- and under `--browser-check` it
// DRIVES ONE PAGE to turn "complete" into "drivable here", because presence on
// PATH is not a run. It prints in every case, since a stage that printed
// nothing would be indistinguishable from one that ran and found nothing.
//
// IT DOES NOT DRIVE THE PROJECT'S DECLARED FLOWS. fable ruled (coop r9/110)
// that the WALK drives those and the stage owns the browser's lifecycle, so
// this line is the PROBE's verdict and the summary's `through a real browser`
// count is the walk's. The two are separate drivers and the wording keeps them
// apart: this stage cannot see what the walk did, and saying otherwise would be
// a count of someone else's work.
//
// A MISSING DRIVER IS A SKIP AND NOT A REFUSAL, by issue 120's deliverable 5:
// the project is not wrong and the build is not broken, so exit 0 with the
// reason named. A refusal here would fail every run on every box without a
// browser, which today is this one.
func browserStage(ctx context.Context, b bindings.Bindings, opts runOpts, stdout, stderr io.Writer) int {
	// THE STAGE'S ONLY TOKEN SOURCE, AND IT REFUSES. Nothing below asks it for
	// anything; the point is that asking is impossible to do quietly.
	tokens := &refusedTokens{}
	browser, driver, how := browserDriver()
	flows := flowsDeclared(b)
	// "THIS STAGE DROVE NONE" AND NOT "NONE WAS DRIVEN", and H2 is why: the WALK
	// now drives a browser-context action's flow through the adapter, so a run
	// can print "1 step(s) through `flow`" in its summary and this line three
	// lines later. Measured on examples/toy under the `clicking` profile with
	// ZERO browser binaries on PATH -- both sentences true, one a count of the
	// stage's work and the other of the walk's, and a reader seeing "none was
	// driven" beside the summary reads a contradiction. A true sentence that
	// reads as "no flow was driven at all" is the silent-skip class wearing
	// honest words.
	if browser == "" {
		// THE SKIP NAMES WHICH HALF IS MISSING, which is the whole of the pair
		// ruling as a reader meets it: "no pair" and "a browser without its
		// driver" are different states and only the second tells an operator
		// they are one package away. `how` carries the distinction.
		_, _ = fmt.Fprintf(stdout, "run:   %s -- SKIPPED, no drivable browser: %s. %d action(s) declare a flow and THIS STAGE drove none; the walk drives them through the adapter\n",
			stage.Browser, how, flows)
		return conductVerdict(tokens, stderr)
	}
	// FOUND IS NOT DRIVABLE, AND SAYING SO COSTS NOTHING WHILE PROVING IT COSTS
	// A BROWSER. Head 1 called a pair on PATH drivable on presence alone, which
	// is wrong: a pair can be complete and still not run -- a browser short of a
	// shared library, a user with no writable HOME, a sandbox it cannot enter.
	// This head's first cut proved it by STARTING the pair on every run, and CI
	// measured what that costs: run 1109 died at the step's 1800s budget with no
	// test failing, where the same suite one commit earlier finished the whole
	// job in 21m17s. `tests/run` makes 55 `rumor run` invocations and ci.yml
	// names it the critical path.
	//
	// SO THE CLAIM IS NARROWED TO WHAT PRESENCE ACTUALLY SUPPORTS, and the proof
	// is available on request. The default line says the pair is COMPLETE and
	// does not say it runs; `--browser-check` starts it and reports what
	// happened. Driving a flow needs a browser anyway, so deliverable 2 gets
	// drivability as a side effect of real work rather than as a diagnostic.
	mode := "headless"
	if opts.headed {
		mode = "headed"
	}
	if !opts.browserCheck {
		_, _ = fmt.Fprintf(stdout, "run:   %s -- browser %s with %s on PATH (%s), %s when driven: the pair is COMPLETE and this stage has not driven it, so whether it RUNS here is UNKNOWN -- pass --browser-check to make it try. %d action(s) declare a flow and THIS STAGE drove none; the walk drives them through the adapter on this run -- pass --browser-check and it drives them through this pair instead, which the summary's `through a real browser` count reports\n",
			stage.Browser, browser, driver, how, mode, flows)
		return conductVerdict(tokens, stderr)
	}
	// THE PROBE'S OUTCOME GOES TO STDERR AND THE FACT OF IT TO STDOUT, which
	// is design.md:1813-1823's rule applied to a second stage rather than a new
	// rule: a reading that moves with the box must not reach the hashed stream,
	// because "a duration on the hashed stream moves a digest every run" and
	// putting one there "would make D1 unreachable for every run that ends on a
	// timeout". The concurrency stage's `HangMeasured()` already obeys it.
	//
	// plumb MEASURED THIS ONE (coop r9/260): one seed into two directories
	// differed in exactly this line and nowhere else -- NOT DRIVABLE under load,
	// DRIVABLE on a free box, the FOUND stanza and the snapshot line
	// byte-identical -- so D1 held for NO `--browser-check` run on a loaded box.
	// The first repair offered was an exclusion in the arm; that would have
	// weakened the only check that reads this stream to route around a line
	// which, by the rule above, does not belong in it (ibis r9/262, corrected
	// at r9/263).
	//
	// WHAT STAYS ON STDOUT IS BOX-DEPENDENT AND RUN-STABLE, which is the line
	// the criterion actually draws: D1 compares two attempts of ONE seed on ONE
	// box, so which browser is on PATH may differ between boxes and must not
	// differ between runs on one. A launch outcome differs between runs on one.
	//
	// AND IT IS NOT A SILENT DROP, which is the trap this stage has been rebuilt
	// twice to avoid: stdout says the probe RAN and where its answer is, so a
	// reader of the record alone is told there is something to go and read.
	_, _ = fmt.Fprintf(stdout, "run:   %s -- browser %s with %s on PATH (%s), %s when driven: the pair is COMPLETE and WAS PROBED on this run; the probe's outcome is a reading of THIS BOX, so it is on stderr where a line that moves between runs belongs. %d action(s) declare a flow and THIS STAGE drove none; the walk drives them through the adapter\n",
		stage.Browser, browser, driver, how, mode, flows)
	why, leaked := driveOnce(ctx, driver, browser, !opts.headed, probeBound)
	if why != "" {
		// STILL A SKIP, by issue 120's deliverable 5 and head 1's reason: a
		// pair that will not start is this BOX being short of something, and
		// the project's declarations are not wrong. The reason is named and
		// loud, which is the whole difference between this and a silent skip.
		_, _ = fmt.Fprintf(stderr, "run:   %s -- SKIPPED, FOUND, NOT DRIVABLE: %s with %s on PATH (%s) and %s, so no browser was driven. %d action(s) declare a flow and THIS STAGE drove none; the walk drives them through the adapter\n",
			stage.Browser, browser, driver, how, why, flows)
		return conductVerdict(tokens, stderr)
	}
	// A SESSION THAT WOULD NOT CLOSE IS SAID OUT LOUD AND NOT SWALLOWED. The
	// pair IS drivable -- it started and it took a session -- so this is not a
	// skip; but a delete the driver refused is a browser still running, and the
	// line that claimed a clean teardown would be the only place a reader could
	// have learned otherwise.
	closed := "one session opened and closed"
	if leaked != "" {
		closed = "one session opened, AND NOT CLOSED: " + leaked
	}
	_, _ = fmt.Fprintf(stderr, "run:   %s -- browser %s driven by %s (%s, %s): DRIVABLE, %s. %d action(s) declare a flow and THIS STAGE drove none; the walk drives declared flows through a pair of its OWN on a run given one -- this line is the probe's and the summary's `through a real browser` count is the walk's\n",
		stage.Browser, browser, driver, how, mode, closed, flows)
	return conductVerdict(tokens, stderr)
}

// runOpts carries the `rumor run` flags that belong to the RUN rather than to
// the project, which today is everything about how a browser is driven.
//
// A STRUCT RATHER THAN MORE POSITIONAL BOOLS: parseRunArgs already answered six
// values before these, and two adjacent bools handed through two call sites is
// a transposition a reader cannot see. Named fields make the same mistake
// impossible instead of merely detectable.
type runOpts struct {
	// headed draws the browser's window. Absent, it runs headless, which is
	// what every unattended run gets without asking.
	headed bool

	// browserCheck makes the stage actually START the pair it found and open a
	// session, which is the only way to tell FOUND from DRIVABLE -- and costs a
	// browser launch per run, so it is off unless asked for.
	browserCheck bool

	// snapshots is the directory a finding's page is written into, and
	// screenshots asks for a PNG beside the DOM there (issue 124's
	// deliverable 2, fable's ruling at coop r9/191). Both apply only where a
	// browser drove the step, which is a run with --browser-check.
	snapshots   string
	screenshots bool

	// diagnose is the directory --diagnose writes report.html and frames/
	// into, which must already exist, like --snapshots (R12 d4d).
	// diagnoseFull reports the walk as run; the shrunk default lands with
	// the shrink's final replay recorded, and until then --diagnose without
	// it is refused by name.
	diagnose     string
	diagnoseFull bool
	// diagnosePDF prints report.html to DIR/report.pdf beside it, with a
	// bookmark per finding, actor and position range, through the one CDP call
	// waived from r9/73 (R12 d5; fable, coop r12.5/10). It needs a chromium
	// browser and is refused by name before the walk on any other.
	diagnosePDF bool
}

// pdfRefusal answers why this run's browser cannot print the bookmarked PDF,
// or "" when it can (fable's condition 3, coop r12.5/10). It is decided at
// SETUP, before the walk, from the browser this run would drive: the one
// RUMOR_BROWSER names, judged by its name alone so the refusal is the same on
// a box that does not hold it; else the first complete pair the scan finds.
// When no pair is found it answers "" and the run's own browser verdict says
// why there is none.
func pdfRefusal() string {
	family := ""
	if named := os.Getenv(browserDriverEnv); named != "" {
		if drv := os.Getenv(webDriverEnv); drv != "" {
			family = filepath.Base(drv)
		} else if drv, known := driverFor(named); known {
			family = drv
		} else {
			return ""
		}
	} else if _, drv, _ := browserDriver(); drv != "" {
		family = filepath.Base(drv)
	}
	if family == "" || family == "chromedriver" {
		return ""
	}
	return fmt.Sprintf("--diagnose-format pdf needs a chromium browser and this run's is driven by %s: the "+
		"PDF's bookmarks print only through chromedriver's CDP passthrough, because the W3C Print command has "+
		"no outline parameter. Without the flag the run still writes report.html with its findings, frames "+
		"and timings -- only the bookmarked PDF is lost", family)
}

// ScreenshotsHelp is the --snapshot-screenshots line of the usage, and it names
// what the token check cannot see, as the ruling requires of the flag itself.
const ScreenshotsHelp = "--snapshot-screenshots also keeps a PNG of a finding's page, " +
	"withheld wherever the actor's token is on the page; " + webdriver.ScreenshotResidue

// probeBound is how long the stage gives the whole start-session-stop probe.
//
// IT IS THE STAGE'S OWN BOUND AND NOT THE RUN'S. internal/browser bounds its
// readiness wait, but a session open is a browser LAUNCH, and a browser that
// starts and then wedges would otherwise hold a run for as long as the run has.
const probeBound = 90 * time.Second

// probeActor is who the probe's one session belongs to.
//
// IT IS A FIXED NAME AND NOT AN ACTOR OF THE PROJECT, deliberately: the walk
// owns actor identity, and a session per real actor is deliverable 2's, driven
// from the walk. What this proves is that the PAIR runs, so one session under
// an obviously-synthetic name is the whole of the claim and the name says so.
const probeActor = "rumor-browser-probe"

// driveOnce starts the pair, opens one session, and puts both back. It answers
// why the pair could not be driven, and separately what would not close.
//
// TWO ANSWERS AND NOT ONE, because they are different verdicts: a pair that
// will not start is NOT DRIVABLE and a skip, while a pair that drove and then
// refused to give a session back IS drivable and also leaking. Folding the
// second into the first would report a working browser as a missing one.
//
// IT CLOSES WHAT IT OPENED EVEN WHEN IT FAILS, which is why the Close runs
// against a context of its own: the run's ctx may be the very thing that just
// expired, and a teardown on a dead context would leave a browser running with
// nothing left to stop it.
//
// THE BOUND IS A PARAMETER SO AN ARM CAN HOLD IT. Its only caller passes
// probeBound, and the value is not configurable from outside this file; what
// the parameter buys is a cell that drives a browser which comes up and then
// hangs, which at 90 seconds could not be a unit arm at all.
func driveOnce(ctx context.Context, driverPath, browserPath string, headless bool,
	bound time.Duration) (why, leaked string) {

	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	d, err := webdriver.Start(ctx, driverPath, browserPath, headless)
	if err != nil {
		return fmt.Sprintf("starting the driver failed: %v", err), ""
	}
	// NOT DEFERRED: the teardown's own answer is part of this function's, and a
	// deferred call cannot contribute to a named return without the reader
	// having to know that it does.
	stopAndReport := func() string {
		stop, stopCancel := context.WithTimeout(context.WithoutCancel(ctx), webdriver.StopGrace*2)
		defer stopCancel()
		if err := d.Close(stop); err != nil {
			return err.Error()
		}
		return ""
	}
	if _, err := d.SessionFor(ctx, probeActor); err != nil {
		// THE TEARDOWN STILL RUNS, and its complaint is dropped here on
		// purpose: the pair is already being reported as undrivable with a
		// reason, and a second reason for the same failed probe would read as
		// two faults where there is one.
		_ = stopAndReport()
		return fmt.Sprintf("the driver started and would not open a session: %v", err), ""
	}
	return "", stopAndReport()
}

// conductVerdict reports the conduct refusal if the stage asked for a token, and
// is the one place the stage's exit status depends on it.
//
// AFTER THE BODY AND NOT BEFORE, which is the ruling's "after it has had the
// chance": a check in front of the work would be the startup form that has no
// subject.
func conductVerdict(tokens *refusedTokens, stderr io.Writer) int {
	if msg, asked := conductRefusal(tokens); asked {
		_, _ = fmt.Fprintf(stderr, "run: could not run: %s\n", msg)
		return 2
	}
	return 0
}

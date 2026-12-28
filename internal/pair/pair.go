// Package pair is the one place a browser arm decides that this box lacks the
// browser pair, and the only place that decides whether it may skip for it.
//
// WHY IT EXISTS (fable's rulings, coop r11/78 and r11/80). A browser arm that
// finds no drivable pair skips, because a missing precondition is not a failed
// claim. But ci.yml runs the suite without -v, so on the runner that HOLDS the
// pair a skip is invisible: the package still reads `ok`. On 2026-11-16 that
// runner held 227 orphaned chromes and its driver would not open a session,
// and an arm could have skipped there with nothing going red. Then, driving
// the first guard (rook, r11/79), the old tests/run helper skipped an arm with
// the runner's declaration SET -- because a driver that never starts prints
// "no browser for this run" beside the probe's verdict, and the helper read
// that line first. So the guard lives here, once, and every browser arm calls
// it: no arm keeps a skip of its own for a missing pair.
//
// THE RULE. Off the runner, Missing skips by the reason's own words. Where
// HoldsEnv is set -- ci.yml sets it on the runner that carries /usr/local/bin/
// chrome with /usr/local/bin/chromedriver -- Missing FAILS with the same words,
// so a skip can never stand in for a pass there.
//
// It sits in internal/ because its callers are spread across the tree, as
// internal/proof's are; nothing outside a _test.go file imports it.
package pair

import (
	"context"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

// HoldsEnv is what ci.yml exports on the runner that carries the pair.
const HoldsEnv = "RUMOR_TEST_RUNNER_HOLDS_THE_PAIR"

// Missing records that this box cannot drive the browser pair: a skip by name
// off the runner, a failure by name on it.
func Missing(t testing.TB, reason string) {
	t.Helper()
	if os.Getenv(HoldsEnv) != "" {
		t.Fatalf("THIS RUNNER DECLARES IT HOLDS THE PAIR (%s), so a missing pair is a box fault "+
			"(orphans, swap, a broken PATH) and never a skip here: %s", HoldsEnv, reason)
		// NOT DEAD CODE, for internal/proof's reason: the parameter is an
		// interface, and a TB whose Fatalf records and returns would fall
		// through to the Skip below -- the exact hiding this package forbids.
		return
	}
	t.Skip("SKIPPED, NO DRIVABLE PAIR ON THIS BOX: " + reason)
}

// probeWords is the head of the product's own NOT DRIVABLE line
// (cmd/rumor/browser.go).
const probeWords = "SKIPPED, FOUND, NOT DRIVABLE"

// theProbe is that line, matched on its whole head so a cause line that
// merely MENTIONS the words is not read as the probe.
var theProbe = regexp.MustCompile(`(?m)^run:\s+\S+ -- ` + regexp.QuoteMeta(probeWords) + `: .*$`)

// noPair is the product's two other words for a run that drove no browser.
var noPair = []string{"SKIPPED, no drivable browser", "no browser for this run"}

// Verdicts is every phrase the product prints for a run that could not drive
// its pair: the probe's head and the two fallbacks, a fresh copy each call.
// tests/hygiene's pair gate keys on them, so an arm that skips in the
// product's own words is seen there -- quill's Q1 at coop r11/86 planted
// t.Skip("no browser for this run") and the gate, keyed on hand-picked words,
// passed it. Deriving the gate from this list means the helper and the gate
// cannot drift apart.
func Verdicts() []string {
	return append([]string{probeWords}, noPair...)
}

// FromRun reads a `rumor run --browser-check` for the product's own verdict
// that the box cannot drive its pair, and returns that verdict's words, or ""
// when the run says nothing of the kind. The probe's line comes first because
// it carries the reason; the other two are what a run that fell back prints.
func FromRun(out, errb string) string {
	if p := theProbe.FindString(errb); p != "" {
		return p
	}
	for _, miss := range noPair {
		if strings.Contains(out, miss) || strings.Contains(errb, miss) {
			return miss
		}
	}
	return ""
}

// Require is FromRun and Missing together, the call a tests/run arm makes
// after a `rumor run --browser-check`.
func Require(t testing.TB, out, errb string) {
	t.Helper()
	if why := FromRun(out, errb); why != "" {
		Missing(t, why)
	}
}

// TeardownGrace is how long before the test binary's own deadline a browser
// arm's context runs out, so the arm fails on its deadline with time left to
// close its browsers, rather than the package bound killing the binary first.
// browser.StopGrace is 3s; this is that ten times over, for a loaded box.
const TeardownGrace = 30 * time.Second

// Context is the context an IN-PROCESS browser arm starts its driver under
// (rumor#206, fable's ruling at coop rumor/2644): it ends at the sooner of max
// from now and TeardownGrace before the test binary's deadline.
//
// WHY. When the package bound fires, the Go runtime kills the test binary with
// a panic, and a panic runs no handler and no deferred Close: a browser the
// binary started in-process is orphaned, measured on sll-driver-01
// 2026-12-28. An arm whose context ends first fails on that deadline instead,
// and its defers run, Close included.
//
// WHAT IT DOES NOT COVER: an arm blocked in a call that does not honour ctx
// still meets the panic. The driver's calls do honour it; anything else an arm
// waits on is that arm's to bound.
func Context(t testing.TB, max time.Duration) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithDeadline(context.Background(), deadlineFor(t, time.Now(), max))
}

// deadlineFor is Context's arithmetic, apart from the clock so a cell can hold
// it exactly. A TB with no deadline (go test -timeout 0) gets now+max.
func deadlineFor(t testing.TB, now time.Time, max time.Duration) time.Time {
	d := now.Add(max)
	if td, ok := t.(interface{ Deadline() (time.Time, bool) }); ok {
		if end, ok := td.Deadline(); ok && end.Add(-TeardownGrace).Before(d) {
			d = end.Add(-TeardownGrace)
		}
	}
	return d
}

package pair

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// recorder is a testing.TB whose Skip and Fatalf RECORD and RETURN, which is
// the implementation that would let Missing fall through from one to the
// other -- so these cells see what a real *testing.T would hide.
type recorder struct {
	testing.TB
	skipped, fatal string
}

func (r *recorder) Helper()                      {}
func (r *recorder) Skip(args ...any)             { r.skipped += strings.TrimSpace(fmt.Sprint(args...)) }
func (r *recorder) Fatalf(f string, args ...any) { r.fatal += fmt.Sprintf(f, args...) }

// THE RULE FROM BOTH SIDES (fable, coop r11/80): off the runner a missing pair
// SKIPS by its reason and does not fail; on the runner it FAILS by name and
// does not skip. The second half is the mutant r11/80 names -- restore the
// unguarded skip and this cell must fail.
func TestAMissingPairSkipsOffTheRunnerAndFailsOnIt(t *testing.T) {
	const why = "no chromedriver on PATH"

	t.Setenv(HoldsEnv, "")
	off := &recorder{TB: t}
	Missing(off, why)
	if off.fatal != "" || !strings.Contains(off.skipped, why) {
		t.Fatalf("off the runner: skipped %q, fatal %q; want a skip naming %q", off.skipped, off.fatal, why)
	}

	t.Setenv(HoldsEnv, "1")
	on := &recorder{TB: t}
	Missing(on, why)
	if on.skipped != "" || !strings.Contains(on.fatal, HoldsEnv) || !strings.Contains(on.fatal, why) {
		t.Fatalf("ON the runner: skipped %q, fatal %q; want a failure naming %s and %q, and no skip",
			on.skipped, on.fatal, HoldsEnv, why)
	}
}

// THE RECORDED LINES, verbatim, are what FromRun is fed: run 774's probe
// (CI task 1240, 2026-11-16) and the two fallback words, each written out by
// hand rather than read from noPair.
func TestFromRunReadsTheProductsOwnVerdicts(t *testing.T) {
	const probe = `run:   browser -- SKIPPED, FOUND, NOT DRIVABLE: /usr/local/bin/chrome with /usr/local/bin/chromedriver on PATH (chrome with chromedriver on PATH) and the driver started and would not open a session: opening a session for "rumor-browser-probe": POST /session ran out of THE DRIVER'S OWN REQUEST BOUND of 30s`
	if got := FromRun("", "run: no browser for this run: x\n"+probe+"\n"); got != probe {
		t.Errorf("a run printing the probe and a fallback is read as %q, want the probe's line, which carries the reason", got)
	}
	for _, c := range []struct{ out, errb, want string }{
		{"", "run: no browser for this run: x", "no browser for this run"},
		{"run: browser -- SKIPPED, no drivable browser: x", "", "SKIPPED, no drivable browser"},
		{"", "run: could not shrink: x: SKIPPED, FOUND, NOT DRIVABLE: y", ""},
		{"run: browser -- the pair is COMPLETE and WAS PROBED on this run", "", ""},
	} {
		if got := FromRun(c.out, c.errb); got != c.want {
			t.Errorf("FromRun(%q, %q) = %q, want %q", c.out, c.errb, got, c.want)
		}
	}
}

// THE RUNNER'S DECLARATION AND THIS PACKAGE'S NAME FOR IT ARE ONE STRING, and
// a rename on either side would turn every browser arm's guard off with
// nothing going red. So ci.yml must export exactly this name, once.
func TestThePairsRunnerDeclaresItInTheWorkflow(t *testing.T) {
	raw, err := os.ReadFile("../../.forgejo/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	want := "export " + HoldsEnv + "=1\n"
	if n := strings.Count(string(raw), want); n != 1 {
		t.Fatalf("ci.yml exports %q %d time(s), want once: without it every browser arm can skip "+
			"on the runner that holds the pair", strings.TrimSpace(want), n)
	}
}

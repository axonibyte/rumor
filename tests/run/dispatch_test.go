package run_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
)

// THE DISPATCH, DRIVEN THROUGH THE BINARY: a project that enables the
// concurrency stage gets its fan-out, one that enables it alone gets no walk,
// and one that enables it with no world to contend in is told why.
//
// IT COPIES examples/toy, which is this package's own established fixture
// shape -- the hang-report arm drives "a copy of examples/toy whose
// `worker_idle` can never read quiet" the same way. The copy is still the
// subject for the two cells that need declarations the shipped toy does not
// have: `api` disabled, and no `[[rollback]]` provider.
//
// THE STAGE IS NO LONGER ADDED BY THE FIXTURE, AND THAT IS THE RULING. fable
// settled at coop rumor/1553 that examples/toy enables `concurrency` itself --
// a project declaring a contended action and not running the stage that
// contends it is the mechanism-not-stage void one tier down -- with the two
// unprofiled seeds.lock rows taking a stages-only profile so the promotion arm
// keeps reading the status. So the first cell edits NOTHING, and the fixture
// ASSERTS the declaration instead of writing it: an edit that added a key the
// toy already declares is a duplicate TOML key and a refusal, and an edit that
// silently added nothing would leave this arm reading a world it did not build.
func TestTheDispatchRunsTheConcurrencyStage(t *testing.T) {
	for _, c := range []struct {
		what     string
		edit     func(string) string
		walks    bool
		contends bool
		skipped  bool
		code     int
	}{
		{
			// NO EDIT AT ALL: the shipped toy enables both.
			what:     "both stages",
			edit:     requireConcurrency,
			walks:    true,
			contends: true,
			code:     3, // the stage finds the toy's capacity race; so does the walk, often
		},
		{
			// THE WALK RUNS ONLY WHEN `api` IS SELECTED, which through 108 it
			// did unconditionally: a project enabling another stage alone would
			// have walked anyway and read as a run of something nobody asked
			// for.
			what:     "the concurrency stage alone",
			edit:     func(s string) string { return apiOff(requireConcurrency(s)) },
			walks:    false,
			contends: true,
			code:     3,
		},
		{
			// A PROJECT WITH NO WORLD TO CONTEND IN IS TOLD WHY, and the run
			// does not fail: its declarations are correct and simply do not
			// reach a provider, which is shrinkFound's reading of the same
			// absence. D13's skip reasons are 111's to report; this is the line
			// that keeps the absence from being silent in the meantime.
			what:    "the concurrency stage with no rollback provider",
			edit:    func(s string) string { return noProvider(apiOff(requireConcurrency(s))) },
			walks:   false,
			skipped: true,
			code:    0,
		},
	} {
		t.Run(c.what, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range []string{"platform.toml", "bindings.toml", "statute.rego", "seeds.lock"} {
				b, err := os.ReadFile(filepath.Join("../../examples/toy", f))
				if err != nil {
					t.Fatalf("reading the toy's %s: %v", f, err)
				}
				body := string(b)
				if f == "platform.toml" {
					body = c.edit(body)
				}
				if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o644); err != nil {
					t.Fatalf("writing %s: %v", f, err)
				}
			}
			out, errb, code := run(t, "run", dir, "--seed", "0", "--steps", "6")
			if code != c.code {
				t.Fatalf("exit %d, wanted %d\nstdout:\n%s\nstderr:\n%s", code, c.code, out, errb)
			}
			// THE WALK'S OWN EVIDENCE IS A TRACE LINE, not the absence of the
			// stage's: a run that walked prints a numbered step, and that is
			// what tells a selection that included `api` from one that did not.
			walked := strings.Contains(out, "run:   1 ")
			if walked != c.walks {
				t.Errorf("the walk %s and the selection %s it\nstdout:\n%s",
					did(walked), wanted(c.walks), out)
			}
			contended := strings.Contains(out, "concurrency: join_event -- setup ")
			if contended != c.contends {
				t.Errorf("the stage %s contend and the selection %s it to\nstdout:\n%s",
					did(contended), wanted(c.contends), out)
			}
			if c.contends {
				if !strings.Contains(out, "concurrency:   FOUND") {
					t.Errorf("the stage contended and reported no finding over a system whose "+
						"race it exists to find\nstdout:\n%s", out)
				}
				// THE MEASURED HALF IS ON STDERR AND NOWHERE ELSE. A duration
				// on stdout would make D1 unreachable for every run that
				// contends, and both halves are asserted so neither can
				// migrate silently.
				if !strings.Contains(errb, "run: concurrency join_event try ") ||
					!strings.Contains(errb, "overlapped by") {
					t.Errorf("the overlap is not reported on stderr, so the run's own evidence "+
						"that it was concurrent is missing\nstderr:\n%s", errb)
				}
				if strings.Contains(out, "overlapped by") {
					t.Errorf("stdout carries the measured overlap, so two attempts of one seed "+
						"could not be byte-identical\nstdout:\n%s", out)
				}
			}
			if c.skipped {
				if !strings.Contains(out, "concurrency: NOT CONTENDED -- ") ||
					!strings.Contains(out, "[[rollback]]") {
					t.Errorf("a stage that could not contend said so without naming what was "+
						"missing\nstdout:\n%s", out)
				}
			}
			proof.Logf(t, "PROOF exit %d\nstdout:\n%s\nstderr:\n%s", code, out, errb)
		})
	}
}

// THE TOYS' FAN-OUT COUNT IS A NUMBER WITH A REASON, AND THE REASON IS CHECKED
// (#146, fable at coop rumor/2779: "a declared count nobody can check is a
// number in a costume"). The arm above needs the toy's capacity race FOUND on
// every run, and the race is intermittent, so the toy declares how many fresh
// fan-outs an absence rests on. This cell holds the measurement that count
// answers to and fails when the declared count no longer meets the floor.
//
// THE MEASUREMENT, at fan_outs = 1 (one try-3 fan-out per contending cell):
//   - THE CI RUNNER, attempt 1 of every ci.yml run created 2026-10-30T18:28:15Z
//     (993102e, the arm's first commit) to 2026-12-25T05:04:08Z (3bc787b, which
//     added the key): 330 runs reported tests/run; four cells contend the toy
//     and need its FOUND (this arm's two contending cells, the shrink cell
//     below, and contending_test's fan-outs verdict, which joined at de50d2c),
//     so 1305 cell-samples; 3 missed (runs 878, 890 and 930, one cell each).
//     Attempt 1 and not the run's status: 878 and 890 read `success` today
//     because they were re-run, and the miss is only in the first attempt.
//   - SLL-DRIVER-01, 300 runs of the stage alone on the toy at fan_outs = 1,
//     seed 0, f55d284, 2026-12-29T21:27Z-21:37Z: 300 FOUND, 0 missed.
//
// Each bound is the exact one-sided 95% upper limit on the per-fan-out miss
// rate; the cell takes the larger.
//
// THE FLOOR: at most one CI run in 10,000 red on this race. The forge had run
// 1220 runs in its first three months, so at the floor the arm expects about
// 0.1 race-reds over the project's whole history to date. A run carries
// contendingCells cells, each an independent fan-out sequence, so a run is red
// with probability at most contendingCells * p^fan_outs.
//
// WHAT THIS DOES NOT PROVE: that misses are independent. A box degrading for an
// afternoon, as sll-driver-01 did on 2026-12-29, can cluster them, and nothing
// here bounds that; and the CI figure is from the runner as it was through
// 2026-12-25.
func TestTheToysFanOutCountMeetsItsMeasuredFloor(t *testing.T) {
	const (
		ciSamples, ciMisses       = 1305, 3
		localSamples, localMisses = 300, 0
		contendingCells           = 4
		floor                     = 1e-4
	)
	// THE BOUND IS CHECKED AGAINST ITS CLOSED FORM before anything rests on it:
	// with no misses the exact limit is 1 - 0.05^(1/n), which the bisection
	// must reproduce, so a bound that returned the bare rate (zero here) fails
	// by name rather than passing every count.
	if got, want := missRateUpper(0, localSamples), 1-math.Pow(0.05, 1/float64(localSamples)); math.Abs(got-want) > 1e-9 {
		t.Fatalf("missRateUpper(0, %d) = %.6f, the closed form gives %.6f", localSamples, got, want)
	}
	p := math.Max(missRateUpper(ciMisses, ciSamples), missRateUpper(localMisses, localSamples))
	// AND THE FLOOR'S COMPARISON IS SEEN TO REFUSE before it judges a toy: at
	// one fan-out the measured rate is over the floor, so a verdict that let
	// one through -- a dropped or inverted comparison -- fails here, on a good
	// tree, where the toys' own 5 could never show it.
	if _, ok := fanOutsMeetFloor(1, p, contendingCells, floor); ok {
		t.Fatalf("one fan-out at a miss rate of %.5f was read as meeting the floor of %g", p, floor)
	}
	// AND EACH OF A RUN'S CELLS COUNTS, on fixed figures the measurement cannot
	// move: one cell at 0.01 is under a floor of 0.03, four are over it. A
	// verdict that dropped the cells, or refused everything, fails one row.
	for _, c := range []struct {
		cells int
		ok    bool
	}{{1, true}, {4, false}} {
		if _, ok := fanOutsMeetFloor(1, 0.01, c.cells, 0.03); ok != c.ok {
			t.Fatalf("%d cell(s) at 0.01 against a floor of 0.03: read as meeting it %t, want %t", c.cells, ok, c.ok)
		}
	}
	for _, toy := range []string{"examples/toy", "examples/toy-store"} {
		t.Run(toy, func(t *testing.T) {
			rep, err := bindings.Load(filepath.Join("../..", toy, "bindings.toml"), decl.TOML)
			if err != nil || !rep.OK() {
				t.Fatalf("%s's bindings: %v %v", toy, err, rep.Refusals)
			}
			k := 0
			for _, a := range rep.Bindings.Actions {
				if a.Name == "join_event" {
					k = a.Contended.FanOuts
				}
			}
			if k == 0 {
				t.Fatalf("%s declares no join_event, so the race this count answers to is gone", toy)
			}
			red, ok := fanOutsMeetFloor(k, p, contendingCells, floor)
			if !ok {
				t.Errorf("%s declares fan_outs = %d: with a per-fan-out miss rate of at most %.5f a run "+
					"is red on this race with probability up to %.3g, over the floor of %g", toy, k, p, red, floor)
			}
			t.Logf("%s: fan_outs %d, miss rate <= %.5f, a run red <= %.3g against %g", toy, k, p, red, floor)
		})
	}
}

// fanOutsMeetFloor is the chance a run is red on the race, with cells
// independent fan-out sequences of k each at a per-fan-out miss rate of p, and
// whether that is at or under the floor.
func fanOutsMeetFloor(k int, p float64, cells int, floor float64) (float64, bool) {
	red := float64(cells) * math.Pow(p, float64(k))
	return red, red <= floor
}

// missRateUpper is the exact one-sided 95% upper limit on a rate, from misses
// observed in samples: the p at which seeing that few misses has a 5% chance.
func missRateUpper(misses, samples int) float64 {
	cdf := func(p float64) float64 {
		sum := 0.0
		for i := 0; i <= misses; i++ {
			c, _ := math.Lgamma(float64(samples + 1))
			a, _ := math.Lgamma(float64(i + 1))
			b, _ := math.Lgamma(float64(samples - i + 1))
			sum += math.Exp(c - a - b + float64(i)*math.Log(p) + float64(samples-i)*math.Log1p(-p))
		}
		return sum
	}
	lo, hi := 0.0, 1.0
	for i := 0; i < 200; i++ {
		mid := (lo + hi) / 2
		if cdf(mid) > 0.05 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

// The edits, each one line of intent over the toy's own platform.

// requireConcurrency changes nothing and asserts the shipped toy enables the
// stage, which is what every cell below rests on.
//
// IT IS A CHECK AND NOT AN EDIT because fable's ruling put the declaration in
// the project: adding it here would be a duplicate TOML key -- measured, the
// run refuses with "Key 'stages.concurrency.enabled' has already been
// defined" -- and an edit that found nothing to change would leave these cells
// driving a project with no stage to run while still reading as a dispatch arm.
func requireConcurrency(s string) string {
	if !strings.Contains(s, "concurrency = { enabled = true }") {
		panic("examples/toy no longer enables the concurrency stage, so these cells would drive " +
			"a project with no stage to contend with: fable ruled it in at coop rumor/1553")
	}
	return s
}

func apiOff(s string) string {
	return strings.Replace(s, "api = { enabled = true }", "api = { enabled = false }", 1)
}

// noProvider cuts the [[rollback]] block, which is the last thing in the toy's
// platform. It asserts it found one rather than returning the file unchanged: a
// silent no-op edit would leave the cell driving the provider path under a name
// that says it does not, which is a fixture builder that passes by doing
// nothing.
func noProvider(s string) string {
	i := strings.Index(s, "[[rollback]]")
	if i < 0 {
		panic("the toy declares no [[rollback]] block, so this edit removes nothing")
	}
	return s[:i]
}

func did(b bool) string {
	if b {
		return "did"
	}
	return "did NOT"
}

func wanted(b bool) string {
	if b {
		return "wanted"
	}
	return "did not want"
}

// THE STAGE'S OWN FINDING IS SHRUNK, ON VERIFIED CLEAN WORLDS, AND THE TRACE
// SPEAKS THE ORACLE'S WORDS.
//
// THIS IS D8's FIRST HALF MADE READABLE: a shrunk race replaying to the same
// verdict. It could not be driven before -- the reductions took the STATUTE's
// finding as the thing to keep, and a capacity overrun "is not nameable from a
// ledger case" by the toy's own statute, so a stage finding had no `want` to
// hand the shrinker at all. fable widened the type at coop rumor/1521, the head
// before this one gave a candidate somewhere to carry a stage's verdict, and
// this is the stage handing both to the real Shrink.
//
// IT DRIVES THE BINARY AND NOT THE PACKAGE, which is the whole point: fable's
// ruling 3 at r6/78 forbids proving a claim on a path the product does not
// take, and a shrink exercised only from a test would be that defect with a
// different package name. The cell turns `api` off so the only shrink in the
// output is the stage's -- the walk's own finding shrinks too, and a grep over
// a run with both could read one for the other.
func TestTheStagesFindingIsShrunkOnACleanWorld(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"platform.toml", "bindings.toml", "statute.rego", "seeds.lock"} {
		b, err := os.ReadFile(filepath.Join("../../examples/toy", f))
		if err != nil {
			t.Fatalf("reading the toy's %s: %v", f, err)
		}
		body := string(b)
		if f == "platform.toml" {
			body = apiOff(requireConcurrency(body))
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", f, err)
		}
	}
	out, errb, code := run(t, "run", dir, "--seed", "0", "--steps", "6")
	if code != 3 {
		t.Fatalf("exit %d, wanted 3\nstdout:\n%s\nstderr:\n%s", code, out, errb)
	}
	// THE REDUCTION RAN AND SAYS WHAT IT RESTED ON. Either line is a result --
	// the toy's setup is irreducible, so NOT REDUCED is the expected one -- and
	// what matters is that candidates were replayed on worlds restored and
	// verified, which is the clause D8 reads.
	if !strings.Contains(out, "shrink: NOT REDUCED") && !strings.Contains(out, "shrink: REDUCED") {
		t.Fatalf("the stage's finding was not shrunk at all:\nstdout:\n%s\nstderr:\n%s", out, errb)
	}
	if !strings.Contains(out, "each replayed on a verified clean world") {
		t.Errorf("the shrink does not report the clean-world replay:\n%s", out)
	}
	// THE TRACE IS THE STAGE'S OWN SHAPE: the bootstrap per actor, the world,
	// and the fan-out as ONE step whose actor field names every contender.
	for _, want := range []string{
		"trace: seed 0,", "create_user", "create_event",
		"member_1+member_2 join_event",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the trace does not carry %q:\n%s", want, out)
		}
	}
	// AND THE VERDICT IS THE ORACLE'S, NOT THE STATUTE'S. Without the carrier
	// this line read `trace: finding no finding` over a trace that reproduced a
	// real race, and the report claimed a partial reproduction of a finding
	// nobody authored.
	if !strings.Contains(out, "trace: verdict ") ||
		!strings.Contains(out, "by rumor.concurrency.overfill on join_event") {
		t.Errorf("the trace does not name the oracle and its subject:\n%s", out)
	}
	for _, forbidden := range []string{"trace: finding no finding", "fired (none recorded)",
		"PARTIAL REPRODUCTION"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("the report speaks the statute's words over a stage verdict (%q):\n%s",
				forbidden, out)
		}
	}
	proof.Logf(t, "PROOF\n%s", out)
}

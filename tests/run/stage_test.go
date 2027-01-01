package run_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/concurrency"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/platform"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/rollback"
	"forge.axonibyte.com/axonibyte/rumor/internal/rollback/toyrestart"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// THE STAGE ITSELF, OVER THE SHIPPED TOY: it derives its own setup, builds its
// own world, fans out on the action the project declares as contended, reads
// the held quantity back and reports the overfill.
//
// WHAT THIS ARM IS FOR THAT THE MECHANISM ARM IS NOT. The arm beside this one
// drives Fan, Contention and the plan directly, with the world built by hand --
// the creator, the two contenders, the event at capacity 1, the join requests.
// Everything it hands the fan-out is something I wrote in the test. This one
// hands the stage a PROJECT and nothing else: which action to contend, what its
// limit is, which query reads the world, and which actions must run first are
// all read out of examples/toy. So it is the arm that fails if the derivation
// is wrong while every hand-built one stays green -- and a stage whose subject,
// limit and setup come from a test is a mechanism with a test, not a stage.
//
// THE SWEEP IS ASSERTED AND NOT ONLY THE FINDING, and the toy makes it matter
// twice over: `create_event.visible_to` draws from three subsets and only the
// third can be contended. A would-be joiner is a GUEST relative to the event --
// cmd/toy's roleOf answers `guest` for anyone who is neither its admin nor
// already an attendee -- so the two subsets that omit `guest` answer every join
// 404 before the capacity check is reached. Those tries must be REPORTED as not
// contended and the stage must go on: an arm that checked only the finding
// would pass over a sweep that silently skipped a world, and would pass
// equally over one that never needed to sweep at all.
func TestTheStageContendsTheToysDeclaredSubject(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join("..", "..", "examples", "toy")

	prep, err := platform.Load(filepath.Join(dir, "platform.toml"), decl.TOML)
	if err != nil || !prep.OK() {
		t.Fatalf("platform: %v %v", err, prep.Refusals)
	}
	brep, err := bindings.Load(filepath.Join(dir, "bindings.toml"), decl.TOML)
	if err != nil || !brep.OK() {
		t.Fatalf("bindings: %v %v", err, brep.Refusals)
	}
	actors, err := schedule.Actors(prep.Platform.Venire)
	if err != nil {
		t.Fatalf("Actors: %v", err)
	}

	// ONE WORLD, OWNED BY THE PROVIDER, which is what makes the fan-out a
	// contention: an adapter spawned without TOY_ADDR starts a toy of its own,
	// and N of those would contend on nothing.
	prov, err := rollback.Open(toyrestart.Name, rollback.Options{Dir: dir})
	if err != nil {
		t.Fatalf("opening %s: %v", toyrestart.Name, err)
	}
	if r, ok := prov.(interface{ RemoveWorld() }); ok {
		defer r.RemoveWorld()
	} else if c, ok := prov.(interface{ Close() }); ok {
		defer c.Close()
	}
	at, ok := prov.(interface{ Addr() string })
	if !ok {
		t.Fatalf("%s does not expose the address it bound", toyrestart.Name)
	}
	t.Setenv("TOY_ADDR", at.Addr())

	open := func() (*wire.Session, error) {
		s, oerr := wire.Open(ctx, wire.Spawn{
			Command: prep.Platform.Adapter.Command,
			Cwd:     dir,
			Env:     prep.Platform.Adapter.Env,
		}, 30*time.Second)
		if oerr != nil {
			return nil, oerr
		}
		t.Cleanup(func() { _ = s.Close() })
		return s, nil
	}
	host, err := open()
	if err != nil {
		t.Fatalf("opening the host: %v", err)
	}

	// SEED 0, BECAUSE ITS PLAN IS A REAL PERMUTATION. Six of twelve seeds draw
	// the identity order at width 2, and a fixture whose plan is the identity
	// cannot tell a dispatch that follows the plan from one that ignores it --
	// the mutant that survived at r8/40.
	rep, err := concurrency.Run(brep.Bindings, host, open, actors, 0)
	if err != nil {
		t.Fatalf("Run over examples/toy: %v\n%s", err, rep.Render())
	}
	if len(rep.Verdicts) != 1 {
		t.Fatalf("%d verdict(s); the toy declares one contended action", len(rep.Verdicts))
	}
	v := rep.Verdicts[0]
	if v.Subject != "join_event" {
		t.Errorf("the stage contended %q; the toy declares join_event", v.Subject)
	}
	// THE SETUP IS DERIVED, AND THE BOOTSTRAP IS IN IT. Without create_user the
	// first request would be refused for want of a session's user, which is the
	// half the handle graph cannot see.
	if got := strings.Join(v.Setup, ", "); !strings.Contains(got, "create_user (per actor)") ||
		!strings.Contains(got, "create_event") {
		t.Errorf("the derived setup is %q; it needs the per-actor bootstrap and the action the "+
			"limit is read from", got)
	}
	// THE SWEEP IS LOAD-BEARING: on this project the first two worlds cannot be.
	if len(v.Tries) < 2 {
		t.Fatalf("%d try(s): a contender is a guest relative to an event it has not joined, so "+
			"the toy's `visible_to` subsets without `guest` cannot be contended and the sweep "+
			"must move past them. Tries: %+v", len(v.Tries), v.Tries)
	}
	// EVERY TRY BUT THE LAST IS VACUOUS, which is what makes the sweep a search
	// for an answerable world rather than a retry for a wanted answer: it stops
	// at the first try the clause can judge, so a non-final try that COULD have
	// been judged would mean it went on past an answer.
	for i, tr := range v.Tries[:len(v.Tries)-1] {
		why := tr.Contention.Vacuous()
		if why == "" {
			t.Errorf("try %d (%s) answered the clause and the sweep went on anyway",
				i+1, tr.Choices)
			continue
		}
		proof.Logf(t, "PROOF try %d (%s) NOT CONTENDED -- %s", i+1, tr.Choices, why)
	}
	// AND THE ANSWERING TRY IS THE LAST, with the plan it was issued in obeyed.
	answered, ok := v.Answered()
	if !ok {
		t.Fatalf("no try could answer the overfill clause:\n%s", rep.Render())
	}
	assertPlanDispatched(t, v.Plan, answered.Attempts)
	if !answered.Overlapped {
		t.Error("the answering try is recorded as not having overlapped, which Run refuses: a " +
			"non-overlapping fan-out is a could-not-run")
	}
	// THE FINDING IS THE POINT. join_event drops its lock inside the window, so
	// the system holds more than its own limit allows -- and the stage reports
	// it without this test naming the action, the capacity or the query.
	if f := v.Finding(); f == "" {
		t.Fatalf("the stage contended join_event at a limit of %d with %d request(s), %d accepted, "+
			"and found no overfill: the clause is silent over the defect it exists for.\n%s",
			answered.Contention.Limit, answered.Contention.Width, answered.Contention.Accepted,
			rep.Render())
	}
	if d := v.Disagreement(); d != "" {
		t.Errorf("the answers and the world disagree, which is a different defect and makes the "+
			"overfill verdict unreadable: %s", d)
	}
	if got := rep.Findings(); len(got) != 1 {
		t.Errorf("Report.Findings is %v; the toy holds exactly one contended action with one "+
			"overfill", got)
	}
	// THE RENDER IS CLOCK-FREE, which is what lets these lines go on the stream
	// D1 compares. The measured half is asserted present and separate, so a
	// duration cannot migrate into the hashed stream without an arm failing.
	out := rep.Render()
	for _, forbidden := range []string{"ms", "µs", "overlapped by"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("the rendered verdict contains %q, so it carries a clock and two attempts of "+
				"one seed could not be byte-identical:\n%s", forbidden, out)
		}
	}
	measured := rep.Measured()
	if len(measured) == 0 || !strings.Contains(strings.Join(measured, " "), "overlapped by") {
		t.Errorf("the measured half is %v; the fan-out overlapped, so it has a duration to report "+
			"on stderr", measured)
	}
	proof.Logf(t, "PROOF\n%s", out)
	proof.Logf(t, "PROOF measured (stderr only): %v", measured)
}

// D1 OVER THE STAGE's OWN STREAM: two runs of one seed, on a world put back
// between them, render byte-identically.
//
// IT IS THE CLAIM THE WHOLE CLOCK-FREE SPLIT EXISTS FOR, and it could not be
// made against the mechanism alone: Plan.Render was already armed for
// stability, but a stage prints its setup, its choices, its counts and its
// verdict beside the plan, and any one of those could carry a clock, a port, an
// id or a map's iteration order. rook named that risk at coop r8/36 -- a
// duration on the hashed stream would make D6 satisfied by the change that
// breaks D1 -- so this compares the whole rendering rather than the plan's line.
//
// THE WORLD IS PUT BACK AND NOT REUSED, which is also a measurement about the
// stage: its per-actor bootstrap creates a user, and cmd/toy refuses a name
// already taken, so a second Run against the FIRST run's world is a
// could-not-run by construction. That is the arrangement `rumor run` has
// anyway -- the provider owns the world a stage contends in -- and it is why
// this arm restores rather than simply calling Run twice.
func TestTwoRunsOfOneSeedRenderIdentically(t *testing.T) {
	ctx := context.Background()
	dir := filepath.Join("..", "..", "examples", "toy")

	prep, err := platform.Load(filepath.Join(dir, "platform.toml"), decl.TOML)
	if err != nil || !prep.OK() {
		t.Fatalf("platform: %v %v", err, prep.Refusals)
	}
	brep, err := bindings.Load(filepath.Join(dir, "bindings.toml"), decl.TOML)
	if err != nil || !brep.OK() {
		t.Fatalf("bindings: %v %v", err, brep.Refusals)
	}
	actors, err := schedule.Actors(prep.Platform.Venire)
	if err != nil {
		t.Fatalf("Actors: %v", err)
	}
	prov, err := rollback.Open(toyrestart.Name, rollback.Options{Dir: dir})
	if err != nil {
		t.Fatalf("opening %s: %v", toyrestart.Name, err)
	}
	if r, ok := prov.(interface{ RemoveWorld() }); ok {
		defer r.RemoveWorld()
	}
	at, ok := prov.(interface{ Addr() string })
	if !ok {
		t.Fatalf("%s does not expose the address it bound", toyrestart.Name)
	}
	cp, err := prov.Checkpoint(ctx)
	if err != nil {
		t.Fatalf("checkpointing the clean world: %v", err)
	}
	defer func() { _ = prov.Discard(ctx, cp) }()

	// THE ADDRESS IS RE-READ FOR EVERY ATTEMPT, because a restore rebinds the
	// port: sessions opened against the first address would be talking to a
	// world that no longer exists, which is the same reason cmd/rumor's shrink
	// re-opens its adapter per candidate.
	attempt := func() (string, error) {
		t.Helper()
		t.Setenv("TOY_ADDR", at.Addr())
		open := func() (*wire.Session, error) {
			s, oerr := wire.Open(ctx, wire.Spawn{
				Command: prep.Platform.Adapter.Command,
				Cwd:     dir,
				Env:     prep.Platform.Adapter.Env,
			}, 30*time.Second)
			if oerr != nil {
				return nil, oerr
			}
			t.Cleanup(func() { _ = s.Close() })
			return s, nil
		}
		host, oerr := open()
		if oerr != nil {
			t.Fatalf("opening the host: %v", oerr)
		}
		rep, rerr := concurrency.Run(brep.Bindings, host, open, actors, 7)
		if rerr != nil {
			// THE ERROR IS RETURNED AND NOT FATAL, because one of its kinds is
			// a could-not-run the caller retries. Judging it here would make
			// every kind the same thing, which is rumor#226.
			return rep.Render(), rerr
		}
		if len(rep.Findings()) == 0 {
			t.Fatalf("the attempt found nothing, so an identical pair of renderings would be "+
				"two copies of a run that tested nothing:\n%s", rep.Render())
		}
		return rep.Render(), nil
	}

	// THE WORLD IS PUT BACK BEFORE EVERY RE-RUN OF THE ATTEMPT, AND THERE ARE
	// TWO KINDS OF RE-RUN: the second of the pair being compared, and a retry
	// after a could-not-run. Both need it for the same reason -- an attempt is
	// NOT idempotent, its setup's create_user already exists the second time
	// and the toy answers 409 -- so it is one function named once, rather than
	// a call beside the pair and a missing one inside the retry. That missing
	// call was rumor#226's first fix: rook measured it as the ONLY retry taken
	// in 651 runs, and it failed, at iteration 57 (coop rumor/2933).
	// AND IT COUNTS ITSELF, so the record carries the resets as a MEASURED
	// number rather than one a reader derives. fable asked rook to read "the
	// retry counts and resets" off the record (coop rumor/2937); resets happen
	// to be one fewer than the attempts of each half plus the one between them,
	// but a derived figure read as a measured one is the mistake this project
	// keeps finding, so the counter sits on the calls themselves.
	resets := 0
	reset := func() error {
		resets++
		return prov.Restore(ctx, cp)
	}

	first, firstTries := comparableAttempt(t, attempt, reset)
	if err := reset(); err != nil {
		t.Fatalf("putting the world back between attempts: %v", err)
	}
	second, secondTries := comparableAttempt(t, attempt, reset)
	// THE RETRIES TAKEN ARE IN THE RECORD, so a green run that needed a second
	// attempt is told from one that needed none (fable, coop rumor/2927).
	proof.Logf(t, "PROOF attempts spent reaching a comparable pair: %d and %d of %d allowed, "+
		"and the world was put back %d time(s)", firstTries, secondTries, comparableAttempts,
		resets)
	if first != second {
		t.Errorf("two attempts of seed 7 rendered differently:\n--- first\n%s--- second\n%s",
			first, second)
	}
	proof.Logf(t, "PROOF two attempts of seed 7, byte-identical:\n%s", first)
}

// comparableAttempts is how many times the determinism cell asks for an
// attempt before it gives up, and it is a BOUND and not a retry policy.
//
// WHY A BOUND EXISTS AT ALL (rumor#226). The contention probe's two requests
// have to overlap for the run to reach a check-then-act defect at all, and
// internal/concurrency calls a fan-out that did not overlap a could-not-run:
// "a correct system and one with no check at all answer it the same way". Two
// attempts are compared here, so a could-not-run in either one leaves nothing
// to compare -- which is not the two renders disagreeing. Measured by rook at
// coop rumor/2922: 4 of 651 runs of this cell beside the suite ended that way,
// 3 of them on the non-overlap and never on a disagreement.
//
// WHY IT IS FOUR AND NOT UNBOUNDED, which is the half that keeps this from
// being a weakening: a probe that cannot overlap at all is a real defect, and
// an unbounded retry would wait for it forever and call the wait green. Four
// attempts of a thing that missed 3 times in 651 is a bound a working probe
// never reaches and a broken one spends at once. A spent bound FAILS, with the
// count in the message.
//
// WHAT IS NEVER RETRIED: two renders that disagree on a try that FOUND. That
// is the defect this cell exists to catch and it fails on its first instance
// (fable, coop rumor/2927).
const comparableAttempts = 4

// comparableAttempt asks for an attempt until one comes back comparable,
// retrying ONLY the could-not-run internal/concurrency marks with
// ErrNoOverlap, and returns the render with the number of attempts it took.
//
// ANY OTHER ERROR FAILS HERE AND IS NOT RETRIED: a faulted session, a refused
// project and a bad address are not "ask again" conditions, and a retry over
// them would turn a broken world into a slow green.
func comparableAttempt(t *testing.T, attempt func() (string, error), reset func() error) (string, int) {
	t.Helper()
	render, tries, err := comparableOf(attempt, reset, comparableAttempts)
	if err != nil {
		t.Fatalf("%v\n%s", err, render)
	}
	return render, tries
}

// comparableOf is that decision with no *testing.T in it, which is the only
// reason its failing arms can be tested at all: a helper that calls t.Fatalf
// can be driven once, in the direction that passes. The bound is a parameter
// so a test can spend it without spending comparableAttempts.
func comparableOf(attempt func() (string, error), reset func() error, bound int) (string, int, error) {
	for n := 1; n <= bound; n++ {
		// BEFORE EVERY ATTEMPT AFTER THE FIRST, AND NEVER AFTER THE LAST. The
		// attempt is not idempotent: re-running it over the world the previous
		// attempt built makes its setup collide, which arrives as a refusal
		// that is not a could-not-run and ends the cell by the arm below. A
		// reset that fails is reported AS a reset failure, naming the attempt
		// it could not start, because "could not put the world back" and "the
		// attempt did not run" send a reader to different places.
		if n > 1 {
			if rerr := reset(); rerr != nil {
				return "", n, fmt.Errorf("putting the world back before attempt %d of %d: %w",
					n, bound, rerr)
			}
		}
		render, err := attempt()
		switch {
		case err == nil:
			return render, n, nil
		case errors.Is(err, concurrency.ErrNoOverlap):
			continue
		default:
			return render, n, fmt.Errorf("attempt %d of %d did not run and is not a "+
				"could-not-run: %w", n, bound, err)
		}
	}
	return "", bound, fmt.Errorf("all %d attempts ended in a fan-out that never overlapped, so "+
		"the probe did not contend once: that is the probe failing to reach the race, not the "+
		"race being absent", bound)
}

// TestTheRetryTakesOnlyACouldNotRunAndSaysWhenItGivesUp drives every arm of
// comparableOf, including the two that only fire when something is wrong.
//
// THE POINT OF THE TABLE IS THE DIRECTIONS THAT FAIL. A retry is a thing that
// turns red into green, so the arms worth having are the ones proving which
// reds it will NOT turn: a faulted session is not retried, and a bound spent
// on non-overlap is a failure and not a pass. An arm proving only that a good
// attempt succeeds would pass against a helper that retried everything for
// ever, which is the defect rumor#226's fix could most easily become.
func TestTheRetryTakesOnlyACouldNotRunAndSaysWhenItGivesUp(t *testing.T) {
	// THE FIXTURE CARRIES THE SENTINEL, NOT PRODUCTION'S WORDING. What this
	// cell's helper asks is errors.Is(err, concurrency.ErrNoOverlap) and
	// nothing else, so the fixture only has to answer that question; the
	// branch that really builds the could-not-run renders different text (no
	// %w prefix) and is pinned where it lives, by
	// TestTheNonOverlapBranchIsTheOnlyPlaceTheCouldNotRunIsBuilt and
	// TestTheCouldNotRunCarriesTheSentinelAndNotItsWords in
	// internal/concurrency. Those two are what stop this fixture from being a
	// copy of production that agrees today and drifts after.
	noOverlap := fmt.Errorf("%w: the 2 requests of join_event did not overlap", concurrency.ErrNoOverlap)
	faulted := errors.New("session 1 faulted, so the fan-out never reached the system")

	// wantCalls IS SEPARATE FROM wantTries because a reset that fails stops an
	// attempt from being made at all: the cell is ON attempt n and the world
	// was never handed to it. Deriving one from the other would make the row
	// below unwritable.
	for _, c := range []struct {
		name      string
		outcomes  []error
		resetErr  error
		bound     int
		wantTries int
		wantCalls int
		wantErr   string
	}{
		{
			name:      "a first attempt that runs is the only attempt",
			outcomes:  []error{nil},
			bound:     4,
			wantTries: 1,
			wantCalls: 1,
		},
		{
			name:      "a could-not-run is retried and the attempt count says so",
			outcomes:  []error{noOverlap, noOverlap, nil},
			bound:     4,
			wantTries: 3,
			wantCalls: 3,
		},
		{
			name:      "a bound spent on non-overlap FAILS and counts the attempts",
			outcomes:  []error{noOverlap, noOverlap},
			bound:     2,
			wantTries: 2,
			wantCalls: 2,
			wantErr:   "all 2 attempts ended in a fan-out that never overlapped",
		},
		{
			name:      "any other error is NOT retried",
			outcomes:  []error{faulted, nil},
			bound:     4,
			wantTries: 1,
			wantCalls: 1,
			wantErr:   "attempt 1 of 4 did not run and is not a could-not-run",
		},
		{
			// THE ROW rumor#226's FIRST FIX HAD NO ARM FOR. Without the reset
			// the retried attempt ran against the previous attempt's world and
			// its setup collided; with it, a reset that CANNOT put the world
			// back must say so as itself, and must not be read as the attempt
			// failing. One call, two tries: the second attempt never happened.
			name:      "a reset that cannot put the world back is reported as itself",
			outcomes:  []error{noOverlap, nil},
			resetErr:  errors.New("restoring the snapshot: no space left on device"),
			bound:     4,
			wantTries: 2,
			wantCalls: 1,
			wantErr:   "putting the world back before attempt 2 of 4: restoring the snapshot",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			attempt := func() (string, error) {
				defer func() { calls++ }()
				if calls < len(c.outcomes) {
					return "render", c.outcomes[calls]
				}
				return "render", errors.New("the helper asked for more attempts than the case offers")
			}
			resets := 0
			reset := func() error {
				resets++
				return c.resetErr
			}
			_, tries, err := comparableOf(attempt, reset, c.bound)
			if tries != c.wantTries {
				t.Errorf("took %d attempt(s), want %d; the helper asked %d time(s)",
					tries, c.wantTries, calls)
			}
			if calls != c.wantCalls {
				t.Errorf("the helper called attempt %d time(s), want %d: a count that is "+
					"not the number of calls is not a record of anything", calls, c.wantCalls)
			}
			// THE WORLD IS PUT BACK BEFORE EVERY ATTEMPT AFTER THE FIRST AND
			// NEVER AFTER THE LAST, so the resets are one fewer than the
			// attempts reached -- in every direction, including the rows where
			// the retry is refused and the row where the reset itself fails.
			if want := c.wantTries - 1; resets != want {
				t.Errorf("the world was put back %d time(s) for %d attempt(s), want %d: a retry "+
					"over the previous attempt's world is what rumor#226's first fix shipped",
					resets, tries, want)
			}
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("wanted a comparable attempt, got: %v", err)
			case c.wantErr != "" && err == nil:
				t.Fatalf("wanted a failure naming %q, got none", c.wantErr)
			case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
				t.Fatalf("failure does not name %q: %v", c.wantErr, err)
			}
		})
	}
	proof.Logf(t, "PROOF the retry takes a could-not-run, refuses every other error, fails with "+
		"its count when the bound is spent, puts the world back before every attempt after the "+
		"first, and reports a reset it could not make as itself")
}

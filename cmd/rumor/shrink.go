package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	webdriver "forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/platform"
	"forge.axonibyte.com/axonibyte/rumor/internal/quiesce"
	"forge.axonibyte.com/axonibyte/rumor/internal/rollback"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/shrink"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// shrinkFound reduces a failing trace to a shorter one with the same finding,
// and it is the commit that gives the shrinker a path the product takes.
//
// IT EXISTS BECAUSE internal/shrink WAS IN NO BINARY'S DEPENDENCY CLOSURE.
// Measured at v0.1.36 (278b554), three ways with a control each: `go list
// -deps` returns internal/shrink for NONE of cmd/rumor, cmd/toy or
// cmd/toy-adapter while returning internal/engine and internal/schedule for
// all three; `schedule.Replay` renamed leaves every main building, so it had no
// caller; `rollback.Open` renamed does too, while renaming
// `rollback.Registered` -- the control -- breaks run.go:359 by name. So six
// shrink steps, a replay built to feed them and the whole rollback trait were
// built and unreached, and the product's only use of that package was counting
// how many providers had registered. A count is not an integration.
//
// AND THAT IS WHY IT IS 92's FIRST COMMIT RATHER THAN A LATER ONE (fable, coop
// r6/146): "every candidate quiesces before judging" is a claim about the
// SHRINKER's candidate replays, and ruling 3 at r6/78 forbids proving a claim
// on a path the product never takes. R6.1 shipped an engine whose overlay no
// walk reached; an arm written against shrink.Shrink with a fake Replay would
// be that defect again with a different package name.
//
// THE SHAPE IS R5.5's, in tests/shrink, and is not invented here: the shrink's
// world belongs to the PROVIDER, not to the session the walk used. The provider
// starts the system under test and owns its address; each candidate re-opens
// the adapter against that address, and the prober is rebuilt on the candidate's
// own session.
//
// EVERY REFUSAL BELOW IS A PROJECT'S DOCUMENT BEING WRONG, which is why they
// print and return a refusal rather than a could-not-run: the declarations say
// a world can be put back and the pieces to do it are missing or ambiguous.
func shrinkFound(ctx context.Context, dir string, prep platform.Report, p schedule.Project,
	probes []bindings.Probe, br schedule.Browser, seed uint64, rec schedule.Record, diag *diagnosis,
	stdout, stderr io.Writer) (int, error) {

	// A SHRUNK DIAGNOSIS EXISTS ONLY IF THE SHRINK REACHES A VERIFIED FINAL
	// TRACE (R12 d4d-2). Every way out of this function that does not reach
	// one -- a refusal, an error, a gate that did not reproduce, a budget stop
	// -- leaves a reason, so the run says why there is no report rather than
	// substituting the walk (fable, coop r12.4/63).
	if diag != nil && !diag.full {
		defer func() {
			if !diag.wrote && diag.notWritten == "" {
				diag.notWritten = "the shrink did not reach a verified final trace, so there is no shrunk run to report"
			}
		}()
	}

	// THE BROWSER COMES TOO, and each candidate gets fresh sessions (issue
	// 124's deliverable 4). A finding the walk made through a page is
	// reproduced through a page; replaying it through the adapter's simulation
	// could fail to reproduce a defect that lived in the document, and the
	// shrink would report a seed it could not narrow. Fresh, because each
	// candidate's world is restored to the checkpoint and a session from the
	// last candidate carries cookies a vanished world issued.
	var reset func(context.Context) error
	budgetStage := "api"
	if br.Driver != nil {
		r, ok := br.Driver.(interface{ Reset(context.Context) error })
		if !ok {
			return 2, fmt.Errorf("the run's browser cannot reset its sessions between candidates, and " +
				"reusing them would replay each candidate with the last one's cookies")
		}
		reset = r.Reset
		// THE BROWSER STAGE'S BUDGET, where the walk drove a browser: its
		// candidates cost a session per actor, and the ruling makes that
		// budget the browser's own and declared (coop r9/204).
		if _, declared := prep.Platform.Stages["browser"]; declared {
			budgetStage = "browser"
		}
	}
	openedBefore, faultsBefore := 0, 0
	if o, ok := br.Driver.(driverCounts); ok {
		openedBefore, faultsBefore = o.Opened(), o.RunnerFaults()
	}
	budget := platform.DefaultShrinkCandidates
	if st, ok := prep.Platform.Stages[budgetStage]; ok {
		budget = st.ShrinkCandidates
	}

	// WHICH PROVIDER OWNS THE WORLD IS ONE QUESTION WITH TWO ASKERS NOW, so
	// the reading lives in soleProvider and this call site owns only its own
	// prefix and its own statuses. A shrink and a contention need the same
	// thing for different reasons -- one replays a failure on a world it can
	// put back, the other points N adapters at one world -- and two copies of
	// "more than one is a refusal" could have drifted apart.
	name, skip, refusal := soleProvider(prep, "the world a shrink replays in")
	if skip != "" {
		_, err := fmt.Fprintf(stdout, "shrink: NOT SHRUNK -- %s\n", skip)
		return 0, err
	}
	if refusal != "" {
		_, err := fmt.Fprintf(stdout, "shrink: REFUSED %s\n", refusal)
		return 1, err
	}

	prov, err := rollback.Open(name, rollback.Options{Dir: dir, Env: prep.Platform.Adapter.Env, ZoneEnv: prep.Platform.Adapter.ZoneEnv})
	if err != nil {
		// COULD-NOT-RUN: the provider IS registered and declared, and opening
		// it failed, which is the machine and not the document.
		return 2, fmt.Errorf("opening the rollback provider %q: %w", name, err)
	}
	// REMOVE THE WORLD AND NOT ONLY THE PROCESS (issue 88): Close stops the
	// system and leaves its directory by contract, so a run would leave one
	// world behind per shrink. The Close fallback stays for a provider that has
	// not grown the method.
	defer func() {
		if r, ok := prov.(interface{ RemoveWorld() }); ok {
			r.RemoveWorld()
		} else if c, ok := prov.(interface{ Close() }); ok {
			c.Close()
		}
	}()

	at, ae, refusal := providerAddress(prov, name, prep.Platform.Adapter.Env)
	if refusal != "" {
		_, werr := fmt.Fprintf(stdout, "shrink: REFUSED %s\n", refusal)
		return 1, werr
	}

	cp, err := prov.Checkpoint(ctx)
	if err != nil {
		return 2, fmt.Errorf("checkpointing the clean world of %s: %w", name, err)
	}
	defer func() { _ = prov.Discard(ctx, cp) }()

	// AND IT IS RESTORED WHEN THE SHRINK RETURNS, which nothing did. The
	// closure below names this world in the PROCESS environment -- `[adapter].env`
	// passes the variable through by name -- and the `Discard` above tears that
	// world down when the shrink ends, so the variable outlived what it named.
	// A STAGE RUNNING AFTER THE WALK then spawned an adapter that read a
	// live-looking address for a dead world: "connection refused".
	//
	// UNREACHABLE UNTIL 110, which is why it stood: the walk was the first
	// stage and only `concurrency` followed it, and that stage names its own
	// world before opening anything. 110's first item wires `fuzz`, which
	// Select orders after both, and its first session hit this (quill, measured
	// on examples/toy seed 2: api+fuzz refused, concurrency+fuzz clean, fuzz
	// alone clean -- the three runs that place it here rather than in
	// concurrencyStage, which carries the same leak and the same cure).
	//
	// CAPTURED BEFORE THE FIRST SET, because a LookupEnv inside the closure
	// would read back the value it just wrote.
	prior, hadPrior := os.LookupEnv(ae.AddrEnv())
	defer func() {
		if hadPrior {
			_ = os.Setenv(ae.AddrEnv(), prior)
			return
		}
		_ = os.Unsetenv(ae.AddrEnv())
	}()

	// THE ADDRESS IS RE-READ EVERY TIME, because a restore rebinds the port: a
	// session opened once and reused would be talking to a world that no longer
	// exists after the first candidate.
	sessionNow := func() (*wire.Session, error) {
		if err := os.Setenv(ae.AddrEnv(), at.Addr()); err != nil {
			return nil, fmt.Errorf("naming the provider's world in %s: %w", ae.AddrEnv(), err)
		}
		fresh, lerr := platform.Load(filepath.Join(dir, "platform.toml"), decl.TOML)
		if lerr != nil {
			return nil, lerr
		}
		return wire.Open(ctx, wire.Spawn{
			Command: fresh.Platform.Adapter.Command,
			Cwd:     dir,
			Env:     fresh.Platform.Adapter.Env,
		}, 0)
	}

	res, serr := shrink.Shrink(ctx, shrink.Request{
		Seed:  seed,
		Steps: rec.Steps,
		Kinds: kindsDrawn(rec.Steps),
		// THE WALK's WANT IS THE STATUTE's VERDICT, named as such now that a
		// stage can author one too (fable, coop rumor/1521). The reading is
		// unchanged -- StatuteVerdict carries the comparison that was in Once.
		Want:       shrink.StatuteVerdict{Finding: *rec.Finding},
		Provider:   prov,
		Checkpoint: cp,
		// NOTHING IS PROMOTED, AND THAT IS NOT AN OVERSIGHT. Request.SeedsFile's
		// own contract says an empty value "promotes nothing, which is what a
		// caller shrinking for a report rather than for a regression suite
		// wants" -- and `rumor run` is the report caller.
		//
		// DRIVEN BEFORE IT WAS DECIDED: passing the project's own path appended
		// `1  # bug` to examples/toy/seeds.lock on the first run of this
		// wiring. A plain run had edited the project's checked-in regression
		// suite as a side effect, with a comment reading `bug` beside entries
		// whose comments name the defect, the row and the invocation. Every
		// subsequent run would add another, and a seed nobody reviewed would be
		// replayed by the arm that re-runs every promotion.
		//
		// A PROMOTION IS A DECISION. The lock is the one artifact of a shrink
		// that gets checked in (ratchet's write-once point, coop r6/15), so
		// what goes in it is for whoever is adding to the suite -- not for
		// whatever happened to run last.
		SeedsFile:     "",
		MaxCandidates: budget,
		Replay: func(c context.Context, steps int, without []string) (shrink.Candidate, error) {
			if reset != nil {
				if rerr := reset(c); rerr != nil {
					return shrink.Candidate{}, fmt.Errorf("resetting the browser's sessions "+
						"before a candidate: %w", rerr)
				}
			}
			s, oerr := sessionNow()
			if oerr != nil {
				return shrink.Candidate{}, fmt.Errorf("re-opening the adapter on the "+
					"restored world: %w", oerr)
			}
			defer func() { _ = s.Close() }()

			// THE PROBER IS REBUILT ON THIS SESSION AND THAT IS NOT
			// BOOKKEEPING. A Prober holds the session it asks through, and the
			// walk's session is closed before the first candidate replays.
			// Carrying it over gave "write |1: file already closed" from the
			// first probe read -- a dead instrument reported as a failure to
			// reproduce, which makes every candidate look too small (R5.5, in
			// tests/shrink's own comment).
			proj := p
			if len(probes) > 0 {
				pr, qerr := quiesce.New(probes, s)
				if qerr != nil {
					return shrink.Candidate{}, fmt.Errorf("rebuilding the project's "+
						"prober on the candidate's session: %w", qerr)
				}
				proj.Prober = pr
			}
			// THROUGH THE WALK'S BROWSER WHERE THERE WAS ONE, which closes the
			// remainder this comment used to name (124 d4): the zero Browser
			// replays through the adapter, as every run without one always
			// has. No snapshots: a candidate is not a finding a reader keeps.
			f, ran, open, rerr := schedule.Replay(c, proj, s, schedule.Browser{Driver: br.Driver, Store: br.Store},
				seed, 1, steps, without)
			if rerr != nil {
				return shrink.Candidate{Steps: ran, PendingOpen: open}, rerr
			}
			// NO FINDING IS THE ZERO Finding AND NOT AN ERROR: schedule.Replay
			// returns a pointer so that "walked and found nothing" is
			// expressible, and shrink.Once compares `Defined` -- so the zero
			// value is exactly the shape it reads as "found none".
			if f == nil {
				return shrink.Candidate{Steps: ran, PendingOpen: open}, nil
			}
			return shrink.Candidate{Finding: *f, Steps: ran, PendingOpen: open}, nil
		},
	})
	if serr != nil {
		return 2, fmt.Errorf("shrinking seed %d: %w", seed, serr)
	}
	if _, err := io.WriteString(stdout, res.Render()); err != nil {
		return 2, err
	}
	// AND IT SAYS IT WENT THROUGH THE BROWSER, with the driver's own count
	// as the witness: the reduction's lines read the same whichever way the
	// candidates were replayed, so without this a shrink that quietly fell
	// back to the adapter would be indistinguishable. The count is the
	// driver's, not this function's, and a seed's candidates open the same
	// sessions every time, so the line is as replayable as the rest (D1).
	//
	// AND BESIDE IT, THE DRIVER'S OWN COUNT OF RUNNER FAULTS (fable's ruling at
	// coop rumor/2529). The shrink names each fault on its own line, and until
	// this the line was the only record: a test comparing two runs could not
	// tell a real stall from a printed claim of one. This figure is taken where
	// the fault is returned, upstream of every formatter, so a fault line with
	// a zero beside it is a printer's claim and a figure with no line is a fault
	// the printer dropped -- each refused by name (tests/run/diagnose_test.go).
	if o, ok := br.Driver.(driverCounts); ok {
		if _, err := io.WriteString(stdout, sessionsLine(o, openedBefore, faultsBefore)); err != nil {
			return 2, err
		}
	}
	if diag != nil && !diag.full {
		diagnoseShrunk(ctx, dir, p, probes, br, seed, prov, cp, *rec.Finding, res, sessionNow, reset, diag, stderr)
	}
	return 0, nil
}

// diagnoseShrunk writes the shrunk report: the shrink's verified final shape --
// its reduced length, with the kinds it removed -- replayed ONCE MORE through
// shrink.Once, so it is restored to the clean checkpoint and checked to still
// reproduce, with the recorders attached for this replay alone (rook, coop
// r12.4/62; fable /63). It prints nothing to stdout: the extra replay is a
// cost of --diagnose, never a change to what `rumor run` says.
func diagnoseShrunk(ctx context.Context, dir string, p schedule.Project, probes []bindings.Probe,
	br schedule.Browser, seed uint64, prov rollback.Provider, cp rollback.Checkpoint, want engine.Finding,
	res shrink.Result, sessionNow func() (*wire.Session, error), reset func(context.Context) error,
	diag *diagnosis, stderr io.Writer) {
	switch {
	// A RUNNER STOP COMES FIRST, because it leaves Stable false too and "the
	// gate did not reproduce" would then be a claim about a candidate nobody
	// judged (rumor#188).
	case res.RunnerStop != nil:
		diag.notWritten = "the shrink COULD NOT RUN " + res.RunnerStop.Candidate +
			": the driver stalled on it and on its one retry, so there is no shrunk run"
		return
	case !res.Stable:
		diag.notWritten = "the shrink's gate did not reproduce the finding (" + res.Why + "), so there is no shrunk run"
		return
	case res.Stopped:
		diag.notWritten = fmt.Sprintf("the shrink stopped at its budget of %d candidate(s) before a verified final trace, so there is no shrunk run", res.Budget)
		return
	}
	proj := p
	// replay is the shrink's verified final shape replayed once through
	// shrink.Once -- restored to the clean checkpoint and checked -- with the
	// given recorders attached for that replay alone. The report's replay and
	// d6's capture-off replay are this one call with different recorders, so
	// both sides of the reproduction check are the same proved trace, restored
	// the same way (ratchet, coop r12.6/33).
	replay := func(stamper schedule.Stamper, tr *wire.Transcript, attach, detach func()) (schedule.Record, shrink.Verdict, error) {
		var final schedule.Record
		v, err := shrink.Once(ctx, prov, cp, shrink.StatuteVerdict{Finding: want},
			func(c context.Context) (shrink.Candidate, error) {
				if reset != nil {
					if rerr := reset(c); rerr != nil {
						return shrink.Candidate{}, rerr
					}
				}
				s, oerr := sessionNow()
				if oerr != nil {
					return shrink.Candidate{}, oerr
				}
				defer func() { _ = s.Close() }()
				if len(probes) > 0 {
					pr, qerr := quiesce.New(probes, s)
					if qerr != nil {
						return shrink.Candidate{}, qerr
					}
					proj.Prober = pr
				}
				s.Transcribe(tr)
				attach()
				defer detach()
				r, rerr := schedule.ReplayRecord(c, proj, s, schedule.Browser{Driver: br.Driver,
					Recorder: stamper, Transcript: tr, Store: br.Store}, seed, 1, res.Reduction.Steps, res.Kinds.Removed)
				final = r
				if rerr != nil || r.Finding == nil {
					return shrink.Candidate{Steps: r.Steps, PendingOpen: r.PendingOpen}, rerr
				}
				return shrink.Candidate{Finding: *r.Finding, Steps: r.Steps, PendingOpen: r.PendingOpen}, nil
			})
		return final, v, err
	}
	final, v, err := replay(diag.stamps, diag.transcript, diag.pickUp, diag.putDown)
	switch {
	case err != nil:
		diag.notWritten = "the shrunk trace could not be replayed for the report: " + err.Error()
		return
	case !v.Reproduced:
		diag.notWritten = "the shrunk trace did not reproduce on the report's replay (" + v.Why + "), so it is not reported as shrunk"
		return
	}
	diag.meta.Mode = "shrunk"
	// THE REPRODUCTION CHECK (R12 d6 part 3): the same proved shape replayed
	// once more with capture OFF -- frameless and timed -- and compared with
	// the report's capture-on replay. A replay that could not run leaves the
	// cover "not checked", said on stderr; the report is written either way.
	offRec := &webdriver.Recorder{NoFrames: true}
	offStamps := &stepStamps{inner: offRec}
	offFinal, _, offErr := replay(offStamps, nil, func() { diag.attach(offRec) }, func() { diag.attach(nil) })
	if offErr != nil {
		_, _ = fmt.Fprintf(stderr, "run: the reproduction check did not run: the capture-off replay failed: %v\n", offErr)
	} else if cerr := diag.checkReproduction(dir, proj, final, offFinal, offRec, offStamps); cerr != nil {
		_, _ = fmt.Fprintf(stderr, "run: the reproduction check did not run: %v\n", cerr)
	}
	if werr := diag.write(dir, proj, final, stderr); werr != nil {
		diag.notWritten = werr.Error()
	}
}

// kindsDrawn is the action kinds a trace actually drew, in the order it drew
// them first.
//
// THE SHRINKER REMOVES KINDS AND CAN ONLY REMOVE WHAT WAS THERE. Handing it the
// project's whole weight table would have it try to drop kinds the trace never
// used, which costs a replay each and can remove nothing -- and a candidate
// that differs from its parent in no way is not a reduction.
//
// tests/shrink HAS THE SAME FUNCTION and that duplication is deliberate for now:
// this one is the product's, and a shared helper would put a test's convenience
// in the engine's path. If a third caller appears it belongs in internal/schedule
// beside the Step it reads.
func kindsDrawn(steps []schedule.Step) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range steps {
		if s.Kind == "" || seen[s.Kind] {
			continue
		}
		seen[s.Kind] = true
		out = append(out, s.Kind)
	}
	return out
}

// driverCounts is what the shrink reads from a browser driver to say what it
// did: the sessions it opened and the runner faults it returned, both the
// driver's own figures (internal/browser.Driver).
type driverCounts interface {
	Opened() int
	RunnerFaults() int
}

// sessionsLine is the shrink's line of the driver's own counts over the shrink:
// the sessions it opened and the runner faults it returned since before. THE
// SUBTRACTION IS HERE, not at the caller (quill, coop rumor/2558): the cell that
// holds this line drives the deltas, so a count pinned, reversed or swapped
// fails by name rather than being faithfully formatted.
func sessionsLine(o driverCounts, openedBefore, faultsBefore int) string {
	return fmt.Sprintf("shrink: replayed through the browser, %d session(s) opened, "+
		"fresh for every candidate, and %d runner fault(s) returned by the driver\n",
		o.Opened()-openedBefore, o.RunnerFaults()-faultsBefore)
}

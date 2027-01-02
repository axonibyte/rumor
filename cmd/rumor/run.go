package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	// webdriver, not browser: this file already has a `browser` local for the
	// handover, and cmd/rumor/browser.go names the import the same way for the
	// same reason.
	webdriver "forge.axonibyte.com/axonibyte/rumor/internal/browser"
	"forge.axonibyte.com/axonibyte/rumor/internal/concurrency"
	"forge.axonibyte.com/axonibyte/rumor/internal/decl"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/fuzz"
	"forge.axonibyte.com/axonibyte/rumor/internal/platform"
	"forge.axonibyte.com/axonibyte/rumor/internal/quiesce"
	"forge.axonibyte.com/axonibyte/rumor/internal/rollback"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/shrink"
	"forge.axonibyte.com/axonibyte/rumor/internal/stage"
	"forge.axonibyte.com/axonibyte/rumor/internal/store"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"

	// THE ONE SHIPPED ROLLBACK PROVIDER, imported for its registration.
	//
	// fable made this R5.3's first item at coop r5/58, from ibis's measurement
	// at r4/128: NOTHING in the binary imported internal/rollback or this
	// package, so rollback.Registered() was empty everywhere except those
	// packages' own test binaries -- and R5.3's shrink step cannot Open() a
	// provider that was never registered. toyrestart registers itself in
	// init(), so the import is the whole fix and it belongs where the run
	// lives: a run is what needs a clean world to shrink on.
	//
	// IT IS BLANK BECAUSE THE SIDE EFFECT IS THE POINT. A named import that
	// went unused would not compile, and routing a call through it to satisfy
	// the compiler would be a worse lie than the underscore.
	_ "forge.axonibyte.com/axonibyte/rumor/internal/rollback/toyrestart"
)

// defaultSteps is how many steps a run takes when nobody says.
//
// A NUMBER AND NOT A BUDGET: R15 owns budgets and R22 owns profiles with their
// seed counts. This is enough steps for a walk to reach a second creation and
// a precondition that only becomes true after one, which is what makes a run
// of the default length say anything at all.
const defaultSteps = 20

// findingStatus is the exit status a found bug reports.
//
// THREE, RULED BY fable AT coop r5/176, and the ground is a product choice
// rather than a claim about whose fault a bug is: this verb has four statuses,
// and the two outcomes the tool exists to tell apart never share a number.
//
// fable's earlier /170 ruled 1 because "the project is wrong, which is what a
// bug is", and withdrew that reason in its own words. Three things answer it.
// docs/contract.md draws the line the other way -- "the project is not wrong;
// its adapter is" -- so a fault elsewhere is not the project's fault.
// docs/vocabulary.md defines `bug` as a disagreement over claims that are
// HONEST, which makes it the system under test's. And this function already
// spends 1 on REFUSED two returns above where a finding lands (rook, r5/172):
// `return 1` appears exactly twice in this file, both immediately after
// `run: REFUSED`, so a finding at 1 could not be told from "I refused your
// project" by anything reading the status.
//
// IT IS AN ADDITION AND NOT A MOVE, which is why v0.1.28 stays a patch: no
// existing status changes meaning, and docs/release.md's rule is that
// additions are patches until 1.0 (fable, r5/176).
const findingStatus = 3

// runProject walks one project against its declared adapter.
//
// THE SEED IS PRINTED FIRST, ALWAYS, which is issue 72's first bullet: "one
// integer, printed first on every run, accepted back by `--seed`". It is
// printed BEFORE the adapter is spawned, so a run that dies in the handshake
// still tells the reader the one thing they need to replay it. A seed reported
// only on success would be missing from exactly the runs somebody wants to
// reproduce.
func runProject(dir string, seed uint64, haveSeed bool, steps int, profile string, opts runOpts,
	stdout, stderr io.Writer) int {
	if steps <= 0 {
		steps = defaultSteps
	}
	if !haveSeed {
		minted, err := schedule.Mint()
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "run: minting a seed: %v\n", err)
			return 2
		}
		seed = minted
	}
	if _, err := fmt.Fprintf(stdout, "run: seed %d\n", seed); err != nil {
		_, _ = fmt.Fprintf(stderr, "run: writing the seed: %v\n", err)
		return 2
	}

	prep, err := platform.Load(filepath.Join(dir, "platform.toml"), decl.TOML)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: reading platform.toml: %v\n", err)
		return 2
	}
	if !prep.OK() {
		for _, ref := range prep.Refusals {
			_, _ = fmt.Fprintf(stdout, "run: REFUSED %s\n", ref)
		}
		return 1
	}
	// THE STAGES ARE CHOSEN BEFORE ANYTHING RUNS (fable, coop rumor/1477). A
	// declared stage this build cannot run is a project error, and finding it
	// after a walk would mean reporting a run whose stage list was already
	// wrong. It is a REFUSAL and not a could-not-run: the project is wrong,
	// which is exit 1's meaning here.
	stages, _, serr := stage.Plan(prep.Platform, profile)
	if serr != nil {
		_, _ = fmt.Fprintf(stdout, "run: REFUSED %v\n", serr)
		return 1
	}

	brep, err := bindings.Load(filepath.Join(dir, "bindings.toml"), decl.TOML)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: reading bindings.toml: %v\n", err)
		return 2
	}
	if !brep.OK() {
		for _, ref := range brep.Refusals {
			_, _ = fmt.Fprintf(stdout, "run: REFUSED %s\n", ref)
		}
		return 1
	}
	statute, err := os.ReadFile(filepath.Join(dir, "statute.rego"))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: reading statute.rego: %v\n", err)
		return 2
	}

	// WHERE THIS RUN'S CLOCK BEGINS, resolved once (R7.5 D3's second half,
	// fable's ruling at coop r7/109 for the precedence and /111 for where the
	// effective value belongs). The level is kept because the record line below
	// names it: a reader who declared `[clock].start` and is watching a profile
	// override it cannot tell the two apart from the instant alone.
	clockStart, clockStartLevel := prep.Platform.ClockStartFor(profile, brep.Bindings.ClockStart)

	// AND THE SYSTEM UNDER TEST IS TOLD WHAT ZONE THE PROJECT DECLARES (R7.5
	// D4c; fable's ruling at coop rumor/1780, "the zone rides the PROFILE, not
	// the row"). The project names the variable in `[adapter].zone_env` and
	// this supplies the value from `[clock].zone` -- the shape a rollback
	// provider's address already has, where the provider names TOY_ADDR and
	// this file sets it with `os.Setenv(ae.AddrEnv(), at.Addr())`.
	//
	// WHY THE ENGINE AND NOT THE OPERATOR: a promoted seed names a profile and
	// a step count and nothing else, because seeds.lock's grammar carries no
	// env token and r7/109 keeps it that way. A row replayed from the file
	// alone would start a system configured for some other zone, and the walk
	// would report THAT disagreement rather than the defect the row names
	// (ibis, rumor/1777). Deriving the value from the same declarations the row
	// already names is what makes a replay reproduce the row.
	//
	// SET ONCE FOR THE VERB AND NOT PER SPAWN, which is the one way this
	// differs from the address: four sites in this command open an adapter --
	// the walk, the stage dispatch, the provider path and the shrink -- and the
	// project's zone is the same declaration for all of them. The address is
	// not: it changes with every world a restore starts.
	//
	// THE PRIOR VALUE IS RESTORED for the address's reason: a process-wide
	// variable left behind would reach every later spawn in this process.
	if ze := prep.Platform.Adapter.ZoneEnv; ze != "" && brep.Bindings.ClockZone != "" {
		prior, had := os.LookupEnv(ze)
		if serr := os.Setenv(ze, brep.Bindings.ClockZone); serr != nil {
			_, _ = fmt.Fprintf(stderr, "run: could not run: naming the project's zone in %s: %v\n",
				ze, serr)
			return 2
		}
		if had {
			defer func() { _ = os.Setenv(ze, prior) }()
		} else {
			defer func() { _ = os.Unsetenv(ze) }()
		}
	}

	p := schedule.Project{
		Statute: string(statute),
		Actions: brep.Bindings.Actions,
		Weights: prep.Platform.Weights,
		// THE POOL THIS PROFILE DRAWS, through the resolver and not the field
		// (fable, coop rumor/1660). Reading `.Venire` here would leave the
		// appended level with no reader in the product, which is the defect
		// this child has now found three times: a field every adapter writes
		// and nothing reads.
		Venire: prep.Platform.VenireFor(profile),
		Roles:  brep.Bindings.Roles,
		// THE OBSERVATIONS THE WALK MAKES (R5.5). A project declaring none is
		// walked as before, which is what keeps every pre-R5.5 fixture's
		// meaning.
		// THE OBSERVATIONS THIS PROFILE TAKES, through the resolver and not the
		// field (fable, coop rumor/1678), for the reason the line above gives for
		// the pool. A project declaring none is walked as before, which is what
		// keeps every pre-R5.5 fixture's meaning, and so is a project whose
		// observations no profile claims -- which is every project committed
		// before this ruling.
		Observations: schedule.ObservationsFor(prep.Platform, profile, brep.Bindings),
		// THE EVENTUAL TYPES, so the walk can judge a lagging observation as
		// `pending` instead of `bug` (R6.3). BOTH FORMS TRAVEL, the duration
		// one with its parsed nanoseconds: this comment said "only the quiesce
		// form is passed through with a zero bound" until R7.1 read it against
		// the code, and that stopped being true when rook fixed EventualOf to
		// carry the bound (coop rumor/1191, ratchet /1192). What keeps a
		// duration bound from being read as expired is engine.Judge's refusal,
		// not a truncation here -- which is the arrangement the old sentence
		// said it was avoiding.
		Eventual: schedule.EventualOf(brep.Bindings),
		// AND HOW OFTEN THE WALK RE-CHECKS WHAT IT HOLDS (R8/110): the
		// "selective WHEN (settling, periodic reconciliation)" that R5/152
		// deferred to the api-sim by name.
		//
		// READ FROM THE api STAGE'S OWN TABLE AND FROM NO OTHER, because the
		// walk IS the api stage. A project declaring `reconcile_every` under
		// [stages.concurrency] is declaring a period for a stage that does
		// not walk, and this line deliberately does not carry it there.
		//
		// A PROJECT WITHOUT THE KEY READS 0 -- a missing map entry is the zero
		// Stage -- and reconciles only after the last step, exactly as every
		// run did before this existed.
		//
		// RESOLVED THROUGH platform.ReconcileEvery AND NOT READ FROM THE STAGE
		// TABLE DIRECTLY, since fable's ruling at coop rumor/1619 gave the
		// period a profile level. This line used to be
		// `prep.Platform.Stages[stage.API].ReconcileEvery`, which is now one of
		// the two levels rather than the whole answer -- and a second reader
		// spelling the precedence its own way is how a tuned knob silently does
		// nothing, which is why there is exactly one resolver.
		ReconcileEvery: periodFor(prep.Platform, profile),
		// AND WHERE THIS PROJECT'S DEADLINES ARE READ (R7.4). `advance` lands
		// on these beside the live pending bounds; a project declaring none is
		// walked exactly as R7.3 left it.
		DeadlineInstants: brep.Bindings.DeadlineInstants,
		// CLOCK CONTROL IS THE `[clock]` TABLE BEING THERE (R7.1). The run may
		// hold a clock only where the project declares one, and internal/ledger
		// refuses a clock fact without it; the table's presence is the control.
		ClockControl: bindings.ClockControlled(brep.Bindings),
		// AND THE ZONE IT READS ITS INSTANT IN (R7.5). Carried straight
		// through like the form: internal/bindings has already refused a name
		// no zone database holds, and an absent or empty key is no zone, which
		// internal/schedule's resolver reads rather than this site.
		ClockZone: brep.Bindings.ClockZone,
		// AND THE INSTANT IT BEGINS AT (R7.5 D3's second half). Resolved HERE
		// and once, through the platform's own resolver -- profile, then
		// `[clock].start`, then the epoch -- so the walk is handed an
		// effective value and never a precedence to re-spell. That is
		// `ReconcileEvery`'s shape above and for its reason: a knob resolved
		// in two places is a knob that silently does nothing in one of them.
		ClockStart: clockStart,
		// AND R7.2's TYPED `form` SAYS HOW. It is carried straight through:
		// the parser has already refused a word that is neither form, and a
		// table that names NO form is refused by the walk, which is the reader
		// that knows which request it was about to send.
		ClockForm: brep.Bindings.ClockForm,
		// THE PROFILE THE READER ASKED FOR, which selects the weights table the
		// pool draws from. Empty is the default table, which is every run that
		// does not pass the flag -- so the control seeds are unaffected by the
		// flag existing.
		Profile: profile,
		// THE STAGE BEING RUN, which `[weights.stage.<name>]` is for and which
		// NOTHING SET until this dispatch existed. platform.Weights.Weight
		// skips the stage table entirely when the name is empty
		// (platform.go:112), and run.go never filled it -- so every
		// `[weights.stage.*]` override in any project was dead, the same shape
		// as the stages that were declared and never dispatched (my r8/6).
		// Measured before wiring it: ZERO projects in the tree declare one, so
		// setting it moves no weight and no recorded digest, which is the
		// control for this line.
		//
		// THE PROFILE STILL WINS OVER IT (platform.go:105-118), so a profile
		// naming a kind keeps its weight and the stage table is consulted only
		// for kinds the profile leaves alone.
		Stage: stages[0],
	}

	// A QUIESCE BOUND NOTHING CAN JUDGE IS A REFUSAL, NOT A QUIET RUN.
	//
	// ratchet drove the alternative at coop r6/8: a claim type bounded
	// `quiesce` with nothing supplying a quiesce answer holds a real
	// disagreement open for every pass -- the register keeps it, StillOpen
	// cannot see it because the query WAS re-asked, the walk never ends on a
	// `pending` -- and the run exits 0 on a disagreement. That is the one
	// outcome worse than a missed bug, and it is reachable today because the
	// untyped `[quiesce]` table parses.
	//
	// THE CONDITION IS STRUCTURAL AND NOT A SENTENCE ABOUT THIS BUILD (fable,
	// coop r6/12): it refuses when the project declares such a bound and the
	// PROBER SLOT IS NIL. R6.2 falsifies that by construction when it wires a
	// prober in, so the shutter removes itself; nothing here has to be
	// remembered and removed by hand, and a later reader checking whether the
	// window is shut reads a fact rather than a promise.
	//
	// IT IS A REFUSAL AND NOT A COULD-NOT-RUN: the PROJECT declares a bound
	// this build cannot judge, which is the project's own declaration being
	// unsatisfiable here, and docs/cli.md's 1 is "the project's own documents
	// are wrong".
	// R6.2 WIRED ONE, SO THE SHUTTER HAS REMOVED ITSELF -- and what is left is
	// narrower rather than gone. internal/quiesce implements the Prober slot,
	// built below from the probes the project declared, so "no prober is wired"
	// is no longer a thing this build can be. What remains unjudgeable is a
	// quiesce bound with NO PROBE DECLARED: there is nothing to ask, and
	// "quiet" over an empty set is a claim about nothing.
	//
	// IT DOES NOT TRUST validate TO HAVE RUN. That is arm 7b's refusal too, and
	// a run is not obliged to have been validated first -- which is the whole
	// reason this check is structural and here.
	var bounded []string
	for name, c := range brep.Bindings.Claims {
		if c.Bound == bindings.Quiesce {
			bounded = append(bounded, name)
		}
	}
	sort.Strings(bounded)
	if len(bounded) > 0 && len(brep.Bindings.Probes) == 0 {
		_, _ = fmt.Fprintf(stdout, "run: REFUSED the bounds on %s are `quiesce` and the project "+
			"declares no [[quiesce.probe]]; there is nothing to ask, so the bounds cannot be "+
			"judged\n", strings.Join(bounded, ", "))
		return 1
	}

	// THE STAGES RUN IN Select's ORDER, AND EACH ONE THE SELECTION NAMES IS
	// CONSUMED. Until 109 this read `Stage: stages[0]` and walked
	// unconditionally: the selection was a list, one element of it reached the
	// walk, and nothing read the rest -- so the first project to enable two
	// stages would have had one run and one silently dropped. The tripwire in
	// internal/stage exists for exactly that moment, and this is the change
	// that answers it rather than loosening it.
	//
	// THE WALK IS `api` AND IT RUNS ONLY WHEN `api` IS SELECTED. A project that
	// enables the concurrency stage alone gets its fan-out and no walk, which
	// is what selecting a stage means; before this, such a project would have
	// walked anyway and read as a run of something it had not asked for.
	ctx := context.Background()

	// EVERY SELECTED STAGE HAS A RUNNER, AND THAT IS CHECKED BEFORE THE FIRST
	// ONE RUNS. rook's finding at coop r8/67, taken: my first cut put the
	// no-case branch inside the loop, so a project declaring [api,
	// concurrency] against a build missing the concurrency case would have run
	// the whole walk and THEN reported a could-not-run. internal/stage's own
	// rule is the one that crosses -- "THE REFUSAL COMES BEFORE THE RUN ...
	// discovering it after a walk would mean reporting a run whose stage list
	// was already wrong" -- and the walk is the expensive half of exactly that
	// mistake. A pass over the selection first costs nothing and names EVERY
	// missing case rather than the first one reached.
	//
	// IT IS A COULD-NOT-RUN AND NOT A REFUSAL, which is the one place I did not
	// follow rook's wording. A stage marked runnable with no dispatch is THIS
	// BUILD being inconsistent with itself; docs/cli.md's 1 is "the project's
	// own documents are wrong", and a project that declared a stage this build
	// advertises as runnable has done nothing wrong. 2 is "what an observation
	// would have said is unknown", which is exactly the state.
	// ONE BROWSER FOR THE RUN, OWNED HERE -- ONCE THERE IS AN ADDRESS TO DRIVE
	// IT AT. fable's ruling
	// (coop r9/110) is that the stage owns the lifecycle and the walk is handed
	// what it drives through -- and the stages are independent closures in any
	// selected order, so a walk that ran before the `browser` stage would
	// otherwise be handed a driver nothing had started yet. Owning it for the
	// whole run is what makes "one context per actor" mean one browser session
	// per actor across the run rather than per stage.
	//
	// AND IT IS ASKED FOR, NOT ASSUMED, which is the cost lesson of this head's
	// predecessor: run 1109 died at the step's 1800s budget because the browser
	// was started on every run, and `tests/run` makes 55 of them. So one flag
	// means "this run uses a real browser" and governs both the stage's probe
	// and the walk's driving. WHETHER THAT BECOMES THE DEFAULT IS A MEASUREMENT
	// NOBODY HAS YET: the per-launch cost is 0.8-0.9s on two boxes, which does
	// not explain 1109's eleven minutes, and flipping a default on an
	// unexplained figure is what this phase has already paid for once.
	//
	// AND THE ADDRESS IS NOT THIS FUNCTION'S TO SUPPLY. A flow's `navigate`
	// resolves against the system's base URL, and the ADAPTER reports it on
	// describe (fable, coop r9/111, on the gap raised at rumor/1943): it is the
	// one thing that knows, having either started the system or been handed
	// TOY_ADDR. So the handover below carries a DRIVER AND NOTHING ELSE -- the
	// walk reads the base off the session it is already holding, and there is
	// no parameter here for a guessed host to travel in. An adapter that
	// reports no base is a named refusal at the walk, which is where a flow
	// that needs one finds out.
	var browser schedule.Browser
	var started *webdriver.Driver
	if opts.browserCheck {
		if b, drv, _ := browserDriver(); b != "" {
			d, derr := webdriver.Start(ctx, drv, b, !opts.headed)
			if derr != nil {
				// NOT A REFUSAL: a pair that will not start is this box being
				// short of something, and the browser stage reports it by name
				// with its own reason. The walk falls back to the adapter,
				// which is what every run did before this head.
				_, _ = fmt.Fprintf(stderr, "run: no browser for this run: %v\n", derr)
			} else {
				defer func() { _ = d.Close(context.WithoutCancel(ctx)) }()
				started = d
				browser = schedule.Browser{Driver: watchingDriver{d},
					SnapshotDir: opts.snapshots, Screenshots: opts.screenshots}
				// THE FLAG SAYS WHAT ITS CHECK CANNOT SEE, to the person who
				// asked for it (coop r9/191), and on stderr: it is about this
				// invocation, not the verdict, so it stays out of the stream
				// the control hashes.
				if opts.screenshots {
					_, _ = fmt.Fprintf(stderr, "run: %s\n", ScreenshotsHelp)
				}
			}
		}
	}

	// THE DIAGNOSIS IS MADE ONCE THE BROWSER IS KNOWN (R12 d4d): its recorder
	// rides the started driver, and a run whose browser would not start still
	// gets a report, which then says its steps were not recorded.
	var diag *diagnosis
	if opts.diagnose != "" {
		g, gerr := newDiagnosis(opts.diagnose, dir, stages, profile, seed, brep.Bindings.RedactionSensitive, started, opts.diagnoseFull)
		if gerr != nil {
			_, _ = fmt.Fprintf(stderr, "run: could not run: --diagnose: %v\n", gerr)
			return 2
		}
		g.pdf = opts.diagnosePDF
		diag = g
		// THE WALK CARRIES THE RECORDERS ONLY WHEN IT IS THE REPORTED RUN.
		// Shrunk, the report is of the shrink's final replay, and the walk
		// is not captured at all.
		if g.full {
			browser.Recorder, browser.Transcript = g.stamps, g.transcript
		}
	}

	// THE STORE IS OPENED ONCE, BEFORE ANY STAGE (R13 d2), so a store that
	// cannot be reached is a could-not-run before the first step rather than a
	// fault at the first direct read. The DSN comes from the VARIABLE
	// [store].dsn_env names and never from the tree; neither the DSN nor the
	// variable's value is printed, because an error is what reaches a
	// transcript.
	if st := prep.Platform.Store; st != nil {
		dsn := os.Getenv(st.DSNEnv)
		if dsn == "" {
			_, _ = fmt.Fprintf(stderr, "run: could not run: platform.toml's [store] names %s for "+
				"its DSN, and %s is unset or empty\n", st.DSNEnv, st.DSNEnv)
			return 2
		}
		opened, serr := store.Open(ctx, st.Driver, dsn)
		if serr != nil {
			_, _ = fmt.Fprintf(stderr, "run: could not run: %v\n", serr)
			return 2
		}
		defer func() { _ = opened.Close() }()
		browser.Store = opened
	}

	runners := map[string]func() int{
		stage.API: func() int {
			return walkStage(ctx, dir, prep, brep.Bindings.Probes, p, clockStartLevel, browser,
				seed, steps, diag, stdout, stderr)
		},
		stage.Concurrency: func() int {
			return concurrencyStage(ctx, dir, prep, brep.Bindings, seed, profile, stdout, stderr)
		},
		stage.Fuzz: func() int {
			return fuzzStage(ctx, dir, prep, brep.Bindings, profile, stdout, stderr)
		},
		// R9.1b's second head. It takes the ctx head 1 said would arrive with
		// the driver, and it starts one ONLY when asked: `--browser-check` is a
		// launch per run, and this stage drives no flow yet. The run's flags
		// reach it because headless-or-headed is a property of the RUN and not
		// of the project -- the same bindings run headless in CI and headed on
		// a desk.
		stage.Browser: func() int {
			return browserStage(ctx, brep.Bindings, opts, stdout, stderr)
		},
	}
	if noRunner := missingRunners(stages, runners); len(noRunner) > 0 {
		_, _ = fmt.Fprintf(stderr, "run: could not run: the stage(s) %s are marked runnable and "+
			"this dispatch has no case for them, so the selection %s could not be taken: nothing "+
			"ran, rather than a walk whose stage list was already wrong\n",
			strings.Join(noRunner, ", "), strings.Join(stages, ", "))
		return 2
	}

	// THE STATUSES ACROSS STAGES, RANKED, and the ranking is shrinkFound's
	// reasoning one tier up -- with the order I got WRONG first, caught by two
	// arms that were already in the tree.
	//
	// A FINDING OUTRANKS EVERYTHING, including a later stage's refusal. My
	// first cut returned 1 the moment any stage refused, which took the walk's
	// finding away: TestTwoDeclaredRollbackProvidersRefuseTheShrink and
	// TestASurfaceRefusalReachesStdoutAndKeepsTheFindingsStatus both failed
	// with "exit 1, want 3: a shrink refusal does not overturn the finding",
	// over a run whose walk had printed `run: FOUND bug after step 4` and whose
	// concurrency stage then refused the same bad [[rollback]] declarations the
	// shrink had. Those arms were written for the SHRINK's refusal and their
	// words held one tier up the moment a second stage could refuse: a gate
	// reading the 1 would lose a finding the tool exists to catch. The project
	// being wrong does not unfind a bug.
	//
	// A REFUSAL STILL STOPS THE STAGES AFTER IT, because they would be run
	// against the same wrong declaration -- it just no longer decides the
	// status on its own. It prints either way, so the reader is told.
	//
	// AND A REFUSAL OUTRANKS A COULD-NOT-RUN when there is no finding: the
	// project's own documents being wrong is a specific, actionable statement
	// the stage made, where a could-not-run is the machine. Both print.
	found, refused, couldNotRun := false, false, false
	for _, name := range stages {
		switch runners[name]() {
		case 1:
			refused = true
		case findingStatus:
			found = true
		case 2:
			couldNotRun = true
		}
		if refused {
			break
		}
	}
	if refused && !found {
		return 1
	}
	if found {
		return findingStatus
	}
	if couldNotRun {
		return 2
	}
	return 0
}

// missingRunners is the selected stages this dispatch has no case for, in the
// selection's order.
//
// IT IS A FUNCTION SO THE PASS HAS AN ARM. No build can reach the branch that
// reads it -- internal/stage's tripwire fails the moment a stage is marked
// runnable without a case here, which is the whole point of that arm -- so the
// refusal itself is armed by nothing and says so. What IS armable is the
// selection: that it names EVERY missing stage rather than the first one
// reached, and that it names none when every stage has a runner. A map lookup
// written inline would have left even that unexercised.
func missingRunners(stages []string, runners map[string]func() int) []string {
	var out []string
	for _, name := range stages {
		if _, ok := runners[name]; !ok {
			out = append(out, name)
		}
	}
	return out
}

// walkStage is the `api` stage: the walk `rumor run` has always taken, with its
// trace, its finding, its shrink and its quiesce lines.
//
// IT IS A FUNCTION BECAUSE THE DISPATCH HAS A SECOND CASE NOW. Through 108 this
// was the body of runProject and the only thing a run could do, so a stage
// selection that did not name `api` had nowhere to be read. Nothing in it
// changed when it moved: the same output on the same seeds, which is the
// property the refactor is answerable for and the one measured before it was
// committed.
// clockStartLevel TRAVELS WITH THE INSTANT rather than being re-derived here
// (R7.5 D4c). `p.ClockStart` is the effective value and the level is the
// precedence's other half; deriving it from the value would be a second
// resolver, which is the thing internal/platform.ClockStartFor exists to
// prevent -- and the shape this file warns about one field up, where a knob
// resolved in two places silently does nothing in one of them.
func walkStage(ctx context.Context, dir string, prep platform.Report, probes []bindings.Probe,
	p schedule.Project, clockStartLevel platform.ClockStartLevel, br schedule.Browser,
	seed uint64, steps int, diag *diagnosis, stdout, stderr io.Writer) int {

	sess, err := wire.Open(ctx, wire.Spawn{
		Command: prep.Platform.Adapter.Command,
		Cwd:     dir,
		Env:     prep.Platform.Adapter.Env,
	}, 0)
	if err != nil {
		// COULD-NOT-RUN AND NEVER A REFUSAL: "the project is not wrong; its
		// adapter is" (docs/contract.md:57).
		_, _ = fmt.Fprintf(stderr, "run: could not run: %v\n", err)
		adapterLastWords(stderr, "run", err, prep)
		return 2
	}
	defer func() { _ = sess.Close() }()
	if br.Transcript != nil {
		sess.Transcribe(br.Transcript)
	}

	// THE PROBER IS BUILT HERE AND NOT ABOVE because it asks the ADAPTER: a
	// probe is an `observe` with source `direct`, so it needs the session, and
	// the session is what the lines above just opened.
	//
	// A MALFORMED PROBE IS A REFUSAL AND NOT A COULD-NOT-RUN: the project
	// declared a probe with no timeout, an unknown kind or a `query` on a kind
	// that does not read one, which is the project's own document being wrong
	// -- validate's 7c, 7d and 7e by name, re-checked here because a run need
	// not have been validated.
	if len(probes) > 0 {
		pr, qerr := quiesce.New(probes, sess)
		if qerr != nil {
			_, _ = fmt.Fprintf(stdout, "run: REFUSED %v\n", qerr)
			return 1
		}
		p.Prober = pr
	}

	rec, werr := schedule.Walk(ctx, p, sess, br, seed, steps, 1)
	// THE RECORD IS PRINTED EVEN WHEN THE WALK STOPPED EARLY, because the
	// steps it did take are what a reader needs to see where it stopped.
	for _, s := range rec.Steps {
		kind := s.Kind
		if kind == "" {
			kind = "(nothing applicable)"
		}
		mark := ""
		if s.Planted {
			mark = " PLANTED"
		}
		// AND WHERE THE SYSTEM DECLINED (R7.4). A refused step appends no
		// claim, so without this line the trace shows a draw with no handle
		// and no effect and a reader cannot tell it from a step that minted
		// nothing -- a tell, or an inapplicable kind. The REASON rides along
		// because it names the action, the declared key and what came back,
		// which is what the reader would otherwise go to the adapter's log
		// for.
		if s.Refused != "" {
			mark = " REFUSED: " + s.Refused
		}
		// WHAT THE STEP WAS ABOUT, where it consumed anything. A trace showing
		// only what a step CREATED cannot tell two joins of different events
		// apart, which is exactly the difference a reader is looking for when a
		// walk goes wrong. Omitted where nothing was consumed rather than
		// printed empty, so the common line stays short.
		used := ""
		if len(s.Used) > 0 {
			used = fmt.Sprintf(" <- %v", s.Used)
		}
		// AND WHO WAS TOLD, for a step that told somebody. A tell mints no
		// handle and consumes none, so without this the line reads
		// `member_1 tell []` and the drill cannot see whether the actor that
		// joined was the actor that was told.
		if s.Hop != "" {
			used = fmt.Sprintf(" -> %s", s.Hop)
		}
		// AN EMPTY HANDLE LIST IS OMITTED rather than printed as `[]`: a step
		// that minted nothing is a telling step, and `tell [] -> guest_1` reads
		// as a list that failed to fill rather than one there was never
		// anything to put in.
		minted := ""
		if len(s.Handles) > 0 {
			minted = fmt.Sprintf(" %v", s.Handles)
		}
		if _, err := fmt.Fprintf(stdout, "run: %3d %s %s%s%s%s\n",
			s.N, s.Actor, kind, mark, minted, used); err != nil {
			_, _ = fmt.Fprintf(stderr, "run: writing the trace: %v\n", err)
			return 2
		}
	}
	if werr != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: %v\n", werr)
		return 2
	}
	// THE DIAGNOSIS IS WRITTEN FROM THE WALK, before the shrink (R12 d4d-1),
	// and then the recorder is detached from the driver: the shrink's
	// candidates replay through the browser and would otherwise be captured
	// too, writing frames the report never names (measured: frames/0006-...
	// appeared unindexed with putDown removed). The walk's stamps and
	// transcript need no clearing -- once detached, a stamp moves nothing,
	// and the transcript rides only the walk's own session. A report asked
	// for and not written is said on stderr and never exits 0.
	if diag != nil && diag.full {
		if err := diag.write(dir, p, rec, stderr); err != nil {
			diag.notWritten = err.Error()
		}
		diag.putDown()
	}
	// A FINDING IS THE RUN'S PRODUCT, AND THE VERB HAS TO SAY SO. The walk
	// carries the first `bug` and the step it came after (fable, coop r5/152
	// ruling 2), and until now `cmd/` read NEITHER field -- zero hits, ibis at
	// coop main/149. A found bug therefore printed as a slightly short trace
	// with a clean verdict and exit 0: the one outcome this tool exists to
	// produce, reported as nothing having happened. Measured before the fix on
	// examples/toy, where seeds 6, 7 and 4242 each stop early on a finding and
	// all three exited 0.
	//
	// IT IS PRINTED BEFORE THE VERDICT because the verdict is the last line of
	// every run and the finding belongs beside the step that produced it, which
	// the trace shows directly above.
	if rec.Finding != nil {
		// THE ATTRIBUTION IS PART OF THE IDENTITY, which is why it is on this
		// line and not inferred from the trace: "two findings are the same when
		// the rule that fired, the finding's value, its attribution
		// (`rests_on_planted`) and its kind all agree" (docs/design.md), and
		// this line carries those four plus the step, which is the FIVE a
		// control compares (fable, coop rumor/1039). `bug` resting
		// on a planted claim is the engine catching a LIE rather than the
		// system under test being wrong. A statute that declares no such rule
		// says so in that word: the attribution is then UNKNOWN, and printing
		// `false` for it would assert the one thing nothing measured.
		rests := "undeclared"
		if v, ok := rec.Finding.Rules[engine.AttributionRule]; ok {
			rests = fmt.Sprintf("%v", v)
		}
		// AND THE KIND, WHERE THE VOCABULARY GIVES THE FINDING ONE. `stale` is
		// a `bug` whose kind says why it is one -- a pending past its bound --
		// so it is named at the point the value is named and the status stays
		// 3: a stale is a finding, not a refusal (fable, coop breakout-r6/0
		// ruling 2). A finding the statute produced on its own carries no kind
		// and this adds nothing to its line, which is why examples/toy's output
		// is unchanged: nothing in the toy is eventual yet.
		// THE FINDING SAYS ITSELF, kind included. This composed the kind by
		// hand at R6.1, which is the defect engine.Finding.Says's own comment
		// warns about -- "each consumer fixing its own print leaves the next
		// one to rediscover it" -- with this as the third consumer. fable ruled
		// it into Says at coop r6/15 so the shrink trace and the promoted
		// comment carry what the comparator compares; the wording here is
		// unchanged because Says took this line's own.
		if _, err := fmt.Fprintf(stdout, "run: FOUND %s after step %d -- %s, %s %s\n",
			rec.Finding.Says(), rec.FoundAt, rec.Finding.Rule,
			engine.AttributionRule, rests); err != nil {
			_, _ = fmt.Fprintf(stderr, "run: writing the finding: %v\n", err)
			return 2
		}
		// AND THE OVERLAY'S REASON, ON ITS OWN LINE, WHERE THE ENGINE WROTE ONE.
		//
		// R6.2's `quiesce_timeout` needs this and D5 asks for it by name: "the
		// never-quiet one ends in the timeout finding ... hang report WRITTEN".
		// The report says which probe did not read quiet, its declared timeout,
		// how many times it was asked and over what span -- none of which fits
		// the FOUND line's shape, and all of which is what a reader does next.
		//
		// IT IS NOT SPECIAL-CASED TO THAT FINDING, deliberately: `stale` has
		// carried a Reason since R6.1 locating what was late, and nothing
		// printed it either. A finding whose reason the engine wrote and the
		// command swallowed is the struct-holds-what-the-caller-needs shape
		// rook named at coop r5/204, and it was live here for two findings.
		if rec.Finding.Overlay != nil && rec.Finding.Overlay.Reason != "" {
			if _, err := fmt.Fprintf(stdout, "run:   %s\n", rec.Finding.Overlay.Reason); err != nil {
				_, _ = fmt.Fprintf(stderr, "run: writing the finding's reason: %v\n", err)
				return 2
			}
		}
		// AND THE PAGE, WHERE A BROWSER DROVE THE STEP (issue 124's
		// deliverable 2): the files kept under --snapshots, named relative to
		// it, or that none was kept. Relative and clock-free, so two attempts
		// of one seed print the same stanza whichever directory they wrote to
		// (rook, coop r9/196). A run no browser drove has no page and no line.
		for _, st := range rec.Steps {
			if st.N == rec.FoundAt && st.Snapshot != "" {
				if _, err := fmt.Fprintf(stdout, "run:   snapshot -- %s\n", st.Snapshot); err != nil {
					_, _ = fmt.Fprintf(stderr, "run: writing the snapshot line: %v\n", err)
					return 2
				}
			}
		}
		// AND THE CLOCK-DERIVED HALF ON STDERR, NEVER BESIDE THE VERDICT. The
		// comment above still describes the report, but one sentence of it
		// moved: "how many times it was asked and over what span" is written by
		// the CLOCK, and two attempts of one seed gave "343 time(s) over
		// 2.002s" and "340 time(s) over 2.005s". fable's ruling 2 (coop r6/78)
		// requires those two attempts to be byte-identical, so a measurement on
		// stdout would make D1 unreachable for every run that ends on a
		// timeout. It is not dropped -- the ask count against the declared
		// cadence is what shows a probe was really being asked -- it is printed
		// where the adapter's own timings already go.
		if hm, ok := p.Prober.(interface{ HangMeasured() string }); ok && hm.HangMeasured() != "" {
			_, _ = fmt.Fprintf(stderr, "run: quiesce probes %s\n", hm.HangMeasured())
		}

		// AND THE FAILURE IS SHRUNK, which is the line internal/shrink was
		// built for and never had. R6.4's first commit (fable, coop r6/146):
		// the shrinker was in no binary's dependency closure, so the whole
		// package, the replay written to feed it and the rollback trait were
		// built and unreached. A reader of a found bug wants the smallest trace
		// that still finds it, and a gate cannot drive a reduction the product
		// cannot perform.
		//
		// THE SESSION IS CLOSED FIRST, by the defer above this function's walk,
		// and the shrink opens its own against the PROVIDER's world -- which is
		// why this sits after the walk's output rather than beside it.
		//
		// A SHRINK REFUSAL DOES NOT OVERTURN THE FINDING, and that is a
		// decision with a reason: the run exits with the finding's status
		// either way, because a project's rollback declarations being wrong
		// does not make a found bug unfound, and a gate reading the refusal's 1
		// would lose a finding it exists to catch. The refusal prints, so the
		// reader is told why there is no minimal trace.
		if st, serr := shrinkFound(ctx, dir, prep, p, probes, br, seed, rec, diag, stdout, stderr); serr != nil {
			_, _ = fmt.Fprintf(stderr, "run: could not shrink: %v\n", serr)
			adapterLastWords(stderr, "run", serr, prep)
			_ = st
		}
	}

	// AND EVERY FINDING THE WALK DID NOT STOP FOR, ONE LINE EACH (issue 125's
	// deliverable 2; fable's ruling at coop r9/319). It names the kind, the
	// actor and the step, because v9 requires a page_fault to name all three,
	// and it is printed BEFORE the exit so a reader holding the binary and no
	// toolchain sees what the record's field holds.
	//
	// IT IS AFTER THE STOPPER'S BLOCK ON PURPOSE: a run with both exits 3 and
	// the verdict names the STOPPER first, which is the finding that ended the
	// walk and the one a shrink reduces.
	//
	// "the walk continued" IS PART OF THE LINE, not a comment about it: the
	// whole of this word's difference from `ui_timeout` is that the run went
	// on afterwards, and a reader seeing FOUND twice needs to know which one
	// stopped it.
	if err := writeWalked(stdout, rec); err != nil {
		_, _ = fmt.Fprintf(stderr, "run: writing a non-stopping finding: %v\n", err)
		return 2
	}
	// THE SESSION COUNT IS IN THE VERDICT for the provider count's reason: a
	// token is acquired at first use and reused after, so a holder that
	// re-acquired every step would send identical requests and the difference
	// would be invisible to a reader. The number makes it readable.
	// AND THE OBSERVATION COUNT, for the same reason one layer on (R5.5): a
	// walk that observed NOTHING and a walk whose observations all agreed are
	// the same five lines of trace, and the first has asked the system no
	// question at all. A reader cannot tell them apart without this number.
	// AND HOW MANY STEPS WENT THROUGH `flow` (R9.1's H2), PRINTED AT ZERO TOO.
	// The clause is the observable the part-four arm needs -- a flow that
	// completed first time is otherwise indistinguishable from an execute here.
	//
	// IT WAS OMITTED AT ZERO FOR ONE DRAFT, to hold the toy's three control
	// digests still, and rook named that as the shape THIS TREE ALREADY
	// REFUSES three files away (coop r9/50): tests/run's
	// TestTheReportSaysNoneRatherThanNothing exists because "a skip list
	// omitted when there is nothing to say cannot be told from a build that
	// never learned to report one, which is the shape that let `fuzz` ship
	// known, unrunnable and declared by nobody". `0 step(s) through flow`
	// omitted reads identically to a build that never counted them.
	//
	// THE DIGESTS MOVE AND THAT IS THE CHEAPER HALF: nothing in this tree pins
	// them -- no gate, no lock file, and tools/d4control.py compares two trees
	// relatively rather than against a constant -- so the cost is republishing
	// three figures, against permanently losing the difference between a zero
	// and a build that cannot count.
	flows, drivenHere := 0, 0
	for _, st := range rec.Steps {
		if st.Flow {
			flows++
		}
		// AND HOW MANY OF THEM A REAL BROWSER DROVE, counted separately
		// because the two are different facts as of R9.1b: every flow before
		// this head went through the adapter, so one count said both things and
		// now it cannot. A reader of a run with the flow count alone cannot
		// tell a page from a simulation of one.
		//
		// PRINTED AT ZERO TOO, for the reason the paragraph above gives about
		// the flow count itself: an omitted zero reads exactly like a build
		// that never learned to count, and that is the shape that let `fuzz`
		// ship known, unrunnable and declared by nobody.
		if st.FlowBrowser {
			drivenHere++
		}
	}
	if _, err := fmt.Fprintf(stdout,
		"run: %s -- seed %d, %d step(s), %d handle(s), %d session(s), "+
			"%d observation(s) of which %d read from the page, %d read from the store, %d step(s) through `flow`, "+
			"%d through a real browser; %d rollback provider(s) registered\n",
		filepath.Base(dir), rec.Seed, len(rec.Steps), len(rec.HandleSequence()),
		rec.Sessions, rec.Observations, rec.BrowserObservations, rec.StoreObservations, flows, drivenHere,
		len(rollback.Registered())); err != nil {
		_, _ = fmt.Fprintf(stderr, "run: writing the verdict: %v\n", err)
		return 2
	}
	// AND WHERE ITS CLOCK BEGAN, beside the `set` the first seal issued
	// (fable, coop r7/111: "the effective value with its level belongs where
	// the run resolves it -- the record line at the first seal").
	//
	// PRINTED ONLY WHERE A START IS DECLARED, and that narrowing is deliberate
	// and bounded: a run whose start resolves to the EPOCH is every run this
	// tool made before R7.5, and a line saying so on each of them would move
	// every recorded figure taken from a clocked run's stdout while telling a
	// reader nothing. It would also contradict tests/clock's own subject --
	// "declaring a clock adds facts and changes nothing else" -- for a project
	// that declares `[clock]` and no start. So the line appears exactly where
	// there is an instant to report.
	if clockStartLevel != platform.ClockStartEpoch {
		where := "[clock].start"
		if clockStartLevel == platform.ClockStartFromProfile {
			where = "[profiles." + p.Profile + "].clock_start"
		}
		if _, err := fmt.Fprintf(stdout,
			"run:   clock -- starts at %dns from %s, which the first seal set\n",
			p.ClockStart, where); err != nil {
			_, _ = fmt.Fprintf(stderr, "run: writing the clock line: %v\n", err)
			return 2
		}
	}
	// AND WHAT THE RUN DID WITH ITS PENDINGS, which fable ruled a line of the
	// product at coop r6/92 on rook's rumor/1071: clause 3 of the control is
	// "no trailing pending", and it had no reader outside this repository's own
	// tests. rook measured that exactly: the record carried PendingOpen and the
	// run never printed it, so "a trailing pending is computed and never leaves
	// the process" -- the gate had no instrument and only the author could see
	// it. A control clause whose only reader is a test is the dead-region shape
	// one layer out.
	//
	// IT IS PRINTED EVEN WHEN NOTHING WAS RECONCILED, because zero is the
	// answer the gate is checking for. A line that appeared only on a non-empty
	// reconciliation would make "clean" and "not printed" the same observation,
	// which is the absence-is-not-evidence shape this project keeps finding.
	//
	// THE VERDICTS ARE SORTED BY THE WALK and carry no clock, so this line is
	// byte-identical across two attempts of a seed as D1 requires.
	// "DID NOT RUN" AND "RAN, FOUND NOTHING" ARE NOW TWO SENTENCES, which is
	// D6's first half. rook drove it against v0.1.37 (coop rumor/1223) and
	// could not answer it: this read `nothing to reconcile` in THREE
	// different states -- no probes declared at all, probes that never read
	// quiet, and probes that read quiet over nothing pending -- so the only
	// evidence for the condition could not distinguish the condition.
	//
	// THE UNASKED CASE IS NAMED FIRST because it is the one a reader is most
	// likely to mistake for a clean result: a project with no [quiesce]
	// block reconciles nothing, and said so in the same words as a project
	// whose probes went quiet with nothing outstanding.
	//
	// AND THE NOT-QUIET CASE NAMES THE PROBES, from Prober.Hang(), which the
	// type documents as the clock-free half of its report and therefore safe
	// where the control reads; HangMeasured() is the half that must not come
	// here, and does not.
	reconciled := "every probe read quiet and nothing was pending"
	switch {
	case !rec.QuiesceAsked:
		reconciled = "no quiesce probes are declared, so nothing was asked and nothing reconciled"
	case !rec.QuiesceQuiet:
		reconciled = "did NOT reconcile: no probe read quiet"
		if rec.QuiesceProbes != "" {
			reconciled += " -- " + rec.QuiesceProbes
		}
	case len(rec.Reconciled) > 0:
		reconciled = strings.Join(rec.Reconciled, ", ")
	}
	if _, err := fmt.Fprintf(stdout, "run:   quiesce -- %d pending(s) open at the end; "+
		"reconciliation: %s\n", rec.PendingOpen, reconciled); err != nil {
		_, _ = fmt.Fprintf(stderr, "run: writing the quiesce line: %v\n", err)
		return 2
	}
	// AND THE PERIODIC HALF, which until this line had NO READER IN THE
	// PRODUCT AT ALL. rook drove D11 at coop r8/116 and found `rec.Settled`
	// referenced zero times outside internal/schedule -- the line above joins
	// `Reconciled` and nothing else -- and fable ruled at rumor/1610 that a
	// field no product path emits is a PERMISSION rather than an occurrence.
	// Six test arms asserted on the field and made it look reached; a suite is
	// not a consumer, which is the clear's first question now.
	//
	// IT IS A SECOND LINE AND NOT A CLAUSE OF THE FIRST, because the two
	// reconciliations are two events: Settled's own comment refuses to fold
	// periodic verdicts into `Reconciled` on the ground that it would change
	// what every existing reader of that field means, and appending them to
	// that field's SENTENCE would do the same thing to every reader of the
	// line.
	//
	// THE FOUR STATES ARE FOUR SENTENCES, for D6's reason one field over: the
	// period never came due, it came due and the pass did not run, it ran and
	// held no work, and it reached verdicts were one silence before, and rook's
	// null result over 8 seeds could not say which of them it was.
	//
	// THE NUMBERS ARE PRINTED RATHER THAN A CAUSE NAMED. due > passes can only
	// be a stopped walk or a project with no prober, by the walk's own guard,
	// and this line has the counts and not the reason -- so it states the
	// difference and leaves the diagnosis to the reader who also has the
	// finding line two lines up.
	//
	// CLOCK-FREE AND IN STEP ORDER, so D1's byte-identical-attempts property
	// holds over it exactly as it does over the line above.
	// THE THREE NUMBERS ARE UNCONDITIONAL AND THE VERDICT CLAUSE VARIES, and
	// the first shape here had it the other way round -- four whole sentences,
	// one per state. Driven at 12 steps on seed 42 with a period of 4, the
	// shortfall sentence won the switch and printed "due at 1, ran 0" while
	// saying NOTHING about what the passes that did run had found, because the
	// branch that reports verdicts sat below it. A sentence per state loses a
	// state's facts the moment two states overlap, and these overlap: a walk
	// can skip one pass, run another, and have that one reach a verdict.
	settled := "no period is declared, so the walk reconciled only at the end"
	if rec.SettleEvery > 0 {
		settled = fmt.Sprintf("declared every %d step(s), due at %d, ran %d",
			rec.SettleEvery, rec.SettleDue, rec.SettlePasses)
		switch {
		case len(rec.Settled) > 0:
			settled += ": " + strings.Join(rec.Settled, ", ")
		case rec.SettlePasses > 0:
			settled += ": no pass held work to re-ask"
		case rec.SettleDue == 0:
			settled += ": the period never came due in this walk"
		default:
			// THE DISJUNCTION IS LEFT STANDING rather than resolved here. By
			// the walk's own guard a due pass is skipped for a stopped walk or
			// an absent prober, and the run line two lines up names a finding
			// when there is one -- so a reader has what they need and this
			// line does not guess. Resolving it would mean reading
			// QuiesceAsked as "a prober exists", which is that field's
			// documented meaning one step bent.
			settled += ": every pass was skipped, by a stopped walk or a project with no probe"
		}
	}
	if _, err := fmt.Fprintf(stdout, "run:   settling -- %s\n", settled); err != nil {
		_, _ = fmt.Fprintf(stderr, "run: writing the settling line: %v\n", err)
		return 2
	}
	// AND EACH PENDING'S LIFE, which is what D1 and both of D3's clearing
	// paths read. rook's gate verdict (coop rumor/1223) drove them against
	// v0.1.37 and reached none: the walk computed a per-step verdict that can
	// say "pending", and the run printed a COUNT of what was left open and
	// nothing about what happened to the rest. "Held at step 3 and cleared"
	// and "never held one" were the same output, so the clearing paths had no
	// witness outside a debugger.
	//
	// ON STDOUT AND NOT A FILE, deliberately. A --out would put the evidence
	// somewhere the control does not hash, which is how PendingOpen came to
	// be computed and never read; these lines go in the stream the control
	// compares, so a change to them moves a digest and a reader is told.
	//
	// EACH LINE IS CLOCK-FREE AND THE SET IS SORTED, so D1's "two attempts of
	// one seed are byte-identical" holds over them.
	for _, pending := range rec.Pendings {
		if _, err := fmt.Fprintf(stdout, "run:   pending -- %s\n", pending); err != nil {
			_, _ = fmt.Fprintf(stderr, "run: writing a pending's line: %v\n", err)
			return 2
		}
	}
	// EXIT 3 AND NOT 1. A refusal (1) means the PROJECT is wrong and its
	// reader fixes their declarations; a finding means the SYSTEM UNDER TEST is
	// wrong and its reader fixes their application. Folding the product into
	// the refusal status would make those two indistinguishable to anything
	// reading the exit code, which is every CI step that will ever run this
	// verb -- and "your project is malformed" is the reading a green-seeking
	// pipeline would act on. could-not-run (2) still outranks both: when the
	// run could not finish, what an observation would have said is unknown.
	// EITHER FIELD IS A FINDING, AND BOTH EXIT 3 (fable's ruling, coop r9/316).
	// cli.md's table says 3 is "a bug was found" and 0 is "the walk completed
	// and no observation found a bug" -- neither word is "stopped". The stop is
	// a mechanism of the walk; this is the verdict on the run, and a
	// `page_fault` is a finding by v9's definition. Returning 0 here would say
	// the opposite of what the record holds, and a fourth code would widen the
	// contract to carry a distinction the record already carries.
	// A REPORT ASKED FOR AND NOT WRITTEN IS SAID, and never exits 0. Shrunk,
	// a walk with no finding has nothing to shrink and so no shrunk run.
	if diag != nil && !diag.wrote {
		why := diag.notWritten
		if why == "" && rec.Finding == nil {
			why = "the walk found nothing, so there is no shrunk run to report; --diagnose-full reports the walk as run"
		}
		if why == "" {
			why = "no shrunk run was recorded"
		}
		_, _ = fmt.Fprintf(stderr, "run: the diagnosis was not written: %s\n", why)
		if st := findingExit(rec); st != 0 {
			return st
		}
		return 2
	}
	return findingExit(rec)
}

// parseRunArgs reads
// `run PROJECT [--seed N] [--steps N] [--profile NAME] [--headed] [--browser-check]`.
//
// `--headed` TAKES NO VALUE AND HEADLESS IS THE DEFAULT (issue 122's
// deliverable 1). The default is the one a CI runner can take: a headless
// browser needs no display, and a run that drew a window would fail on every
// box without one. The flag is for a person watching, so the ABSENCE of it is
// what every unattended run gets without asking.
//
// `--browser-check` IS OFF BECAUSE ON COSTS A BROWSER LAUNCH PER RUN, and that
// is measured rather than feared: with the check running unconditionally, CI run
// 1109 died at the step's 1800s budget with NO test failing, where the same
// suite one commit earlier finished the whole job in 21m17s. `tests/run` makes
// 55 `rumor run` invocations and ci.yml names it the critical path, so the check
// put 55 real browser launches into it.
//
// THE AGGREGATE IS MEASURED AND THE MECHANISM IS NOT. This comment first divided
// those minutes by the 55 runs and called the quotient ~12s a launch. A direct
// measurement refutes it: start, session, delete and stop together are 0.8-0.9s,
// three runs on a quiet 8-core box, so 55 of them is under a minute. The minutes
// are real and their cause is not startup latency -- most likely 55 browsers
// pressuring a 4-core jail running a parallel suite, which is NOT measured. Off
// by default rests on the cost, not on the explanation.
//
// THE FLAGS ARE A STRUCT AND NOT TWO MORE POSITIONAL RETURNS, which is the
// remainder 5270039f recorded coming due: that commit left seven values handed
// across two call sites and said a struct would make a transposition impossible
// rather than merely detected. A second bool beside the first is where that
// stops being theoretical.
//
// THE PROFILE IS A NAME AND NOT A NUMBER, which is why it is parsed before the
// numeric pair rather than folded into it: platform.toml declares profiles and
// a weights table per profile, and the walk already takes one -- what was
// missing was any way for a reader to SELECT it. A row of R6's bug ledger says
// it is caught by `settling`, and until this flag existed that profile could be
// declared, validated and never run (fable, coop r6/92).
func parseRunArgs(args []string) (dir string, seed uint64, haveSeed bool, steps int,
	profile string, opts runOpts, bad string) {

	rest := args
	for len(rest) > 0 {
		switch {
		case rest[0] == "--profile":
			if len(rest) < 2 {
				return "", 0, false, 0, "", runOpts{}, "--profile wants a value"
			}
			// AN EMPTY NAME IS REFUSED rather than read as "the default",
			// because those are different requests and silence between them is
			// how a reader ends up measuring the wrong mix.
			if rest[1] == "" {
				return "", 0, false, 0, "", runOpts{}, "--profile wants a name"
			}
			profile = rest[1]
			rest = rest[2:]
		case rest[0] == "--seed" || rest[0] == "--steps":
			if len(rest) < 2 {
				return "", 0, false, 0, "", runOpts{}, rest[0] + " wants a value"
			}
			n, err := strconv.ParseUint(rest[1], 10, 64)
			if err != nil {
				return "", 0, false, 0, "", runOpts{}, fmt.Sprintf("%s %s: wanted a non-negative integer", rest[0], rest[1])
			}
			if rest[0] == "--seed" {
				seed, haveSeed = n, true
			} else {
				if n == 0 {
					return "", 0, false, 0, "", runOpts{}, "--steps 0: a walk of no steps is not a walk"
				}
				steps = int(n)
			}
			rest = rest[2:]
		case rest[0] == "--headed":
			opts.headed = true
			rest = rest[1:]
		case rest[0] == "--browser-check":
			opts.browserCheck = true
			rest = rest[1:]
		case rest[0] == "--snapshots":
			// THE DIRECTORY MUST ALREADY EXIST, and is not made here: a typo
			// that created a fresh directory would put the evidence somewhere
			// nobody looks, and say so nowhere.
			if len(rest) < 2 || rest[1] == "" {
				return "", 0, false, 0, "", runOpts{}, "--snapshots wants a directory"
			}
			if fi, err := os.Stat(rest[1]); err != nil || !fi.IsDir() {
				return "", 0, false, 0, "", runOpts{}, fmt.Sprintf("--snapshots %s: not an existing directory", rest[1])
			}
			opts.snapshots = rest[1]
			rest = rest[2:]
		case rest[0] == "--snapshot-screenshots":
			opts.screenshots = true
			rest = rest[1:]
		case rest[0] == "--diagnose":
			// THE DIRECTORY MUST ALREADY EXIST, for --snapshots' reason.
			if len(rest) < 2 || rest[1] == "" {
				return "", 0, false, 0, "", runOpts{}, "--diagnose wants a directory"
			}
			if fi, err := os.Stat(rest[1]); err != nil || !fi.IsDir() {
				return "", 0, false, 0, "", runOpts{}, fmt.Sprintf("--diagnose %s: not an existing directory", rest[1])
			}
			opts.diagnose = rest[1]
			rest = rest[2:]
		case rest[0] == "--diagnose-full":
			opts.diagnoseFull = true
			rest = rest[1:]
		case rest[0] == "--diagnose-format":
			if len(rest) < 2 || (rest[1] != "html" && rest[1] != "pdf") {
				return "", 0, false, 0, "", runOpts{}, "--diagnose-format wants html or pdf"
			}
			opts.diagnosePDF = rest[1] == "pdf"
			rest = rest[2:]
		case len(rest[0]) > 2 && rest[0][:2] == "--":
			return "", 0, false, 0, "", runOpts{}, fmt.Sprintf("%s is not a flag of run", rest[0])
		default:
			if dir != "" {
				return "", 0, false, 0, "", runOpts{}, "run takes one project directory"
			}
			dir = rest[0]
			rest = rest[1:]
		}
	}
	if dir == "" {
		return "", 0, false, 0, "", runOpts{}, "run wants a project directory"
	}
	// WITHOUT --browser-check NO BROWSER DRIVES A STEP, so there is never a
	// page to keep: the flags would be accepted and do nothing, and say so
	// nowhere. Refused by name instead.
	if opts.snapshots != "" && !opts.browserCheck {
		return "", 0, false, 0, "", runOpts{}, "--snapshots needs --browser-check: without a browser no step has a page to keep"
	}
	if opts.screenshots && opts.snapshots == "" {
		return "", 0, false, 0, "", runOpts{}, "--snapshot-screenshots needs --snapshots: a screenshot is kept beside the DOM, never instead of it"
	}
	if opts.diagnosePDF && opts.diagnose == "" {
		return "", 0, false, 0, "", runOpts{}, "--diagnose-format pdf needs --diagnose: the PDF is printed from the report it writes"
	}
	// THE FORMAT AND ITS REFUSAL ARE ONE HEAD (fable, coop r12.5/13): a browser
	// that cannot print bookmarks is refused HERE, before the walk, rather than
	// after a full run has been spent to learn what was knowable at its start
	// (quill, coop r12.5/5 TWO).
	if opts.diagnosePDF {
		if why := pdfRefusal(); why != "" {
			return "", 0, false, 0, "", runOpts{}, why
		}
	}
	if opts.diagnoseFull && opts.diagnose == "" {
		return "", 0, false, 0, "", runOpts{}, "--diagnose-full needs --diagnose: it says which run the report is of"
	}
	// A DIAGNOSIS DRIVES THE BROWSER (rook, coop r12.1): a UI defect lives in
	// a page, so the report is of a run that drove one.
	if opts.diagnose != "" {
		opts.browserCheck = true
	}
	return dir, seed, haveSeed, steps, profile, opts, ""
}

// concurrencyStage is the `concurrency` stage: it puts limit-plus-one requests
// in flight against every action the project declares as contended and judges
// each against the system's own quantity.
//
// IT NEEDS THE PROVIDER AND THE WALK DOES NOT, which is the whole reason this
// is not a second loop beside the walk. The walk drives ONE session, and an
// adapter spawned on its own starts a system of its own -- "When TOY_ADDR is
// absent the adapter starts a toy of its own". N of those would contend on
// NOTHING: N requests against N worlds, every one accepted, and a capacity race
// reported as absent. So the world has to belong to something that can hand out
// its address, and in this binary that is the rollback provider.
//
// A PROJECT WITH NO PROVIDER IS SKIPPED WITH ITS REASON AND NOT FAILED, which
// is shrinkFound's shape and the same judgment: the project's declarations are
// correct and simply do not reach a world this stage can use. The line prints
// because a reader who enabled the stage needs to know why nothing contended --
// an absence with no reason is the shape this project keeps finding.
// fuzzStage drives 108's hostile corpus against the live system: every declared
// write action, with inputs derived from the declarations, counting only what
// reached the system.
//
// IT IS 110's FIRST ITEM AND NOT 110's OWN WORK. 108 built internal/fuzz and
// shipped it with ZERO production callers -- `Known` read `"fuzz": false,
// // runnable when it lands` after it had landed, and no project declared the
// stage (quill, coop r8/75; fable ruled the wiring outstanding at rumor/1580).
// A child named for a stage ships that stage runnable under `rumor run`
// (rumor/1542), so this closes 108 before 110 adds anything of its own.
//
// THE SHAPE IS concurrencyStage's, deliberately: one session opened here
// because the corpus asks the ADAPTER, the report's own renderers for the
// output, and the three statuses this tree already means by 0, 2 and 3.
//
// A VACUOUS REPORT IS A COULD-NOT-RUN AND NOT A REFUSAL, which is ibis's own
// reading of the same state (coop r8/29): with no `[refusal].message` the D3
// and D4 clauses have no subject, so the stage says which key is missing rather
// than reporting findings grounded in a key nobody declared. 2 is "what an
// observation would have said is unknown", which is exactly that.
func fuzzStage(ctx context.Context, dir string, prep platform.Report,
	b bindings.Bindings, profile string, stdout, stderr io.Writer) int {

	// THE PROFILE REACHES HERE FOR THE POOL AND NOTHING ELSE. A stage that
	// drew the platform's venire while the walk drew the profile's would
	// make one run contend with actors another run of the same profile
	// never had.
	actors, err := schedule.Actors(prep.Platform.VenireFor(profile))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: the venire this stage would drive: %v\n", err)
		return 2
	}
	if len(actors) == 0 {
		_, _ = fmt.Fprintf(stderr, "run: could not run: no actor to send the corpus as\n")
		return 2
	}

	sess, err := wire.Open(ctx, wire.Spawn{
		Command: prep.Platform.Adapter.Command,
		Cwd:     dir,
		Env:     prep.Platform.Adapter.Env,
	}, 0)
	if err != nil {
		// COULD-NOT-RUN AND NEVER A REFUSAL: "the project is not wrong; its
		// adapter is" (docs/contract.md:57), as walkStage reads it.
		_, _ = fmt.Fprintf(stderr, "run: could not run: %v\n", err)
		adapterLastWords(stderr, "run", err, prep)
		return 2
	}
	defer func() { _ = sess.Close() }()

	rep, err := fuzz.Run(ctx, b, sess, actors[0])
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: driving the hostile corpus: %v\n", err)
		return 2
	}

	// AND THERE IS NO VACUITY CHECK HERE, WHICH I WROTE FIRST AND REMOVED.
	// fuzz.Run asks rep.Vacuous() itself before returning and hands it back as
	// an ERROR -- both of its clauses, the absent `[refusal].message` and a
	// corpus that sent nothing -- so a second reading on this side could never
	// fire: Run returns no vacuous report with a nil error. The arm's failure
	// is what showed it (the message arrived on stderr through the error path
	// above, never on stdout), and a refusal no run can reach is a refusal
	// armed by nothing (rook, coop r8/68).
	_, _ = fmt.Fprintf(stdout, "fuzz: %s\n", rep.Summary())

	findings := rep.Findings()
	if len(findings) == 0 {
		return 0
	}
	for _, f := range findings {
		_, _ = fmt.Fprintf(stdout, "fuzz: FOUND %s\n", f)
	}
	return findingStatus
}

func concurrencyStage(ctx context.Context, dir string, prep platform.Report,
	b bindings.Bindings, seed uint64, profile string, stdout, stderr io.Writer) int {

	actors, err := schedule.Actors(prep.Platform.VenireFor(profile))
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: the venire this stage would contend "+
			"with: %v\n", err)
		return 2
	}
	name, skip, refusal := soleProvider(prep, "one world a fan-out can contend in")
	if skip != "" {
		_, _ = fmt.Fprintf(stdout, "concurrency: NOT CONTENDED -- %s: N adapters with no world "+
			"to share would each start a system of their own, so every request would be "+
			"accepted and nothing would be contended\n", skip)
		return 0
	}
	if refusal != "" {
		_, _ = fmt.Fprintf(stdout, "concurrency: REFUSED %s\n", refusal)
		return 1
	}
	prov, err := rollback.Open(name, rollback.Options{Dir: dir, Env: prep.Platform.Adapter.Env, ZoneEnv: prep.Platform.Adapter.ZoneEnv})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: opening the rollback provider %q to own "+
			"the contended world: %v\n", name, err)
		return 2
	}
	// REMOVE THE WORLD AND NOT ONLY THE PROCESS (issue 88), which is the
	// shrink's deferral for the same reason: Close stops the system and leaves
	// its directory by contract, so a run would leave one world behind per
	// stage.
	defer func() {
		if r, ok := prov.(interface{ RemoveWorld() }); ok {
			r.RemoveWorld()
		} else if c, ok := prov.(interface{ Close() }); ok {
			c.Close()
		}
	}()
	at, ae, refusal := providerAddress(prov, name, prep.Platform.Adapter.Env)
	if refusal != "" {
		_, _ = fmt.Fprintf(stdout, "concurrency: REFUSED %s\n", refusal)
		return 1
	}
	// THE ADDRESS IS NAMED IN THE ENVIRONMENT ONCE AND READ BY EVERY ADAPTER
	// THIS STAGE SPAWNS. It is the same arrangement the shrink makes per
	// candidate; here nothing restores between the fan-outs, so the world keeps
	// the address it bound and the sessions all reach it.
	// CAPTURED BEFORE THE SET, because a LookupEnv after it reads back the
	// value just written and "restores" the address of the dead world -- which
	// is a defer that runs and does nothing, the worst of the three outcomes.
	prior, hadPrior := os.LookupEnv(ae.AddrEnv())
	if err := os.Setenv(ae.AddrEnv(), at.Addr()); err != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: naming the provider's world in %s: %v\n",
			ae.AddrEnv(), err)
		return 2
	}
	// AND IT IS RESTORED AT THE STAGE's BOUNDARY, WHICH THE COMMENT ABOVE DOES
	// NOT COVER. "Nothing restores between the fan-outs" is deliberate and
	// right; nothing restored when the STAGE ended either, and the world this
	// address names is torn down by the defer above. So a stage running AFTER
	// this one spawned an adapter that read a live-looking address for a dead
	// world and answered "connection refused".
	//
	// IT WAS UNREACHABLE UNTIL 110: concurrency was the last runnable stage, so
	// nothing followed it. 110's first item wires `fuzz`, which Select orders
	// after it, and the fuzz stage's first session hit exactly this (quill,
	// measured on examples/toy seed 2 before this fix). The leak is older than
	// the stage that exposed it.
	if hadPrior {
		defer func() { _ = os.Setenv(ae.AddrEnv(), prior) }()
	} else {
		defer func() { _ = os.Unsetenv(ae.AddrEnv()) }()
	}
	open := func() (*wire.Session, error) {
		return wire.Open(ctx, wire.Spawn{
			Command: prep.Platform.Adapter.Command,
			Cwd:     dir,
			Env:     prep.Platform.Adapter.Env,
		}, 0)
	}
	host, err := open()
	if err != nil {
		// COULD-NOT-RUN AND NEVER A REFUSAL: "the project is not wrong; its
		// adapter is" (docs/contract.md:57).
		_, _ = fmt.Fprintf(stderr, "run: could not run: %v\n", err)
		adapterLastWords(stderr, "run", err, prep)
		return 2
	}
	defer func() { _ = host.Close() }()

	// THE CHECKPOINT IS TAKEN BEFORE THE STAGE CONTENDS ANYTHING, which is the
	// one ordering difference from the shrink of a walk's finding. The walk
	// drives its own adapter's system, so the provider's world is still clean
	// when shrinkFound asks for a checkpoint afterwards; this stage contends IN
	// the provider's world, so a checkpoint taken after it would checkpoint the
	// overfill. A candidate restored to that would start with the race already
	// run.
	//
	// IT IS TAKEN EVEN WHEN NOTHING IS FOUND, because what it costs is one call
	// and what it buys is that the decision to shrink is made on the finding
	// rather than on whether a checkpoint happens to exist.
	cp, cerr := prov.Checkpoint(ctx)
	if cerr != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: checkpointing the clean world of %q "+
			"before contending it: %v\n", name, cerr)
		return 2
	}
	defer func() { _ = prov.Discard(ctx, cp) }()

	rep, rerr := concurrency.Run(b, host, open, actors, seed)
	// THE REPORT IS PRINTED EVEN WHEN THE STAGE COULD NOT FINISH, for the
	// walk's reason: the tries it did release are what a reader needs to see
	// where it stopped, and a vacuity reason is the one thing that tells the
	// project's author which precondition failed.
	if _, werr := io.WriteString(stdout, rep.Render()); werr != nil {
		_, _ = fmt.Fprintf(stderr, "run: writing the contention: %v\n", werr)
		return 2
	}
	// THE TRIES ON STDERR, BESIDE THE VERDICT (#229). Which try an intermittent
	// race fires at differs between two runs of one seed, so a try count on
	// stdout made D1 compare the race's luck; every try and every NOT
	// CONTENDED reason is still printed, whole, here.
	_, _ = io.WriteString(stderr, rep.Detail())
	// AND THE MEASURED HALF ON STDERR, NEVER BESIDE THE VERDICT. An overlap is
	// a duration, and two attempts of one seed gave 360.257µs and 34.835828ms
	// for the same fan-out; D1 requires those two attempts to be
	// byte-identical, so a measurement on stdout would make it unreachable for
	// every run that contends. It is not dropped -- the overlap is the run's own
	// evidence that it was concurrent at all -- it is printed where the
	// adapter's own timings already go.
	for _, line := range rep.Measured() {
		_, _ = fmt.Fprintf(stderr, "run: concurrency %s\n", line)
	}
	if rerr != nil {
		_, _ = fmt.Fprintf(stderr, "run: could not run: %v\n", rerr)
		return 2
	}
	if len(rep.Findings()) == 0 {
		return 0
	}

	// AND THE FINDING IS SHRUNK, which is what makes D8's first half readable
	// at all: a shrunk race replaying to the same verdict. The walk's finding
	// has gone through this since R6.4; a stage's had no `want` to hand the
	// shrinker until fable widened the type (coop rumor/1521) and no way to
	// carry its own verdict on a candidate until the head before this one.
	//
	// A SHRINK REFUSAL DOES NOT OVERTURN THE FINDING, which is shrinkFound's
	// own decision and for its reason: the project's rollback declarations
	// being wrong does not make a found race unfound, and a gate reading the
	// refusal would lose a finding it exists to catch. The reason prints and
	// the status stays the finding's.
	for _, v := range rep.Verdicts {
		t, ok := v.Answered()
		if !ok || v.Finding() == "" {
			continue
		}
		sub, serr := subjectNamed(b, v.Subject)
		if serr != nil {
			_, _ = fmt.Fprintf(stderr, "run: could not shrink the contention: %v\n", serr)
			continue
		}
		res, sherr := shrink.Shrink(ctx, shrink.Request{
			Seed:  seed,
			Steps: t.Steps,
			Kinds: kindsDrawn(t.Steps),
			// THE STAGE's OWN VERDICT IS THE SUBJECT, named by its oracle and
			// its action: "two oracles finding the same word are not the same
			// finding" (rook, coop rumor/1522).
			Want:       concurrency.Overfill{Action: v.Subject},
			Provider:   prov,
			Checkpoint: cp,
			// NOTHING IS PROMOTED, for the walk's reason exactly: a promotion
			// is a decision, and `rumor run` is the report caller. Driving it
			// the other way appended a row to a project's checked-in
			// regression suite as a side effect of a plain run.
			SeedsFile: "",
			Replay: func(c context.Context, steps int, without []string) (shrink.Candidate, error) {
				// THE ADAPTER IS RE-OPENED AGAINST THE RESTORED WORLD, whose
				// address the restore has rebound: a session opened once and
				// reused would be talking to a world that no longer exists.
				if err := os.Setenv(ae.AddrEnv(), at.Addr()); err != nil {
					return shrink.Candidate{}, fmt.Errorf("naming the restored world in %s: %w",
						ae.AddrEnv(), err)
				}
				fresh, oerr := open()
				if oerr != nil {
					return shrink.Candidate{}, fmt.Errorf("re-opening the host on the restored "+
						"world: %w", oerr)
				}
				defer func() { _ = fresh.Close() }()
				return concurrency.Replay(b, sub, fresh, open, actors, seed,
					cutTrace(t.Steps, steps, without))
			},
		})
		if sherr != nil {
			_, _ = fmt.Fprintf(stderr, "run: could not shrink the contention of %s: %v\n",
				v.Subject, sherr)
			continue
		}
		if _, werr := io.WriteString(stdout, res.Render()); werr != nil {
			_, _ = fmt.Fprintf(stderr, "run: writing the contention's shrink: %v\n", werr)
			return 2
		}
	}
	return findingStatus
}

// cutTrace is the reduction internal/shrink asks for, applied to a stage's
// trace: the first `steps` steps with every kind in `without` dropped.
//
// IT IS DONE HERE AND NOT IN THE STAGE because it is the SHRINKER's two
// reductions expressed over a step list -- a length prefix and a kind removal
// -- and the stage's business is running whatever list it is handed. The
// positions are the steps' own and are not renumbered: a shrunk trace has gaps
// where a kind was taken out of the middle, and renumbering would produce a
// trace that reads as contiguous and replays as something else.
func cutTrace(all []schedule.Step, steps int, without []string) []schedule.Step {
	drop := map[string]bool{}
	for _, k := range without {
		drop[k] = true
	}
	var out []schedule.Step
	for i, s := range all {
		if i >= steps {
			break
		}
		if drop[s.Kind] {
			continue
		}
		out = append(out, s)
	}
	return out
}

// subjectNamed is the declared subject a verdict is about, re-derived for the
// replay.
//
// IT IS RE-DERIVED RATHER THAN CARRIED so the Verdict stays a record of what
// happened: a Subject is the project's declaration and Subjects() is the one
// reading of it, and a copy on the verdict could disagree with the bindings the
// replay is composed from.
func subjectNamed(b bindings.Bindings, action string) (concurrency.Subject, error) {
	subs, err := concurrency.Subjects(b)
	if err != nil {
		return concurrency.Subject{}, err
	}
	for _, s := range subs {
		if s.Action.Name == action {
			return s, nil
		}
	}
	return concurrency.Subject{}, fmt.Errorf("the stage contended %q and the project declares no "+
		"such contended action, so its trace cannot be replayed", action)
}

// nameList renders a stage list for the report, naming the empty case rather
// than printing an empty tail.
func nameList(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

// skipList renders the skips in the SAME canonical order the selection uses, so
// two runs of one project read alike and a reader comparing them is comparing
// stages rather than map iteration.
func skipList(skipped map[string]string) string {
	if len(skipped) == 0 {
		return "none"
	}
	names := make([]string, 0, len(skipped))
	for name := range skipped {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, fmt.Sprintf("%s (%s)", name, skipped[name]))
	}
	return strings.Join(out, "; ")
}

// periodFor is the resolver, named here so the two call sites -- the walk and
// `rumor report` -- cannot drift apart in how they ask.
//
// IT DISCARDS THE LEVEL deliberately: the WALK does not care where its period
// came from, only what it is, and a walk that behaved differently by level
// would make the level a second knob. `rumor report` keeps the level, because
// its reader is asking which of their declarations is in force.
func periodFor(p platform.Platform, profile string) int {
	every, _ := p.ReconcileEvery(profile)
	return every
}

// watchingDriver gives the browser driver the shape the engine's FlowDriver
// declares for a watch, and converts the driver's faults into the engine's.
//
// THE SEAM IS HERE AND IN NEITHER PACKAGE, which is a fact about Go and not a
// preference. internal/browser's WatchFor answers its own *browser.Watch; Go
// has no covariant return, so a driver satisfying an interface-returning
// method would have to NAME schedule.ActorWatch and import the engine.
// internal/schedule/sessions.go holds the opposite rule -- the engine imports
// no driver -- and this command already imports both, so the one place that
// can hold the conversion without adding an import edge is this one.
//
// The compiler states the same thing if the wrapper is removed: "have
// WatchFor(...) (*browser.Watch, error), want WatchFor(...)
// (schedule.ActorWatch, error)".
type watchingDriver struct{ *webdriver.Driver }

// ReadHandled is the driver's ReadObserved with the handle as an int, so the
// walk -- which does not import internal/browser -- can pair the verdict it
// reaches with the observation captured (schedule.HandleReader; R12 d4d-2).
func (d watchingDriver) ReadHandled(ctx context.Context, actor, base, page, element, token string) (
	string, int, bool, int, error) {
	text, children, present, h, err := d.ReadObserved(ctx, actor, base, page, element, token)
	return text, children, present, int(h), err
}

func (d watchingDriver) WatchFor(ctx context.Context, actor, token string) (schedule.ActorWatch, error) {
	w, err := d.Driver.WatchFor(ctx, actor, token)
	if err != nil {
		// THE REFUSAL TRAVELS, and no watch is substituted for it. A driver
		// that offers no BiDi is named by internal/browser; an empty watch
		// here would reach the walk as a page that misbehaved in no way.
		return nil, err
	}
	return pageWatch{w: w}, nil
}

// pageWatch converts one watch's faults at the same seam, for the reason the
// driver is wrapped at all: schedule.PageFault and browser.Fault carry the
// same three facts and neither package may name the other's.
type pageWatch struct{ w *webdriver.Watch }

func (p pageWatch) Since(ctx context.Context) ([]schedule.PageFault, error) {
	faults, _, err := p.Window(ctx)
	return faults, err
}

// Window carries the realms across the seam beside the faults, which is what
// lets the walk attribute a late throw to the step whose document raised it.
func (p pageWatch) Window(ctx context.Context) ([]schedule.PageFault, []string, error) {
	heard, realms, err := p.w.Window(ctx)
	if err != nil {
		return nil, nil, err
	}
	out := make([]schedule.PageFault, 0, len(heard))
	for _, f := range heard {
		out = append(out, pageFault(f))
	}
	return out, realms, nil
}

// pageFault is the one conversion across the seam, a function so an arm can
// hold it to every field the driver's Fault carries: Unplaced (coop r11/166)
// was the fifth and Unknown (R12 d4a) the sixth, and a field dropped here
// reaches the walk as its zero value with nothing red.
func pageFault(f webdriver.Fault) schedule.PageFault {
	return schedule.PageFault{Kind: f.Kind, Text: f.Text, Status: f.Status, Realm: f.Realm, Unplaced: f.Unplaced,
		Unknown: f.Unknown}
}

func (p pageWatch) Close(ctx context.Context) error { return p.w.Close(ctx) }

// findingExit is what a record's findings mean for the exit status, and it is a
// FUNCTION so an arm can drive it (issue 125's deliverable 2).
//
// IT WAS THREE LINES INSIDE walkStage, which takes a project directory, a
// platform report, probes, a browser and a seed -- so the only way to ask "what
// does a record with a non-stopping finding exit with" was to build a project
// that produces one. The toy cannot plant a fault until #125's deliverable 3,
// which would have left this head's exit path asserted by nothing. A seam is
// cheaper than an untested status.
//
// EITHER FIELD IS A FINDING AND BOTH EXIT 3 (fable, coop r9/316): cli.md's
// table says 3 is "a bug was found" and 0 is "the walk completed and no
// observation found a bug", and neither word is "stopped".
func findingExit(rec schedule.Record) int {
	if rec.Finding != nil || len(rec.Walked) > 0 {
		return findingStatus
	}
	return 0
}

// writeWalked prints one FOUND line per finding the walk did not stop for,
// naming the kind, the actor and the step, with `the walk continued` on it.
//
// THE STOPPER'S LINE IS NOT THIS FUNCTION'S and is printed before it by
// walkStage, because a run with both names the finding that ENDED the walk
// first -- that is the one a shrink reduces.
//
// IT TAKES A WRITER AND NOT A COMMAND, so an arm reads the bytes rather than
// a process's stdout.
func writeWalked(w io.Writer, rec schedule.Record) error {
	for _, k := range rec.Walked {
		// THE FAULT'S OWN WORDS, NOT THE RULE THAT PRODUCED THEM (fable's
		// ruling, coop r9/353, on quill's finding at r9/350). This read
		// `k.Finding.Rule`, which engine.PageFault never sets -- it sets
		// Overlay.Rule, a different field -- so the line printed an EMPTY
		// field between the actor and the clause, for every fault, and no arm
		// could see it because the arm asserted the kind, the step, the actor
		// and the clause and never what sat between them.
		//
		// AND THE RULE WOULD HAVE BEEN THE WRONG MEND: "engine.page_fault" is
		// a name for the kind this line already prints, while the fault's text
		// is the half a reader can search for -- which is what r9/330 required
		// of the planted script, in the one artifact a reader without a
		// toolchain ever sees.
		words := ""
		if k.Finding.Overlay != nil {
			words = k.Finding.Overlay.Detail
		}
		if _, err := fmt.Fprintf(w, "run: FOUND %s after step %d as %s -- %s, the walk continued\n",
			k.Finding.Says(), k.At, k.Actor, words); err != nil {
			return err
		}
	}
	return nil
}

// adapterLastWords prints, beneath a could-not-run line, what a dead adapter
// wrote to stderr (rumor#214). The text enters the record ONLY through the
// store's redaction, with the DSN read from the variable [store].dsn_env
// names, as the store itself is opened: an adapter passed that variable can
// quote it on the way down (fable, coop rumor/2696). With no store declared
// there is no DSN to remove, and the header says so rather than implying a
// scrub that did not happen. It writes to rumor's stderr only, so a report,
// which cites the record, never carries it.
func adapterLastWords(w io.Writer, verb string, err error, prep platform.Report) {
	var gone *wire.AdapterGone
	if !errors.As(err, &gone) || strings.TrimSpace(gone.Stderr) == "" {
		return
	}
	text, how := gone.Stderr, "no store is declared, so nothing in it is redacted"
	if st := prep.Platform.Store; st != nil {
		text, how = store.RedactText(text, os.Getenv(st.DSNEnv)), "the store's DSN redacted"
	}
	_, _ = fmt.Fprintf(w, "%s: the adapter's stderr before it closed, %s:\n", verb, how)
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		_, _ = fmt.Fprintf(w, "    %s\n", line)
	}
}

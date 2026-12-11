package wire_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"forge.axonibyte.com/axonibyte/rumor/internal/bindings"
	"forge.axonibyte.com/axonibyte/rumor/internal/engine"
	"forge.axonibyte.com/axonibyte/rumor/internal/proof"
	"forge.axonibyte.com/axonibyte/rumor/internal/schedule"
	"forge.axonibyte.com/axonibyte/rumor/internal/wire"
)

// countingStatute's verdict IS the number of claims in the sealed prefix the
// check read, so re-judging a rebuilt ledger answers the same string only when
// the rebuilt ledger holds exactly those claims. A statute that always said
// "consistent" would agree with any ledger at all, which is no oracle.
const countingStatute = `package rumor.statute

finding := sprintf("claims-%d", [count(input.claims)])

default may_create_event := true

default may_join := true
`

// EVERY JUDGEMENT IS KEPT WITH ITS CHECK AND ITS SEAL, AND THE LEDGER IT READ IS
// REBUILT EXACTLY (R12 d4c; rook, coop r12.4/25). Two oracles for the one claim:
//
//  1. Each judgement's Check, re-judged against JudgedLedger(Facts, Seal), gives
//     the SAME verdict the walk recorded -- and the verdict is the claim count
//     the check saw, so a rebuilt ledger holding one claim too many or too few
//     disagrees.
//  2. The seals grow across the walk and the earliest lies strictly BELOW the
//     end ledger's last position, so "the ledger as judged" and "the end
//     ledger" are different objects here and an arm passing off the end ledger
//     cannot pass: oracle 1 then reads the end count for every judgement.
//
// What this does NOT prove: that the report renders these (d4d wires
// report.Build to them), nor anything about a browser-sourced check, which
// goes through the same observeOne and is not driven here.
func TestEveryJudgementKeepsItsCheckAndTheLedgerItRead(t *testing.T) {
	ctx := context.Background()
	p := walkProject(t)
	p.Statute = countingStatute
	p.Observations = []bindings.Observation{{Name: "event", Source: wire.SourceDirect}}
	sess, err := wire.Open(ctx, fakeSpawn("--id-salt", "judged"), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	rec, err := schedule.Walk(ctx, p, sess, schedule.Browser{}, 20261023, 6, 1)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if rec.Finding != nil {
		t.Fatalf("the walk stopped on %q at step %d: this arm needs a statute that walks on",
			rec.Finding.Says(), rec.FoundAt)
	}
	if len(rec.Judgements) == 0 || len(rec.Judgements) != rec.Observations {
		t.Fatalf("the record holds %d judgement(s) for %d observation(s): every verdict-producing check is kept",
			len(rec.Judgements), rec.Observations)
	}
	last := rec.Facts[len(rec.Facts)-1].Position

	// ORACLE 2 FIRST, so a vacuous fixture presents as one: if every seal were
	// the end's, oracle 1 could not tell the two ledgers apart.
	if first := rec.Judgements[0].Seal; first >= last {
		t.Fatalf("the first judgement's seal %d is not below the end ledger's last position %d: "+
			"the two ledgers are not distinguishable in this fixture", first, last)
	}
	distinct := map[string]bool{}
	for i, j := range rec.Judgements {
		if i > 0 && j.Seal < rec.Judgements[i-1].Seal {
			t.Errorf("judgement %d's seal %d is below judgement %d's %d: a seal only advances",
				i, j.Seal, i-1, rec.Judgements[i-1].Seal)
		}
		if j.At < 1 || j.At > len(rec.Steps) || rec.Steps[j.At-1].N != j.At || rec.Steps[j.At-1].Actor != j.Actor {
			t.Errorf("judgement %d says step %d by %q, which is not a step of this walk", i, j.At, j.Actor)
		}
		// ORACLE 1.
		rebuilt, err := schedule.JudgedLedger(rec.Facts, j.Seal, p.ClockControl)
		if err != nil {
			t.Fatalf("judgement %d: %v", i, err)
		}
		again, err := engine.Judge(ctx, p.Statute, []string{engine.FindingRule, engine.AttributionRule},
			rebuilt, j.Check, engine.Bindings{}, engine.NewRegister())
		if err != nil {
			t.Fatalf("judgement %d: re-judging: %v", i, err)
		}
		if again.Says() != j.Finding.Says() {
			t.Errorf("judgement %d at step %d: the walk judged %q and the rebuilt ledger judges %q -- "+
				"it does not hold the facts the check read", i, j.At, j.Finding.Says(), again.Says())
		}
		distinct[j.Finding.Says()] = true
	}
	if len(distinct) < 2 {
		t.Errorf("every judgement read the same claim count %v: the fixture never grew the claims "+
			"between checks, so oracle 1 cannot tell one prefix from another", distinct)
	}
	proof.Logf(t, "PROOF %d judgement(s) over %d step(s), seals %d..%d against an end at %d, verdicts %v, "+
		"each re-judged equal on its rebuilt ledger", len(rec.Judgements), len(rec.Steps),
		rec.Judgements[0].Seal, rec.Judgements[len(rec.Judgements)-1].Seal, last, distinct)
}

// A STOPPING FINDING NAMES THE JUDGEMENT THAT PRODUCED IT (R12 d4c), by index
// and not by step: FoundAt cannot be the link, since the last step and the
// end-of-run reconciliation share len(Steps). The toy's statute defaults
// `finding` to `bug` for an unrecognised query, so the walk stops at step 1;
// the named judgement must be that bug, at FoundAt, and not a reconciliation's.
func TestAStoppingFindingNamesItsJudgement(t *testing.T) {
	ctx := context.Background()
	p := walkProject(t)
	p.Observations = []bindings.Observation{{Name: "event", Source: wire.SourceDirect}}
	sess, err := wire.Open(ctx, fakeSpawn("--id-salt", "firstbug"), 20*time.Second)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = sess.Close() }()
	rec, err := schedule.Walk(ctx, p, sess, schedule.Browser{}, 20261023, 6, 1)
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	if rec.Finding == nil {
		t.Fatalf("no finding: this arm needs the toy's default `bug`")
	}
	k := rec.FindingJudgement
	if k < 1 || k > len(rec.Judgements) {
		t.Fatalf("FindingJudgement is %d over %d judgement(s): the finding names no judgement", k, len(rec.Judgements))
	}
	j := rec.Judgements[k-1]
	if j.Finding.Says() != rec.Finding.Says() || j.At != rec.FoundAt || j.Reconciliation {
		t.Errorf("the named judgement is %q at step %d (reconciliation %v); the finding is %q at step %d",
			j.Finding.Says(), j.At, j.Reconciliation, rec.Finding.Says(), rec.FoundAt)
	}
}

// A REPLAY KEEPS ITS WHOLE RECORD (R12 d4d-2; rook, coop r12.4/40): the shrunk
// diagnosis reports the shrink's final replay, and d6's reproduction check
// replays one trace twice (ratchet, coop r12.6/24-27), so both need the
// judgements and facts a replay walked, not Replay's narrowed tuple. Three
// runs of one seed, each on its own session: Walk, ReplayRecord and Replay.
// ReplayRecord's record IS the walk's -- same steps, facts and judgements --
// and Replay hands back exactly ReplayRecord's finding, steps and open
// pendings, so the two can never walk differently.
func TestAReplayKeepsItsWholeRecord(t *testing.T) {
	ctx := context.Background()
	p := walkProject(t)
	p.Statute = countingStatute
	p.Observations = []bindings.Observation{{Name: "event", Source: wire.SourceDirect}}
	open := func() *wire.Session {
		t.Helper()
		sess, err := wire.Open(ctx, fakeSpawn("--id-salt", "replayrecord"), 20*time.Second)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		t.Cleanup(func() { _ = sess.Close() })
		return sess
	}
	walked, err := schedule.Walk(ctx, p, open(), schedule.Browser{}, 20261023, 6, 1)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := schedule.ReplayRecord(ctx, p, open(), schedule.Browser{}, 20261023, 1, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(replayed.Judgements) == 0 {
		t.Fatalf("the replay kept no judgements: the shrunk diagnosis would have nothing to derive")
	}
	for name, pair := range map[string][2]any{
		"steps":      {walked.Steps, replayed.Steps},
		"facts":      {walked.Facts, replayed.Facts},
		"judgements": {walked.Judgements, replayed.Judgements},
	} {
		if !reflect.DeepEqual(pair[0], pair[1]) {
			t.Errorf("ReplayRecord's %s differ from the walk's for one seed", name)
		}
	}
	finding, steps, pending, err := schedule.Replay(ctx, p, open(), schedule.Browser{}, 20261023, 1, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(finding, replayed.Finding) || !reflect.DeepEqual(steps, replayed.Steps) || pending != replayed.PendingOpen {
		t.Errorf("Replay's tuple is not ReplayRecord's record narrowed")
	}

	// AND WHERE THE REPLAY FINDS: the toy's statute defaults an unrecognised
	// query to `bug`, so this replay stops with a finding -- and Replay must
	// hand back that same finding. Against the counting statute both sides
	// were nil, and a Replay that dropped its finding passed unseen.
	p.Statute = walkProject(t).Statute
	bug, err := schedule.ReplayRecord(ctx, p, open(), schedule.Browser{}, 20261023, 1, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if bug.Finding == nil || bug.FindingJudgement == 0 {
		t.Fatalf("the toy-statute replay found nothing (finding %v, judgement %d): this half needs a finding",
			bug.Finding, bug.FindingJudgement)
	}
	finding, _, _, err = schedule.Replay(ctx, p, open(), schedule.Browser{}, 20261023, 1, 6, nil)
	if err != nil {
		t.Fatal(err)
	}
	if finding == nil || finding.Says() != bug.Finding.Says() {
		t.Errorf("Replay handed back %v where ReplayRecord found %q", finding, bug.Finding.Says())
	}
}
